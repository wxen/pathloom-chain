package upstream

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const ownerFixture = "health.example.org"
const ownerJSON = "{\"ok\":true}\n"

func ownerResponse(code int, body string) string {
	return fmt.Sprintf("HTTP/1.1 %d Fixture\r\nContent-Type: application/json; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", code, len(body), body)
}

func selfConfig(ip bool) Config {
	if ip {
		return Config{Provider: ProxySeller, Endpoint: literalEndpoint().String()}
	}
	return testConfig()
}

func testOwnerCert(t *testing.T, host string) (*tls.Config, *x509.CertPool) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(3), DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, leaf, leaf, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	cert, e := x509.ParseCertificate(der)
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}, SessionTicketsDisabled: true}, roots
}

type checkFixture struct {
	check                 ownServiceCheck
	outer, inner          *tls.Config
	tunnelReply, reply    string
	connects, gets, dials atomic.Int32
}

// Synthetic endpoints share an in-memory pipe. The target service begins its
// own TLS handshake only after the simulated proxy's successful CONNECT.
func newCheckFixture(t *testing.T, ip bool) *checkFixture {
	t.Helper()
	f := &checkFixture{tunnelReply: success, reply: ownerResponse(200, ownerJSON)}
	f.outer, f.check.proxyTransport.roots = testOwnerCert(t, "proxy.example.test")
	f.inner, f.check.serviceRoots = testOwnerCert(t, ownerFixture)
	f.check.proxyTransport.lookup = func(_ context.Context, network, name string) ([]netip.Addr, error) {
		if network == "ip" && name == ownerFixture+"." {
			return []netip.Addr{approvedV6, approvedIP}, nil
		}
		if !ip && network == "ip" && name == "proxy.example.test." {
			return []netip.Addr{proxyIP}, nil
		}
		t.Error("unexpected name resolution")
		return nil, ErrConfig
	}
	f.check.local = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPAddr{IP: approvedIP.AsSlice()}, &net.IPNet{IP: approvedV6.AsSlice()}}, nil
	}
	f.check.proxyTransport.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		expected := literalEndpoint()
		if !ip {
			expected = netip.AddrPortFrom(proxyIP, 8443)
		}
		if f.dials.Add(1) != 1 || addr != expected.String() || ip && network != "tcp4" || !ip && network != "tcp" {
			t.Error("unexpected dial or retry")
			return nil, ErrConfig
		}
		if d, ok := ctx.Deadline(); !ok || time.Until(d) > setupLimit {
			t.Fatal("unbounded setup")
		}
		client, remote := net.Pipe()
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer remote.Close()
			_ = remote.SetDeadline(time.Now().Add(1500 * time.Millisecond))
			channel := remote
			if !ip {
				proxy := tls.Server(remote, f.outer)
				if proxy.Handshake() != nil {
					return
				}
				if proxy.ConnectionState().ServerName != "proxy.example.test" {
					t.Error("wrong proxy identity")
					return
				}
				channel = proxy
			}
			req, e := http.ReadRequest(bufio.NewReader(channel))
			authority := netip.AddrPortFrom(approvedIP, 443).String()
			if e != nil || req.Method != "CONNECT" || req.RequestURI != authority || req.Host != authority ||
				req.Proto != "HTTP/1.1" || req.ContentLength != 0 || len(req.Header) != 1 ||
				req.Header.Get("User-Agent") != BrowserUserAgent {
				t.Error("unexpected proxy request or credentials")
				return
			}
			f.connects.Add(1)
			if _, e = io.WriteString(channel, f.tunnelReply); e != nil || f.tunnelReply != success {
				return
			}
			target := tls.Server(channel, f.inner)
			if target.Handshake() != nil {
				return
			}
			state := target.ConnectionState()
			if state.ServerName != ownerFixture || state.NegotiatedProtocol != "http/1.1" || state.Version != tls.VersionTLS13 {
				t.Error("wrong service TLS negotiation")
				return
			}
			get, e := http.ReadRequest(bufio.NewReader(target))
			if e != nil || get.Method != "GET" || get.RequestURI != "/healthz" || get.Host != ownerFixture ||
				get.Proto != "HTTP/1.1" || get.ContentLength != 0 || !get.Close || get.Header.Get("Accept") != "application/json" ||
				get.Header.Get("User-Agent") != BrowserUserAgent {
				t.Error("unexpected service request")
				return
			}
			for key := range get.Header {
				if key != "User-Agent" && key != "Accept" && key != "Connection" {
					t.Error("unexpected service metadata")
				}
			}
			f.gets.Add(1)
			_, _ = io.WriteString(target, f.reply)
			_ = target.Close()
		}()
		t.Cleanup(func() {
			_ = client.Close()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Error("self-check did not release its connection")
			}
		})
		return client, nil
	}
	return f
}

func TestCheckOwnServiceModesAndIsolation(t *testing.T) {
	for _, ip := range []bool{true, false} {
		t.Run(fmt.Sprintf("ip-mode-%t", ip), func(t *testing.T) {
			f := newCheckFixture(t, ip)
			if e := f.check.check(t.Context(), selfConfig(ip), ip, ip, ownerFixture); e != nil {
				t.Fatalf("unexpected failure: %v", e)
			}
			if f.gets.Load() != 1 || f.connects.Load() != 1 || f.dials.Load() != 1 {
				t.Fatal("wrong connection count")
			}
			// Successful self-verification must not change the ordinary dialer's scope.
			ordinary := ipTransport{local: f.check.local}
			if c, e := ordinary.open(t.Context(), Webshare, literalEndpoint(), true, approvedIP); e != ErrTarget || c != nil {
				t.Fatal("ordinary IP path accepted a locally bound address")
			}
		})
	}
}

func TestCheckOwnServiceEndpointAndOwnerSyntax(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	cfg := selfConfig(true)
	if e := CheckOwnService(canceled, cfg, true, false, ownerFixture); e != ErrInsecure {
		t.Fatal("missing acknowledgment accepted")
	}
	if e := CheckOwnService(canceled, cfg, true, true, ownerFixture); e != context.Canceled {
		t.Fatal("ignored cancelled context")
	}
	empty := ownServiceCheck{}
	for _, owner := range []string{"", "localhost", "demo.local", "demo.test", "local.internal", "user@site.example.org",
		"https://site.example.org", "site.example.org/other", "site.example.org:443", "site.example.org?q=1",
		"site.example.org#x", "site.example.org.", "UPPER.example.org", "203.0.113.2", "[::1]", "*.example.org"} {
		if e := empty.check(t.Context(), cfg, true, true, owner); e != ErrTarget {
			t.Error("invalid control identity accepted")
		}
	}
	for _, bad := range []Config{{Generic, cfg.Endpoint}, {Webshare, "https://" + cfg.Endpoint}, {Webshare, "proxy.example.org:443"},
		{ProxySeller, proxyIP.String() + ":0443"}, {Webshare, "127.0.0.1:443"}, {Webshare, proxyIP.String() + ":0"},
		{ProxySeller, "[::1]:8443"}, {ProxySeller, cfg.Endpoint + "/path"}} {
		if e := empty.check(t.Context(), bad, true, true, ownerFixture); e != ErrConfig {
			t.Error("bad IP endpoint")
		}
	}
	for _, bad := range []string{"https://" + ownerFixture, "https://fake:placeholder@proxy.example.org", "https://proxy.example.org/other", "http://proxy.example.org"} {
		if e := empty.check(t.Context(), Config{Generic, bad}, false, true, ownerFixture); e == nil {
			t.Error("bad TLS endpoint")
		}
	}
}

func TestCheckOwnServiceBinding(t *testing.T) {
	local := []net.Addr{&net.IPNet{IP: approvedIP.AsSlice()}}
	for _, tc := range []struct {
		answers []netip.Addr
		local   []net.Addr
		want    error
	}{
		{nil, local, ErrUnavailable}, {make([]netip.Addr, 65), local, ErrUnavailable},
		{[]netip.Addr{approvedIP}, nil, ErrUnavailable},
		{[]netip.Addr{approvedIP}, []net.Addr{&net.IPAddr{IP: proxyIP.AsSlice()}}, ErrConfig},
		{[]netip.Addr{approvedV6}, local, ErrTarget},
		{[]netip.Addr{approvedIP, approvedV6}, local, ErrTarget},
		{[]netip.Addr{approvedIP, netip.MustParseAddr("10.0.0.2")}, local, ErrTarget},
		{[]netip.Addr{netip.MustParseAddr("127.0.0.1")}, local, ErrTarget},
	} {
		sc := ownServiceCheck{local: func() ([]net.Addr, error) { return tc.local, nil }}
		sc.proxyTransport.lookup = func(context.Context, string, string) ([]netip.Addr, error) { return tc.answers, nil }
		sc.proxyTransport.dial = func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("dial on unverifiable ownership")
			return nil, nil
		}
		if e := sc.check(t.Context(), selfConfig(true), true, true, ownerFixture); e != tc.want {
			t.Fatalf("unexpected result %v", e)
		}
	}
}

func TestCheckOwnServiceOnlyExactHealth(t *testing.T) {
	valid := ownerResponse(200, ownerJSON)
	req := &http.Request{Method: http.MethodGet}
	for _, v := range []string{valid, ownerResponse(200, `{"ok":true}`)} {
		if checkHealthReply([]byte(v), req) != nil {
			t.Fatal("valid self response refused")
		}
	}
	for i, bad := range []string{
		ownerResponse(200, `{"ok":false}`), ownerResponse(200, `{"ok":1}`), ownerResponse(200, `{"ok":true,"detail":0}`),
		ownerResponse(200, `{"ok":false,"ok":true}`), ownerResponse(503, ownerJSON), ownerResponse(302, ownerJSON),
		ownerResponse(200, strings.Repeat("x", maxHealthBytes+1)), valid + " ", valid + valid, valid[:len(valid)-1],
		strings.Replace(valid, "HTTP/1.1", "HTTP/1.0", 1), strings.Replace(valid, "application/json", "text/html", 1),
		strings.Replace(valid, "charset=utf-8", "charset=other", 1), strings.Replace(valid, "Content-Length: 12", "Content-Length: 1", 1),
		strings.Replace(valid, "Content-Length: 12\r\n", "", 1),
		strings.Replace(valid, "Connection: close", "Content-Length: 12", 1),
		strings.Replace(valid, "Connection: close", "Location: /next", 1),
		strings.Replace(valid, "Connection: close", "Content-Encoding: gzip", 1),
		strings.Replace(valid, "Connection: close", "Transfer-Encoding: chunked", 1),
		strings.Replace(valid, "Connection: close", " Broken: field", 1),
		strings.Replace(valid, "Connection: close", "X-Other: x\nLocation: /next", 1),
		strings.Replace(valid, "Connection: close", "X-Other: x\rY", 1),
	} {
		if e := checkHealthReply([]byte(bad), req); e != ErrProtocol {
			t.Errorf("accepted invalid reply #%d", i)
		}
	}
}

func TestCheckOwnServiceDoesNotFollowOrRetry(t *testing.T) {
	f := newCheckFixture(t, true)
	f.reply = strings.Replace(ownerResponse(302, ownerJSON), "Connection: close", "Location: /other", 1)
	if e := f.check.check(t.Context(), selfConfig(true), true, true, ownerFixture); e != ErrProtocol || f.gets.Load() != 1 || f.dials.Load() != 1 {
		t.Fatal("unexpected redirect behavior")
	}
	rejected := newCheckFixture(t, true)
	rejected.tunnelReply = "HTTP/1.1 407 Auth required\r\nContent-Length: 0\r\n\r\n"
	if e := rejected.check.check(t.Context(), selfConfig(true), true, true, ownerFixture); !errors.Is(e, ErrAuth) || rejected.gets.Load() != 0 || rejected.dials.Load() != 1 {
		t.Fatal("unexpected credential negotiation")
	}
	unknown := newCheckFixture(t, true)
	unknown.check.serviceRoots = x509.NewCertPool()
	if e := unknown.check.check(t.Context(), selfConfig(true), true, true, ownerFixture); e != ErrTLS || unknown.gets.Load() != 0 {
		t.Fatal("service request sent without certificate trust")
	}
}

func TestCheckOwnServiceNamesAndSeparateTrust(t *testing.T) {
	mismatch := newCheckFixture(t, true)
	mismatch.inner, mismatch.check.serviceRoots = testOwnerCert(t, "different.example.org")
	if e := mismatch.check.check(t.Context(), selfConfig(true), true, true, ownerFixture); e != ErrTLS || mismatch.gets.Load() != 0 {
		t.Fatal("request sent to a trusted certificate for another service")
	}
	untrustedProxy := newCheckFixture(t, false)
	untrustedProxy.check.proxyTransport.roots = x509.NewCertPool()
	if e := untrustedProxy.check.check(t.Context(), selfConfig(false), false, false, ownerFixture); e != ErrTLS ||
		untrustedProxy.connects.Load() != 0 || untrustedProxy.gets.Load() != 0 {
		t.Fatal("CONNECT sent without proxy certificate trust")
	}
	another := newCheckFixture(t, true)
	cfg := selfConfig(true)
	cfg.Provider = Webshare
	if e := another.check.check(t.Context(), cfg, true, true, ownerFixture); e != nil || another.gets.Load() != 1 {
		t.Fatal("second supported configuration label failed")
	}
}

func TestCheckOwnServiceCancellationAndBoundedResponse(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sc := ownServiceCheck{}
	sc.proxyTransport.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		cancel()
		return []netip.Addr{approvedIP}, nil
	}
	if e := sc.check(ctx, selfConfig(true), true, true, ownerFixture); e != context.Canceled {
		t.Fatal("lookup cancellation ignored")
	}
	tooLarge := newCheckFixture(t, true)
	tooLarge.reply = ownerResponse(200, strings.Repeat("x", maxHealthBytes*3))
	if e := tooLarge.check.check(t.Context(), selfConfig(true), true, true, ownerFixture); e != ErrProtocol || tooLarge.gets.Load() != 1 {
		t.Fatal("oversized response not rejected once")
	}
}
