package upstream

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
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

const success = "HTTP/1.1 200 Connection Established\r\n\r\n"

type observed struct {
	request *http.Request
	state   tls.ConnectionState
}
type fixture struct {
	tr             transport
	server         *tls.Config
	seen           chan observed
	lookups, dials atomic.Int32
}

// Use an ephemeral certificate and an isolated loopback pair. The fixture never
// resolves a name or forwards a request, even when it acknowledges CONNECT.
func proxyFixture(t *testing.T, handler func(*tls.Conn, *bufio.Reader)) *fixture {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(42), DNSNames: []string{"proxy.example.test"},
		IPAddresses: []net.IP{proxyIP.AsSlice()}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, e := x509.CreateCertificate(rand.Reader, leaf, leaf, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	certificate, e := x509.ParseCertificate(der)
	if e != nil {
		t.Fatal(e)
	}
	f := &fixture{seen: make(chan observed, 1), server: &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, NextProtos: []string{"http/1.1"},
	}}
	f.tr.roots = x509.NewCertPool()
	f.tr.roots.AddCert(certificate)
	f.tr.lookup = func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if f.lookups.Add(1) > 1 || network != "ip" || host != "proxy.example.test." && host != "other.example.test." {
			return nil, errors.New("unexpected lookup")
		}
		return []netip.Addr{proxyIP, approvedV6}, nil
	}
	f.tr.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if f.dials.Add(1) > 1 || network != "tcp" || address != netip.AddrPortFrom(proxyIP, 8443).String() {
			return nil, errors.New("unexpected connection attempt")
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > setupLimit {
			t.Fatal("missing setup deadline")
		}
		listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal("cannot start a temporary loopback endpoint")
		}
		defer listener.Close()
		local, err := new(net.Dialer).DialContext(ctx, "tcp4", listener.Addr().String())
		if err != nil {
			return nil, err
		}
		_ = listener.SetDeadline(time.Now().Add(time.Second))
		remote, err := listener.Accept()
		if err != nil {
			local.Close()
			return nil, err
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer remote.Close()
			_ = remote.SetDeadline(time.Now().Add(4 * time.Second))
			conn := tls.Server(remote, f.server)
			if conn.Handshake() != nil {
				f.seen <- observed{}
				return
			}
			defer conn.Close()
			r := bufio.NewReader(conn)
			req, e := http.ReadRequest(r)
			f.seen <- observed{request: req, state: conn.ConnectionState()}
			if e == nil {
				handler(conn, r)
				_, _ = io.Copy(io.Discard, r)
			}
		}()
		t.Cleanup(func() {
			_ = local.Close()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Error("fixture not released")
			}
			if f.dials.Load() != 1 || f.lookups.Load() > 1 {
				t.Error("unexpected retry")
			}
		})
		return local, nil
	}
	return f
}

func (f *fixture) observation(t *testing.T) observed {
	t.Helper()
	select {
	case item := <-f.seen:
		return item
	case <-time.After(2 * time.Second):
		t.Fatal("fixture did not finish")
	}
	return observed{}
}

func TestTLSConnectAndBufferedPayload(t *testing.T) {
	for _, provider := range []string{Generic, Webshare, ProxySeller} {
		t.Run(provider, func(t *testing.T) {
			cfg := testConfig()
			cfg.Provider = provider
			destination := approvedIP
			if provider == Webshare {
				destination = approvedV6
			}
			f := proxyFixture(t, func(conn *tls.Conn, r *bufio.Reader) {
				// First bytes arrive in the same TLS write as the status line.
				if _, e := io.WriteString(conn, success+"prefetched"); e != nil {
					return
				}
				p := make([]byte, 4)
				if _, e := io.ReadFull(r, p); e == nil && string(p) == "ping" {
					_, _ = io.WriteString(conn, "pong")
				}
			})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			creds := testCredentials()
			conn, e := f.tr.open(ctx, cfg, creds, destination)
			if e != nil {
				t.Fatalf("fixture handshake failed: %v", e)
			}
			defer conn.Close()
			cancel() // Setup context must not kill a handed-off stream.
			item := f.observation(t)
			req := item.request
			if item.state.ServerName != "proxy.example.test" || item.state.Version != tls.VersionTLS13 ||
				item.state.NegotiatedProtocol != "http/1.1" {
				t.Fatal("wrong TLS identity or protocol")
			}
			authority := netip.AddrPortFrom(destination, 443).String()
			if req == nil || req.Proto != "HTTP/1.1" || req.Method != "CONNECT" || req.RequestURI != authority ||
				req.Host != authority || req.URL.Path != "" || req.URL.RawQuery != "" || req.ContentLength != 0 {
				t.Fatal("bad CONNECT authority")
			}
			want := "Basic " + base64.StdEncoding.EncodeToString([]byte(creds.Username+":"+creds.Password))
			if len(req.Header) != 2 || req.Header.Get("User-Agent") != "Pathloom-Chain/1" ||
				req.Header.Get("Proxy-Authorization") != want {
				t.Fatal("unexpected request metadata")
			}
			if e = conn.SetDeadline(time.Now().Add(time.Second)); e != nil {
				t.Fatal(e)
			}
			p := make([]byte, len("prefetched"))
			if _, e = io.ReadFull(conn, p); e != nil || string(p) != "prefetched" {
				t.Fatal("buffered data lost")
			}
			if _, e = io.WriteString(conn, "ping"); e != nil {
				t.Fatal("write failed")
			}
			if _, e = io.ReadFull(conn, p[:4]); e != nil || string(p[:4]) != "pong" {
				t.Fatal("read failed")
			}
		})
	}
}

func TestCredentialFreeProbe(t *testing.T) {
	for _, tt := range []struct {
		reply string
		want  error
	}{
		{success, nil},
		{"HTTP/1.1 407 Authentication Required\r\nProxy-Authenticate: Basic realm=\"fixture\"\r\nContent-Length: 0\r\n\r\n", ErrAuth},
	} {
		f := proxyFixture(t, func(c *tls.Conn, _ *bufio.Reader) { _, _ = io.WriteString(c, tt.reply) })
		cfg := Config{Provider: Generic, Endpoint: "https://" + proxyIP.String() + ":8443"}
		if e := f.tr.probe(t.Context(), cfg, approvedIP); !errors.Is(e, tt.want) {
			t.Fatalf("wrong probe result: %v", e)
		}
		got := f.observation(t)
		if got.request == nil || got.request.Header.Values("Proxy-Authorization") != nil ||
			got.request.Header.Values("Authorization") != nil || got.state.ServerName != "" || f.lookups.Load() != 0 {
			t.Fatal("unexpected DNS, SNI or credentials on an IP-only probe")
		}
	}
}

func TestUnverifiedTLSNeverReceivesCredentials(t *testing.T) {
	for _, scenario := range []string{"name", "trust", "version", "application-protocol"} {
		t.Run(scenario, func(t *testing.T) {
			cfg := testConfig()
			f := proxyFixture(t, func(*tls.Conn, *bufio.Reader) { t.Error("unexpected request on unverified connection") })
			switch scenario {
			case "name":
				cfg.Endpoint = "https://other.example.test:8443"
			case "trust":
				f.tr.roots = x509.NewCertPool()
			case "version":
				f.server.MaxVersion = tls.VersionTLS12
			case "application-protocol":
				f.server.NextProtos = []string{"fixture-incompatible"}
			}
			conn, e := f.tr.open(t.Context(), cfg, testCredentials(), approvedIP)
			if e != ErrTLS || conn != nil {
				t.Fatalf("expected terminal TLS failure, got %v", e)
			}
			if f.observation(t).request != nil {
				t.Fatal("application bytes reached an untrusted endpoint")
			}
		})
	}
}

func TestResponseBudgetAndCancellation(t *testing.T) {
	for _, manual := range []bool{true, false} {
		ctx, cancel := context.WithTimeout(t.Context(), 400*time.Millisecond)
		f := proxyFixture(t, func(c *tls.Conn, _ *bufio.Reader) {
			_, _ = io.WriteString(c, "HTTP/1.1 200")
			if manual {
				cancel()
			}
		})
		conn, e := f.tr.open(ctx, testConfig(), testCredentials(), approvedIP)
		cancel()
		want := error(ErrTimeout)
		if manual {
			want = context.Canceled
		}
		if conn != nil || !errors.Is(e, want) {
			t.Errorf("wrong cancellation status %v", e)
		}
	}
}

func TestReplyLimitsAndRedaction(t *testing.T) {
	for i, tc := range []struct {
		reply string
		want  error
	}{
		{success, nil},
		{"HTTP/1.1 200 OK\r\nProxy-Connection: keep-alive\r\n\r\n", nil},
		{"HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nUpgrade: something\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nConnection: Keep-Alive, ClOsE\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nLocation: /other\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nTrailer: Example\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nProxy-Connection: upgrade\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nX-A: x\r\n y\r\n\r\n", ErrProtocol},
		{"HTTP/1.0 200 OK\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\n\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nbad-header\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\nX-A: " + strings.Repeat("x", 8192) + "\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\n" + strings.Repeat("X-A: "+strings.Repeat("x", 5000)+"\r\n", 4) + "\r\n", ErrProtocol},
		{"HTTP/1.1 200 OK\r\n" + strings.Repeat("X-A: x\r\n", 65) + "\r\n", ErrProtocol},
		{"HTTP/1.1 100 Continue\r\n\r\n" + success, ErrProtocol},
		{"HTTP/1.1 302 Redirect\r\nLocation: https://private-fixture.invalid\r\n\r\n", ErrProtocol},
		{"HTTP/1.1 401 private-fixture\r\n\r\n", ErrAuth},
		{"HTTP/1.1 407 private-fixture\r\n\r\n", ErrAuth},
		{"HTTP/1.1 403 private-fixture\r\n\r\n", ErrDenied},
		{"HTTP/1.1 451 private-fixture\r\n\r\n", ErrDenied},
		{"HTTP/1.1 429 private-fixture\r\n\r\n", ErrQuota},
		{"HTTP/1.1 502 private-fixture\r\n\r\n", ErrUnavailable},
		{"HTTP/1.1 504 private-fixture\r\n\r\n", ErrTimeout},
	} {
		r := bufio.NewReaderSize(bytes.NewBufferString(tc.reply), 8192)
		e := readReply(t.Context(), r, &http.Request{Method: http.MethodConnect})
		if !errors.Is(e, tc.want) {
			t.Errorf("unexpected result for case %d: %v", i, e)
		}
		if e != nil && strings.Contains(e.Error(), "private-fixture") {
			t.Error("untrusted content in an error")
		}
	}
}

func TestStreamErrors(t *testing.T) {
	for _, tc := range []struct{ source, want error }{
		{nil, nil}, {io.EOF, io.EOF}, {net.ErrClosed, net.ErrClosed},
		{context.DeadlineExceeded, ErrTimeout}, {errors.New("fixture private text"), ErrUnavailable},
	} {
		if e := streamError(tc.source); !errors.Is(e, tc.want) {
			t.Error("unexpected public stream error")
		}
	}
}
