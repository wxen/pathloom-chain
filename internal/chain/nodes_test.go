package chain

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
)

func nodeFixture(test *testing.T) (*App, string) {
	test.Helper()
	folder, err := filepath.EvalSymlinks(test.TempDir())
	if err != nil {
		test.Fatal(err)
	}
	if err = os.Chmod(folder, 0700); err != nil {
		test.Fatal(err)
	}
	key := filepath.Join(folder, "test.key")
	if err = os.WriteFile(key, []byte(strings.Repeat("f8", 32)+"\n"), 0600); err != nil {
		test.Fatal(err)
	}
	cfg := webConfigForTest(test, Hub)
	cfg.Nodes = &NodeOptions{DevicePort: 18444, KeyFile: key}
	app := labApp(test, cfg)
	app.nodes, err = openNodes(cfg, folder)
	if err != nil {
		test.Fatal(err)
	}
	return app, folder
}
func adminTest(test *testing.T, ns *nodeService, op string, input nodeCommand) map[string]any {
	test.Helper()
	input.Version = ns.snapshot("")["version"].(uint64)
	output, err := ns.admin(op, input)
	if err != nil {
		test.Fatal(op, err)
	}
	return output
}
func issueTest(test *testing.T, ns *nodeService, name, kind, source string, quota int64) (string, string, string) {
	test.Helper()
	plan := adminTest(test, ns, "policy", nodeCommand{Name: name, Source: source})["id"].(string)
	id := adminTest(test, ns, "credential", nodeCommand{Policy: plan, Name: name + " workstation", Kind: kind, Concurrency: 4, Enabled: true, Quota: quota})["id"].(string)
	return plan, id, ns.db.Credentials[id].Password
}
func TestNodePolicyOrderAndPrivateRanges(test *testing.T) {
	app, _ := nodeFixture(test)
	ns := app.nodes
	adminTest(test, ns, "upstream", nodeCommand{ID: "uplink", Label: "Transit", Provider: "webshare", Transport: "ip", Endpoint: "1.1.1.1:8080", Enabled: true, MetadataAccepted: true})
	plan, err := (nodeCommand{Source: "DOMAIN,a.lab.example.org,REJECT\nDOMAIN-SUFFIX,example.org,DIRECT\nIP-CIDR,1.0.0.0/8,uplink\nIP-CIDR6,2606:4700::/32,REJECT\nMATCH,DIRECT"}).normalized(ns.db)
	if err != nil {
		test.Fatal(err)
	}
	for _, entry := range []struct {
		name, ip, result string
		index            int
	}{
		{"a.lab.example.org", "1.1.1.1", "deny", 1}, {"example.org", "1.1.1.1", "direct", 2},
		{"otherexample.org", "1.1.1.1", "uplink", 3}, {"", "2606:4700::1", "deny", 4}, {"", "8.8.8.8", "direct", 0},
	} {
		got := nodeDecision(plan, entry.name, netip.MustParseAddr(entry.ip))
		if got.Index != entry.index || got.Action != entry.result {
			test.Fatal("route order")
		}
	}
	for _, source := range []string{"MATCH,missing", "IP-CIDR,1.1.1.1/8,DIRECT\nMATCH,uplink", "DOMAIN-SUFFIX,example.org,DIRECT\nDOMAIN,ss.example.org,uplink\nMATCH,REJECT", "SCRIPT,remote,DIRECT\nMATCH,DIRECT", "MATCH,DIRECT\nMATCH,REJECT", "DOMAIN,example.org,DIRECT"} {
		if _, err = (nodeCommand{Source: source}).normalized(ns.db); err == nil {
			test.Error("unexpected valid rule")
		}
	}
	if reply, err := previewNode(plan, "otherexample.org"); err != nil || reply["needsAddress"] != true {
		test.Fatal("address-dependent preview")
	}
	ns.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("192.168.1.12")}, nil
	}
	for _, host := range []string{"127.0.0.1", "[::1]", "::1", "198.18.3.7", "mixed.example.org", "10.0.0.2", "169.254.169.254", "router.local", "::ffff:127.0.0.1"} {
		if _, err = ns.resolveTarget(test.Context(), host, 443, false); err == nil {
			test.Fatalf("invalid route %s", host)
		}
	}
}
func TestNodeAccountPersistenceAndMeter(test *testing.T) {
	app, dir := nodeFixture(test)
	ns := app.nodes
	plan, id, secret := issueTest(test, ns, "私有資料", "device", "MATCH,DIRECT", 1000)
	use, err := ns.start(test.Context(), id, secret, "")
	if err != nil {
		test.Fatal(err)
	}
	var charged atomic.Int32
	var tasks sync.WaitGroup
	for range 20 {
		tasks.Go(func() {
			if ns.debit(use, 100) == nil {
				charged.Add(1)
			}
		})
	}
	tasks.Wait()
	if charged.Load() != 10 || ns.db.Credentials[id].Used != 1000 {
		test.Fatal("quota not atomic")
	}
	ns.finish(use)
	if _, err = ns.start(test.Context(), id, secret, ""); !errors.Is(err, errQuota) {
		test.Fatal("exhausted account")
	}
	raw, err := os.ReadFile(ns.path)
	if err != nil || bytes.Contains(raw, []byte(secret)) || bytes.Contains(raw, []byte(id)) {
		test.Fatal("private state encryption")
	}
	snapshot, _ := json.Marshal(ns.snapshot("test"))
	if bytes.Contains(snapshot, []byte(secret)) || bytes.Contains(snapshot, []byte(deviceHash(secret))) {
		test.Fatal("state should not include key")
	}
	ns.stop()
	restored, err := openNodes(app.cfg, dir)
	if err != nil {
		test.Fatal(err)
	}
	app.nodes = restored
	if restored.db.Credentials[id].Used != 1000 || restored.db.Credentials[id].Policy != plan {
		test.Fatal("state recovery")
	}
	if _, err = restored.admin("revoke", nodeCommand{ID: id, Version: 1}); !errors.Is(err, errNodeConflict) {
		test.Fatal("stale write")
	}
	if err = os.WriteFile(app.cfg.Nodes.KeyFile, []byte(strings.Repeat("01", 32)), 0600); err != nil {
		test.Fatal(err)
	}
	if _, err = openNodes(app.cfg, dir); !errors.Is(err, errNodeStorage) {
		test.Fatal("wrong key accepted")
	}
}
func TestNodeExportIsolationAndRotation(test *testing.T) {
	app, _ := nodeFixture(test)
	ns := app.nodes
	_, device, pass := issueTest(test, ns, "My device", "device", "MATCH,DIRECT", 0)
	_, api, proxyKey := issueTest(test, ns, "API user", "api", "MATCH,DIRECT", 0)
	if _, err := ns.export([]string{api}, "mihomo"); err == nil {
		test.Fatal("api exported as device")
	}
	if _, err := ns.start(test.Context(), "", "", deviceHash(proxyKey)); err == nil {
		test.Fatal("api used as device")
	}
	for _, format := range []string{"mihomo", "shadowrocket", "nodes", "proxy"} {
		bundle, err := ns.export([]string{device}, format)
		if err != nil {
			test.Fatal(err)
		}
		data := bundle["content"].(string)
		if format == "nodes" {
			binaryData, decodeErr := base64.StdEncoding.DecodeString(data)
			if decodeErr != nil {
				test.Fatal(decodeErr)
			}
			data = string(binaryData)
		}
		if !strings.Contains(data, pass) || strings.Contains(data, proxyKey) {
			test.Fatal("incorrect isolation")
		}
		if format == "shadowrocket" && !strings.Contains(data, "FINAL,Pathloom") {
			test.Fatal("incorrect profile default")
		}
	}
	sub := adminTest(test, ns, "subscription", nodeCommand{Items: []string{device}, Format: "nodes", Name: "Mobile", Once: true})
	link, _ := url.Parse(sub["url"].(string))
	parts := strings.Split(link.Path, "/")
	if len(parts) != 4 || sub["expires"].(int64) > time.Now().Unix()+120 {
		test.Fatal("invalid delivery")
	}
	var received atomic.Int32
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			if _, err := ns.download(parts[2], parts[3]); err == nil {
				received.Add(1)
			}
		})
	}
	workers.Wait()
	if received.Load() != 1 {
		test.Fatal("one-use delivery")
	}
	renewal := adminTest(test, ns, "subscription", nodeCommand{Items: []string{device}, Format: "mihomo", Name: "Desktop"})
	if renewal["url"] == "" {
		test.Fatal("missing renewal")
	}
	use, err := ns.start(test.Context(), "", "", deviceHash(pass))
	if err != nil {
		test.Fatal(err)
	}
	defer ns.finish(use)
	adminTest(test, ns, "rotate", nodeCommand{ID: device})
	if use.ctx.Err() == nil || len(ns.db.Subscriptions) != 0 {
		test.Fatal("still active after rotation")
	}
	if _, err = ns.start(test.Context(), device, pass, ""); !errors.Is(err, errCredential) {
		test.Fatal("stale token")
	}
	if _, err = ns.export([]string{api}, "proxy"); err != nil {
		test.Fatal(err)
	}
}
func TestNodePlanUndoAndDeadline(test *testing.T) {
	app, _ := nodeFixture(test)
	ns := app.nodes
	plan, id, pass := issueTest(test, ns, "Examples", "api", "MATCH,DIRECT", 0)
	instant := time.Now()
	ns.now = func() time.Time { return instant }
	adminTest(test, ns, "credential", nodeCommand{ID: id, Policy: plan, Kind: "api", Name: "Example", Enabled: true, Expires: instant.Unix() + 10, RateDown: 1048576, Concurrency: 1})
	use, err := ns.start(test.Context(), id, pass, "")
	if err != nil {
		test.Fatal(err)
	}
	if _, err = ns.start(test.Context(), id, pass, ""); !errors.Is(err, errQuota) {
		test.Fatal("connection limit")
	}
	if use.live.down == nil || use.live.down.Limit() != 1048576 {
		test.Fatal("shared limiter")
	}
	adminTest(test, ns, "policy", nodeCommand{ID: plan, Name: "Examples", Source: "MATCH,REJECT"})
	if use.ctx.Err() == nil {
		test.Fatal("policy update not applied")
	}
	ns.finish(use)
	adminTest(test, ns, "undo-policy", nodeCommand{ID: plan})
	if ns.db.Policies[plan].Plan.Default != policy.Direct {
		test.Fatal("undo failed")
	}
	instant = instant.Add(10 * time.Second)
	if _, err = ns.start(test.Context(), id, pass, ""); !errors.Is(err, errCredential) {
		test.Fatal("expired")
	}
}
func TestNodeAdminUsesExistingSession(test *testing.T) {
	app, _ := nodeFixture(test)
	auth := syntheticAuth(app)
	if browserRequest(app, "/api/nodes", "").Code != 401 {
		test.Fatal("anonymous")
	}
	input := `{"version":1,"name":"Tokyo","source":"MATCH,DIRECT","id":""}`
	if browserRequest(app, "/api/nodes/policy", input, auth, func(req *http.Request) { req.Header.Del("X-CSRF-Token") }).Code != 401 {
		test.Fatal("csrf")
	}
	if response := browserRequest(app, "/api/nodes/policy", input, auth); response.Code != 200 {
		test.Fatal(response.Code)
	}
	if browserRequest(app, "/api/nodes/policy", input, auth).Code != 409 {
		test.Fatal("stale")
	}
	if browserRequest(app, "/api/nodes", "", auth).Code != 200 {
		test.Fatal("no state")
	}
	if browserRequest(app, "/classic", "").Code != 200 {
		test.Fatal("no classic")
	}
}
func TestNodeProxyAndDeviceTraffic(test *testing.T) {
	app, _ := nodeFixture(test)
	ns := app.nodes
	_, id, password := issueTest(test, ns, "Sample", "device", "MATCH,DIRECT", 0)
	ns.resolve = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("1.1.1.1")}, nil
	}
	ns.dial = func(ctx context.Context, network, target string) (net.Conn, error) {
		if target != "1.1.1.1:443" {
			return nil, errNodeAccess
		}
		client, other := net.Pipe()
		go func() {
			defer other.Close()
			_ = other.SetDeadline(time.Now().Add(4 * time.Second))
			_, _ = io.Copy(other, other)
		}()
		return client, nil
	}
	server := httptest.NewUnstartedServer(app)
	server.StartTLS()
	defer server.Close()
	channel, reader, code := testConnect(test, server, id, password, "docs.example.org:443")
	if code != 200 {
		test.Fatal("connect", code)
	}
	if _, err := channel.Write([]byte("ping")); err != nil {
		test.Fatal(err)
	}
	echo := make([]byte, 4)
	if _, err := io.ReadFull(reader, echo); err != nil || string(echo) != "ping" {
		test.Fatal("api echo")
	}
	channel.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}
	ctx, cancel := context.WithCancel(test.Context())
	defer cancel()
	app.nodes.host = "example.com"
	ended := make(chan error, 1)
	go func() { ended <- app.serveDevices(ctx, listener, server.TLS.Clone()) }()
	for _, method := range []byte{1, 3} {
		client, err := tls.Dial("tcp", listener.Addr().String(), &tls.Config{RootCAs: server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs, ServerName: "example.com", MinVersion: tls.VersionTLS13})
		if err != nil {
			test.Fatal(err)
		}
		_ = client.SetDeadline(time.Now().Add(4 * time.Second))
		header := []byte(fmt.Sprintf("%s\r\n%c", deviceHash(password), method))
		address := numericAddress(netip.MustParseAddrPort("1.1.1.1:443"))
		header = append(header, address...)
		header = append(header, '\r', '\n')
		if method == 3 {
			header = append(header, address...)
			header = binary.BigEndian.AppendUint16(header, 4)
			header = append(header, '\r', '\n')
		}
		if _, err = client.Write(append(header, []byte("pong")...)); err != nil {
			test.Fatal(err)
		}
		reply := bufio.NewReader(client)
		if method == 3 {
			host, port, err := readAuthority(reply)
			if err != nil || host != "1.1.1.1" || port != 443 {
				test.Fatal("datagram target")
			}
			var size [2]byte
			if _, err = io.ReadFull(reply, size[:]); err != nil || binary.BigEndian.Uint16(size[:]) != 4 || !endLine(reply) {
				test.Fatal("datagram framing")
			}
		}
		if _, err := io.ReadFull(reply, echo); err != nil || string(echo) != "pong" {
			test.Fatal("device echo", err)
		}
		_ = client.Close()
	}
	cancel()
	select {
	case <-ended:
	case <-time.After(time.Second * 3):
		test.Fatal("listener didn't stop")
	}
	adminTest(test, ns, "revoke", nodeCommand{ID: id})
	if _, _, code = testConnect(test, server, id, password, "docs.example.org:443"); code != 407 {
		test.Fatal("revoked")
	}
}
