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

// All addresses in this file are fixture metadata. Valid requests use
// net.Pipe only. Neither a network nor real interface metadata is required.
func literalEndpoint() netip.AddrPort { return netip.AddrPortFrom(proxyIP, 9443) }
func syntheticLocal() ([]net.Addr, error) {
	return []net.Addr{&net.IPNet{IP: net.IPv4(127, 0, 0, 1), Mask: net.CIDRMask(8, 32)}}, nil
}

func TestIPAuthorizedBoundaries(t *testing.T) {
	tr := ipTransport{
		local: func() ([]net.Addr, error) { t.Fatal("unexpected interface query"); return nil, nil },
		dial:  func(context.Context, string, string) (net.Conn, error) { t.Fatal("unexpected dial"); return nil, nil },
	}
	ep := literalEndpoint()
	cases := []struct {
		provider string
		endpoint netip.AddrPort
		ack      bool
		target   netip.Addr
		err      error
	}{
		{ProxySeller, ep, false, approvedIP, ErrInsecure},
		{Webshare, ep, false, approvedV6, ErrInsecure},
		{Generic, ep, true, approvedIP, ErrConfig},
		{"", ep, true, approvedIP, ErrConfig},
		{"webshare ", ep, true, approvedIP, ErrConfig},
		{Webshare, netip.AddrPort{}, true, approvedIP, ErrConfig},
		{ProxySeller, netip.AddrPortFrom(proxyIP, 0), true, approvedIP, ErrConfig},
		{ProxySeller, netip.AddrPortFrom(approvedV6, 443), true, approvedIP, ErrConfig},
		{Webshare, netip.AddrPortFrom(netip.AddrFrom16(proxyIP.As16()), 443), true, approvedIP, ErrConfig},
		{ProxySeller, ep, true, netip.Addr{}, ErrTarget},
		{Webshare, ep, true, proxyIP, ErrTarget},
		{Webshare, ep, true, netip.AddrFrom16(approvedIP.As16()), ErrTarget},
	}
	for i, tc := range cases {
		c, e := tr.open(t.Context(), tc.provider, tc.endpoint, tc.ack, tc.target)
		if c != nil || !errors.Is(e, tc.err) {
			t.Fatalf("case %d failed before dial checks", i)
		}
	}
	for i, s := range []string{"127.0.0.1", "0.0.0.0", "10.80.0.2", "172.16.0.1", "192.168.0.2",
		"169.254.0.1", "100.64.0.1", "192.0.2.1", "203.0.113.1", "::1", "fc00::1234", "fe80::1%lo", "2001:db8::1"} {
		ip := netip.MustParseAddr(s)
		if _, e := tr.open(t.Context(), Webshare, netip.AddrPortFrom(ip, 443), true, approvedIP); e != ErrConfig {
			t.Errorf("special address allowed as endpoint #%d", i)
		}
		if _, e := tr.open(t.Context(), Webshare, ep, true, ip); e != ErrTarget {
			t.Errorf("special address allowed as target #%d", i)
		}
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e := DialIPAuthorized(canceled, Webshare, ep, false, approvedIP); e != ErrInsecure {
		t.Fatal("missing explicit opt-in")
	}
	if _, e := DialIPAuthorized(canceled, Webshare, ep, true, approvedIP); e != context.Canceled {
		t.Fatal("ignored cancellation")
	}
	if testConfig().Validate() != nil || (Config{Provider: Webshare, Endpoint: "http://proxy.example.test"}).Validate() != ErrInsecure {
		t.Fatal("ordinary TLS policy changed")
	}
}

func TestIPAuthorizedRejectsOwnAddresses(t *testing.T) {
	for i, tc := range []struct {
		entries       []net.Addr
		readErr, want error
	}{
		{nil, errors.New("private fixture"), ErrUnavailable},
		{nil, nil, ErrUnavailable},
		{[]net.Addr{&net.UnixAddr{}}, nil, ErrUnavailable},
		{[]net.Addr{(*net.IPAddr)(nil)}, nil, ErrUnavailable},
		{[]net.Addr{(*net.IPNet)(nil)}, nil, ErrUnavailable},
		{[]net.Addr{&net.IPNet{IP: net.IPv4(127, 0, 0, 1)}, &net.IPAddr{IP: proxyIP.AsSlice()}}, nil, ErrConfig},
		{[]net.Addr{&net.IPNet{IP: approvedIP.AsSlice()}}, nil, ErrTarget},
		{[]net.Addr{&net.IPAddr{IP: net.IP(approvedIP.AsSlice()).To16()}}, nil, ErrTarget},
	} {
		tr := ipTransport{local: func() ([]net.Addr, error) { return tc.entries, tc.readErr }}
		if _, e := tr.open(t.Context(), Webshare, literalEndpoint(), true, approvedIP); e != tc.want {
			t.Fatalf("unexpected result #%d", i)
		}
	}
}

type pipeAction func(net.Conn, *bufio.Reader)

func ipFixture(t *testing.T, target netip.Addr, action pipeAction) ipTransport {
	t.Helper()
	var calls atomic.Int32
	t.Cleanup(func() {
		if calls.Load() != 1 {
			t.Error("expected exactly one connection")
		}
	})
	return ipTransport{local: syntheticLocal, dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if calls.Add(1) != 1 || network != "tcp4" || addr != literalEndpoint().String() {
			return nil, errors.New("unexpected endpoint")
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > setupLimit {
			t.Fatal("missing setup deadline")
		}
		client, server := net.Pipe()
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer server.Close()
			_ = server.SetDeadline(time.Now().Add(3 * time.Second))
			reader := bufio.NewReader(server)
			req, e := http.ReadRequest(reader)
			expected := netip.AddrPortFrom(target, 443).String()
			if e != nil || req.Method != "CONNECT" || req.Proto != "HTTP/1.1" || req.Host != expected || req.RequestURI != expected ||
				req.URL.User != nil || req.ContentLength != 0 || len(req.TransferEncoding) != 0 || reader.Buffered() != 0 ||
				len(req.Header) != 1 || req.Header.Get("User-Agent") != "Pathloom-Chain/1" {
				t.Error("unexpected method, destination, metadata or authentication header")
				return
			}
			action(server, reader)
		}()
		t.Cleanup(func() {
			_ = client.Close()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Error("in-memory endpoint still open")
			}
		})
		return client, nil
	}}
}

func TestIPAuthorizedNoRetryAndNoAuthentication(t *testing.T) {
	for i, tc := range []struct {
		reply string
		want  error
	}{
		{"HTTP/1.1 407 Required\r\nProxy-Authenticate: Basic realm=\"fixture\"\r\n\r\n", ErrAuth},
		{"HTTP/1.1 403 fixture-private\r\n\r\n", ErrDenied},
		{"HTTP/1.1 429 Limited\r\n\r\n", ErrQuota},
		{"HTTP/1.1 302 Redirect\r\nLocation: https://other.example.test/\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nContent-Length: 9\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nX-Meta: " + strings.Repeat("a", maxHeaderBytes) + "\r\n\r\n", ErrProtocol},
		{"partial", ErrProtocol},
	} {
		tr := ipFixture(t, approvedV6, func(conn net.Conn, _ *bufio.Reader) { _, _ = io.WriteString(conn, tc.reply) })
		c, e := tr.open(t.Context(), ProxySeller, literalEndpoint(), true, approvedV6)
		if c != nil || e != tc.want {
			t.Fatalf("unexpected response classification #%d", i)
		}
	}
	attempts := 0
	tr := ipTransport{local: syntheticLocal, dial: func(context.Context, string, string) (net.Conn, error) {
		attempts++
		return nil, errors.New("fixture-private")
	}}
	if _, e := tr.open(t.Context(), Webshare, literalEndpoint(), true, approvedIP); e != ErrUnavailable || attempts != 1 {
		t.Fatal("unredacted error or retry")
	}
}

func TestIPAuthorizedInterruptsPartialReply(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tr := ipFixture(t, approvedIP, func(c net.Conn, _ *bufio.Reader) {
		_, _ = io.WriteString(c, "HTTP/1.1 200")
		cancel()
		_, _ = io.Copy(io.Discard, c)
	})
	if c, e := tr.open(ctx, Webshare, literalEndpoint(), true, approvedIP); e != context.Canceled || c != nil {
		t.Fatal("cancelled setup unexpectedly succeeded")
	}
}

func TestIPAuthorizedCallerVerifiesDestinationTLS(t *testing.T) {
	// A synthetic caller checks the service identity itself before a fixed GET.
	// The CONNECT layer neither chooses a hostname nor sees an HTTP credential.
	const host = "manual.example.test"
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{host},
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
	tr := ipFixture(t, approvedIP, func(c net.Conn, _ *bufio.Reader) {
		if _, e := io.WriteString(c, success); e != nil {
			t.Error("CONNECT failed")
			return
		}
		tlsServer := tls.Server(c, &tls.Config{
			Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13,
		})
		r := bufio.NewReader(tlsServer)
		req, e := http.ReadRequest(r)
		if e != nil || req.Method != "GET" || req.Host != host || req.URL.Path != "/manual" || tlsServer.ConnectionState().ServerName != host {
			t.Error("missing verified HTTPS read")
			return
		}
		_, _ = io.WriteString(tlsServer, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nOK")
		_, _ = io.Copy(io.Discard, tlsServer)
	})
	conn, e := tr.open(t.Context(), Webshare, literalEndpoint(), true, approvedIP)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	if e = conn.SetDeadline(time.Now().Add(2 * time.Second)); e != nil {
		t.Fatal(e)
	}
	tlsClient := tls.Client(conn, &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS13})
	if e = tlsClient.HandshakeContext(t.Context()); e != nil || len(tlsClient.ConnectionState().VerifiedChains) == 0 {
		t.Fatal("destination was not verified")
	}
	req, e := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+host+"/manual", nil)
	if e != nil || req.Write(tlsClient) != nil {
		t.Fatal("synthetic read failed")
	}
	reply, e := http.ReadResponse(bufio.NewReader(tlsClient), req)
	if e != nil {
		t.Fatal(e)
	}
	body, e := io.ReadAll(reply.Body)
	_ = reply.Body.Close()
	if e != nil || string(body) != "OK" {
		t.Fatal("unexpected response")
	}
}
