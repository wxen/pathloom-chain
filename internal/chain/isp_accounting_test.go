package chain

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

// No request leaves this test. The fake dialer records the selected hop and
// deliberately fails. A single call cannot retry, rotate, or call the origin.
func TestAssignedISPSingleAttempt(t *testing.T) {
	for _, p := range []string{"proxy-seller", "webshare", "oxylabs"} {
		t.Run(p, func(t *testing.T) {
			app, _ := nodeFixture(t)
			ns := app.nodes
			item := nodeCommand{ID: "assigned", Label: "Confirmed", Provider: p, Transport: "ip", MetadataAccepted: true, Endpoint: "1.1.1.1:8443", Enabled: true}
			want := item.Endpoint
			if p == "oxylabs" {
				item.Endpoint = "https://disp.oxylabs.io:8001"
				item.MetadataAccepted = false
				item.Transport = "tls"
				want = "1.1.1.1:8001"
			}
			ns.resolve = func(_ context.Context, name string) ([]netip.Addr, error) {
				if name == "disp.oxylabs.io" {
					return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
				}
				if name == "service.example.org" {
					return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
				}
				t.Fatal("unrequested resolution")
				return nil, errOffline
			}
			var attempts []string
			ns.dial = func(_ context.Context, network, addr string) (net.Conn, error) {
				attempts = append(attempts, network+" "+addr)
				return nil, errOffline
			}
			adminTest(t, ns, "upstream", item)
			adminTest(t, ns, "upstream", nodeCommand{ID: "other", Label: "Unselected", Provider: "webshare", Transport: "ip", MetadataAccepted: true, Endpoint: "1.0.0.1:9000", Enabled: true})
			_, id, pw := issueTest(t, ns, "One", "device", "MATCH,assigned", 0)
			use, err := ns.start(t.Context(), id, pw, "")
			if err != nil {
				t.Fatal(err)
			}
			defer ns.finish(use)
			// Saving, previewing status and starting the local session cannot open a probe.
			for range 10 {
				_ = ns.snapshot("")
			}
			if len(attempts) != 0 {
				t.Fatal("unexpected background check")
			}
			version := ns.db.Version
			if conn, err := ns.openNode(t.Context(), use, "service.example.org", 443); conn != nil || err == nil {
				t.Fatal("expected the controlled dial error")
			}
			if len(attempts) != 1 || attempts[0] != "tcp "+want {
				t.Fatalf("unexpected attempts: %v", attempts)
			}
			if flow, err := ns.packetPath(use, "service.example.org", 443); flow != nil || err == nil || len(attempts) != 1 {
				t.Fatal("unsupported UDP must not go direct")
			}
			if version != ns.db.Version || !ns.db.Upstreams["assigned"].Enabled || use.ctx.Err() != nil {
				t.Fatal("failure changed the active policy or session")
			}
		})
	}
}

func TestConnectTransfersApplicationBytesUnchanged(t *testing.T) {
	for _, p := range []string{"webshare", "proxy-seller"} {
		t.Run(p, func(t *testing.T) {
			app, _ := nodeFixture(t)
			ns := app.nodes
			var attempts int
			const payload = "application-owned bytes"
			receipt := make(chan bool, 1)
			ns.dial = func(_ context.Context, network, addr string) (net.Conn, error) {
				attempts++
				left, right := net.Pipe()
				go func() {
					defer right.Close()
					_ = right.SetDeadline(time.Now().Add(3 * time.Second))
					in := bufio.NewReader(right)
					r, err := http.ReadRequest(in)
					if err != nil || r.Method != "CONNECT" || r.Host != "8.8.8.8:443" || r.Header.Get("Proxy-Authorization") != "" {
						receipt <- false
						return
					}
					if _, err = fmt.Fprint(right, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
						receipt <- false
						return
					}
					b := make([]byte, len(payload))
					_, err = io.ReadFull(in, b)
					receipt <- err == nil && string(b) == payload && in.Buffered() == 0
				}()
				return left, nil
			}
			e := nodeExit{exitFields: exitFields{ID: "confirmed", Label: "Enrolled", Enabled: true, Provider: p, Transport: "ip", Endpoint: "1.1.1.1:8080", MetadataAccepted: true}}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			sock, err := ns.openRoute(ctx, e, nodeTarget{address: netip.MustParseAddrPort("8.8.8.8:443")})
			if err != nil {
				t.Fatal(err)
			}
			defer sock.Close()
			if _, err = io.WriteString(sock, payload); err != nil || !<-receipt || attempts != 1 {
				t.Fatal("payload or connection count changed")
			}
		})
	}
}
