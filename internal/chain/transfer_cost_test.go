package chain

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// These counters are attached only to the test client, below TLS. The test
// never opens a system capture or reads credentials from an installation.
type trialWire struct {
	net.Conn
	read, sent atomic.Int64
}

func (c *trialWire) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.read.Add(int64(n))
	return n, err
}
func (c *trialWire) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.sent.Add(int64(n))
	return n, err
}

type trialResult struct {
	wire, bytes int64
	err         error
}

// The device and hub run in the same process. The remote content producer
// is a memory pipe. No public resolver, upstream, interface or account is used.
func TestTransferCost(t *testing.T) {
	total := int64(1 << 20)
	if os.Getenv("PATHLOOM_TRANSFER_TRIAL") == "full" {
		total = 256 << 20
	}
	block := make([]byte, 32768)
	for i := range block {
		block[i] = byte(41*i + 17)
	}
	for _, parallel := range []int{1, 4} {
		t.Run(fmt.Sprintf("streams-%d", parallel), func(t *testing.T) {
			count := total / int64(parallel)
			var expected uint32
			for written := int64(0); written < count; written += int64(len(block)) {
				expected = crc32.Update(expected, crc32.IEEETable, block)
			}
			app, _ := nodeFixture(t)
			ns := app.nodes
			defer ns.stop()
			_, id, password := issueTest(t, ns, "Loopback sample", "device", "MATCH,DIRECT", 0)
			cert := httptest.NewTLSServer(http.NotFoundHandler())
			defer cert.Close()
			ns.host = "example.com"
			config := cert.TLS.Clone()
			config.MinVersion = tls.VersionTLS13
			roots := cert.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			until, _ := ctx.Deadline()
			ns.resolve = func(context.Context, string) ([]netip.Addr, error) {
				return nil, fmt.Errorf("unexpected resolution")
			}
			// The policy validator requires a public numeric address. As in
			// TestNodeProxyAndDeviceTraffic it is a synthetic label only.
			label := netip.MustParseAddrPort("1.1.1.1:443")
			ns.dial = func(_ context.Context, network, address string) (net.Conn, error) {
				if network != "tcp" || address != label.String() {
					return nil, fmt.Errorf("unexpected route")
				}
				hub, source := net.Pipe()
				go func() {
					defer source.Close()
					_ = source.SetDeadline(until)
					for pos := int64(0); pos < count; pos += int64(len(block)) {
						if n, e := source.Write(block); e != nil || n != len(block) {
							return
						}
					}
					// Wait for the reader before closing the simulated origin.
					_, _ = io.Copy(io.Discard, source)
				}()
				return hub, nil
			}
			done := make(chan error, 1)
			go func() { done <- app.serveDevices(ctx, listener, config) }()
			start := time.Now()
			run := func() (int64, int64, error) {
				raw, err := (&net.Dialer{}).DialContext(ctx, "tcp4", listener.Addr().String())
				if err != nil {
					return 0, 0, err
				}
				defer raw.Close()
				if err = raw.SetDeadline(until); err != nil {
					return 0, 0, err
				}
				meter := &trialWire{Conn: raw}
				client := tls.Client(meter, &tls.Config{ServerName: ns.host, RootCAs: roots, MinVersion: tls.VersionTLS13})
				if err = client.HandshakeContext(ctx); err != nil {
					return 0, 0, err
				}
				frame := bytes.NewBufferString(deviceHash(password) + "\r\n")
				frame.WriteByte(1)
				frame.Write(numericAddress(label))
				frame.WriteString("\r\n")
				if _, err = client.Write(frame.Bytes()); err != nil {
					return 0, 0, err
				}
				sum := crc32.NewIEEE()
				n, err := io.CopyN(sum, client, count)
				if err != nil || n != count || sum.Sum32() != expected {
					return 0, 0, fmt.Errorf("incomplete test payload")
				}
				if err = client.Close(); err != nil {
					return 0, 0, err
				}
				return meter.sent.Load() + meter.read.Load(), n, nil
			}
			results := make(chan trialResult, parallel)
			for i := 0; i < parallel; i++ {
				go func() { wire, n, err := run(); results <- trialResult{wire, n, err} }()
			}
			var wire, n int64
			for i := 0; i < parallel; i++ {
				out := <-results
				if out.err != nil {
					t.Fatal(out.err)
				}
				wire += out.wire
				n += out.bytes
			}
			elapsed := time.Since(start)
			cancel()
			select {
			case <-done:
			case <-time.After(4 * time.Second):
				t.Fatal("did not stop loopback listener")
			}
			ns.mu.Lock()
			debit := ns.db.Credentials[id].Used
			ns.mu.Unlock()
			if n != total || debit != n || wire <= n || wire > n+n/10 {
				t.Fatalf("unexpected payload, debit and client stream: %d %d %d", n, debit, wire)
			}
			t.Logf("loopback os=%s arch=%s procs=%d streams=%d payload=%d debit=%d tlsStream=%d elapsed_us=%d",
				runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0), parallel, n, debit, wire, elapsed.Microseconds())
		})
	}
}
