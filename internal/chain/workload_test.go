package chain

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPortChecksAreOnlyDatedInventory(t *testing.T) {
	c := fixtureAuthConfig(Site)
	item := PortCheck{Port: 4, At: time.Now().Add(-time.Hour).Unix(), Method: "counters", Mbps: 1000, Duplex: "full"}
	c.Sites[0].Checks = []PortCheck{item}
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	if c.permits(Target{"lab", 3}) || len(c.scopes()) != 2 {
		t.Fatal("observation changed scope")
	}
	for _, update := range []func(*PortCheck){
		func(v *PortCheck) { v.Port = 3 }, func(v *PortCheck) { v.At = 0 }, func(v *PortCheck) { v.At = time.Now().Unix() + 120 },
		func(v *PortCheck) { v.Method = "automatic" }, func(v *PortCheck) { v.Mbps = 0 }, func(v *PortCheck) { v.Duplex = "half" },
	} {
		next := item
		update(&next)
		c.Sites[0].Checks = []PortCheck{next}
		if c.validate() == nil {
			t.Fatal("invalid observation accepted")
		}
	}
	c.Sites[0].Checks = []PortCheck{item, item}
	if c.validate() == nil {
		t.Fatal("duplicates accepted")
	}
}

func TestLiveStatusDoesNotExtendSession(t *testing.T) {
	a := labApp(t, webConfigForTest(t, Site))
	current := time.Now()
	a.now = func() time.Time { return current }
	key := syntheticAuth(a)
	c, pass := createTestClient(t, a, 1024)
	if w := browserRequest(a, "/api/live", ""); w.Code != 401 {
		t.Fatal("unauthenticated live state")
	}
	current = current.Add(idle - time.Second)
	w := browserRequest(a, "/api/live", "", key)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("status", w.Code)
	}
	for _, private := range []string{pass, c.ID, approvedHost, "csrf", "clients", "readiness", "bindings"} {
		if bytes.Contains(w.Body.Bytes(), []byte(private)) {
			t.Fatal("unexpected private data in status")
		}
	}
	current = current.Add(time.Second)
	if browserRequest(a, "/api/live", "", key).Code != 401 {
		t.Fatal("background poll kept the console unlocked")
	}
}

func startWorker(t *testing.T, a *App) string {
	t.Helper()
	dir, e := os.MkdirTemp("/tmp", "pl-test-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "test.sock")
	ln, e := net.Listen("unix", path)
	if e != nil {
		t.Fatal(e)
	}
	srv := listener("", http.HandlerFunc(a.workloadHandler))
	t.Cleanup(func() { srv.Close(); ln.Close() })
	go func() { _ = srv.Serve(ln) }()
	return path
}
func workerRequest(t *testing.T, path, method, host, headers string, want int) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, e := net.DialTimeout("unix", path, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	uri := host
	if method == "GET" {
		uri = "/healthz"
	}
	if _, e = fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: %s\r\n%s\r\n", method, uri, host, headers); e != nil {
		t.Fatal(e)
	}
	reader := bufio.NewReader(conn)
	response, e := http.ReadResponse(reader, &http.Request{Method: method})
	if e != nil {
		t.Fatal(e)
	}
	if response.StatusCode != want {
		t.Fatalf("%s expected %d got %d", method, want, response.StatusCode)
	}
	if method != "CONNECT" || want != 200 {
		response.Body.Close()
		conn.Close()
	}
	return conn, reader
}
func TestUnixWorkerCannotBeUsedFromManagement(t *testing.T) {
	cfg := webConfigForTest(t, Site)
	cfg.Web.WorkloadSocket = true
	a := labApp(t, cfg)
	var count atomic.Int64
	fakeOrigin(t, a, &count)
	socket := startWorker(t, a)
	client, _ := createTestClient(t, a, 4096)
	host := approvedHost + ":443"
	workerRequest(t, socket, "GET", "localhost", "", 503)
	workerRequest(t, socket, "CONNECT", host, "", 403)
	if e := a.assignWorkload(a.store.view().Version, client.ID); e != nil {
		t.Fatal(e)
	}
	workerRequest(t, socket, "GET", "localhost", "", 200)
	workerRequest(t, socket, "CONNECT", host, "Proxy-Authorization: Basic invalid\r\n", 403)
	workerRequest(t, socket, "CONNECT", "other.example.org:443", "", 403)
	workerRequest(t, socket, "CONNECT", host, "Cookie: admin=untrusted\r\n", 403)
	workerRequest(t, socket, "CONNECT", host, "Origin: https://example.org\r\n", 403)
	workerRequest(t, socket, "CONNECT", host, "Content-Length: 8\r\n", 403)
	if count.Load() != 0 {
		t.Fatal("unexpected dial")
	}
	conn, reader := workerRequest(t, socket, "CONNECT", host, "", 200)
	roundTripText(t, conn, reader, "test payload")
	if e := a.assignWorkload(a.store.view().Version, ""); e != nil {
		t.Fatal(e)
	}
	testClosed(t, conn, reader)
	workerRequest(t, socket, "GET", "localhost", "", 503)
	if count.Load() != 1 {
		t.Fatal("wrong worker connection count")
	}
	if e := a.assignWorkload(a.store.view().Version, client.ID); e != nil {
		t.Fatal(e)
	}
	if _, _, e := a.manageClient(clientChange{ID: client.ID, Version: a.store.view().Version}, "revoke"); e != nil {
		t.Fatal(e)
	}
	if a.store.view().Workload != "" {
		t.Fatal("revoked credential retained")
	}
	workerRequest(t, socket, "CONNECT", host, "", 403)
}

func TestScopeChangeFreezesIssuedAccess(t *testing.T) {
	for _, role := range []string{Site, Hub} {
		a := labApp(t, webConfigForTest(t, role))
		client, pass := createTestClient(t, a, 1024)
		original := a.cfg.Web
		change := *original
		change.Domains = []string{approvedHost}
		a.cfg.Web = &change
		if _, e := a.identifyClient(client.ID, pass); !errors.Is(e, errHold) {
			t.Fatal("changed scope accepted")
		}
		if a.networkLease(a.store.view()).Ready || a.previewWeb(approvedHost, "direct", managed, a.store.view()) {
			t.Fatal("changed scope shown as ready")
		}
		if _, _, e := a.manageClient(clientChange{ID: client.ID, Version: a.store.view().Version}, "rotate"); !errors.Is(e, errHold) {
			t.Fatal("frozen scope rotated")
		}
		a.cfg.Web = nil
		if a.networkLease(a.store.view()).Ready {
			t.Fatal("deleting web configuration removed local guard")
		}
		a.cfg.Web = &change
		if _, _, e := a.manageClient(clientChange{ID: client.ID, Version: a.store.view().Version}, "revoke"); e != nil {
			t.Fatal(e)
		}
		a.cfg.Web = original
		if _, e := a.identifyClient(client.ID, pass); e == nil {
			t.Fatal("revoked credential usable after restore")
		}
	}
}
func TestConcurrentQuotaNeverOverdraws(t *testing.T) {
	a := labApp(t, webConfigForTest(t, Site))
	c, key := createTestClient(t, a, 9)
	p, e := a.identifyClient(c.ID, key)
	if e != nil {
		t.Fatal(e)
	}
	ticket, e := a.ticket(a.store.view(), p, approvedHost)
	if e != nil {
		t.Fatal(e)
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			if e := a.charge(ticket, 3); e == nil {
				successes.Add(1)
			} else if !errors.Is(e, errQuota) {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 3 || a.store.view().Clients[c.ID].Used != 9 || a.streams.counted.Load() != 9 {
		t.Fatal("quota race")
	}
	if _, secret, e := a.manageClient(clientChange{Version: a.store.view().Version, ID: c.ID}, "rotate"); e == nil || secret != "" {
		t.Fatal("exhausted credential rotated")
	}
}
func TestScopeAndLeaseStrictness(t *testing.T) {
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	cfg := webConfigForTest(t, Site)
	cfg.Web.Readiness = filepath.Join(dir, "ready")
	a := labApp(t, cfg)
	now := time.Now()
	a.now = func() time.Time { return now }
	for _, entry := range []struct {
		at       int64
		ready    bool
		reason   string
		expected string
	}{
		{1, true, "ok", "stale"}, {-10, true, "ok", "stale"}, {-8, true, "ok", "ok"}, {0, false, "filter", "filter"}, {0, true, "filter", "unknown"},
	} {
		body := fmt.Sprintf(`{"schema":1,"checked":%d,"ready":%t,"reason":%q}`, now.Unix()+entry.at, entry.ready, entry.reason)
		if e := atomicFile(cfg.Web.Readiness, []byte(body)); e != nil {
			t.Fatal(e)
		}
		if l := a.leaseState(); l.Reason != entry.expected || l.Ready != (entry.expected == "ok") {
			t.Fatal(l, entry)
		}
	}
	for _, input := range []string{strings.Repeat("x", 513), `{"schema":1,"ready":true,"ready":false,"reason":"ok","checked":1}`} {
		if e := atomicFile(cfg.Web.Readiness, []byte(input)); e != nil {
			t.Fatal(e)
		}
		if a.leaseState().Ready {
			t.Fatal("malformed lease allowed")
		}
	}
}
