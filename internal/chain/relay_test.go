package chain

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
)

var managed = Target{"lab", 3}

const logicalName = "report.example.test"

func labConfig(role string) Config {
	c := Config{
		Title: "Test controller", Role: role, Listen: "127.0.0.1:18443", Hosts: []string{"127.0.0.1"}, RequireOTP: role == Hub,
		Sites:   []Switch{{ID: "lab", Label: "Test", Model: "TL-SG108E", Labels: []string{"1", "2", "3", "4", "5", "6", "7", "8"}, Enabled: []int{3}}},
		Origins: []Origin{{Domain: logicalName, Group: "direct", Label: "Report", URL: "builtin:status"}},
		Start:   policy.Plan{Default: "direct"},
	}
	return c
}
func labApp(t *testing.T, c Config) *App {
	t.Helper()
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(t.TempDir(), "state")
	if e := privateDir(dir); e != nil {
		t.Fatal(e)
	}
	b, e := encode(initial(c))
	if e != nil {
		t.Fatal(e)
	}
	if e = atomicFile(filepath.Join(dir, "state.json"), b); e != nil {
		t.Fatal(e)
	}
	v, e := openVault(dir, c)
	if e != nil {
		t.Fatal(e)
	}
	a := &App{cfg: c, store: v, client: outboundClient(), auth: access(), now: time.Now}
	t.Cleanup(a.Close)
	return a
}
func labGrant(t *testing.T, a *App, limit int64) (grantInfo, string) {
	t.Helper()
	g, code, e := a.issue(grantRequest{Version: a.store.view().Version, Name: "Test", Target: managed, Days: 1, Limit: limit, Domains: []string{logicalName}})
	if e != nil || code == "" {
		t.Fatal(e)
	}
	return g, code
}
func labRequest(t *testing.T, a *App, limit int64) (grantInfo, string) {
	t.Helper()
	_, code := labGrant(t, a, limit)
	g, secret, e := a.redeem(managed, code)
	if e != nil {
		t.Fatal(e)
	}
	return g, secret
}
func testHTTP(a *App, path string, body any, auth string) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "https://127.0.0.1:18443"+path, bytes.NewReader(data))
	// A server receives a normal origin-form request, not a forward-proxy URI.
	req.URL.Scheme = ""
	req.URL.Host = ""
	req.RequestURI = req.URL.RequestURI()
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	return w
}

func TestOnlyPL3(t *testing.T) {
	a := labApp(t, labConfig(Hub))
	version := a.store.view().Version
	for _, p := range []int{-1, 0, 1, 2, 4, 5, 6, 7, 8, 9} {
		bad := Target{"lab", p}
		for _, undo := range []bool{false, true} {
			e := a.changePlan(version, []Target{managed, bad}, policy.Plan{Default: "deny"}, undo)
			if !errors.Is(e, errScope) || a.store.view().Version != version {
				t.Fatalf("accepted batch %d, %v", p, e)
			}
		}
		if _, _, e := a.issue(grantRequest{Version: version, Target: bad, Days: 1, Name: "Blocked", Limit: 999, Domains: []string{logicalName}}); !errors.Is(e, errScope) {
			t.Fatalf("issued for port %d", p)
		}
	}
	if _, e := a.targetList([]Target{managed, managed}); e == nil {
		t.Error("duplicate target")
	}
	if _, e := a.targetList([]Target{{"other", 3}}); e == nil {
		t.Error("cross-site scope")
	}
	if e := a.changePlan(version, []Target{managed}, policy.Plan{Default: "deny"}, false); e != nil {
		t.Fatal(e)
	}
	if e := a.changePlan(version, []Target{managed}, policy.Plan{}, true); e != errConflict {
		t.Fatal(e)
	}
	if e := a.changePlan(version+1, []Target{managed}, policy.Plan{}, true); e != nil {
		t.Fatal(e)
	}
	if a.store.view().Plans[managed.key()].Default != "direct" {
		t.Error("restore failed")
	}
}
func TestMultipleSwitchesAndAllEightSlots(t *testing.T) {
	c := labConfig(Hub)
	for i := 1; i <= 8; i++ {
		c.Sites[0].Enabled = []int{i}
		if !c.permits(Target{"lab", i}) {
			t.Fatalf("cannot manage position %d", i)
		}
	}
	c.Sites[0].Enabled = []int{3, 4}
	other := c.Sites[0]
	other.ID = "second"
	other.Enabled = []int{2, 3}
	c.Sites = append(c.Sites, other)
	a := labApp(t, c)
	ts := []Target{{"lab", 4}, {"second", 3}}
	if e := a.changePlan(1, ts, policy.Plan{Default: "deny"}, false); e != nil {
		t.Fatal(e)
	}
	d := a.store.view()
	for _, key := range []string{"lab/3", "lab/4", "second/2", "second/3"} {
		blocked := key == "lab/4" || key == "second/3"
		if (d.Plans[key].Default == "deny") != blocked {
			t.Fatalf("cross-target write for %s", key)
		}
	}
}
func TestStateRejection(t *testing.T) {
	c := labConfig(Hub)
	a := labApp(t, c)
	g, secret := labRequest(t, a, 512)
	if e := a.store.view().valid(c); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(a.store.path)
	if e != nil || bytes.Contains(raw, []byte(secret)) {
		t.Fatal("unexpected raw credential in hub state")
	}
	if _, e := openVault(filepath.Dir(a.store.path), c); e == nil {
		t.Fatal("second writer allowed")
	}
	c.Origins[0].URL = "http://127.0.0.1:19999/report"
	if e := a.store.view().valid(c); e == nil {
		t.Fatal("old grant inherited a new service")
	}
	c = labConfig(Hub)
	var restored database
	if e := json.Unmarshal(raw, &restored); e != nil {
		t.Fatal(e)
	}
	item := restored.Grants[g.ID]
	item.CodeHash = hash("stale")
	restored.Grants[g.ID] = item
	if e := restored.valid(c); e == nil {
		t.Error("active grant also has pairing code")
	}
	item.CodeHash = ""
	item.Activated = item.RedeemBy
	restored.Grants[g.ID] = item
	if e := restored.valid(c); e == nil {
		t.Error("time sequence")
	}
	c.Sites[0].Enabled = []int{4}
	if e := a.store.view().valid(c); e != errScope {
		t.Error("site scope changed")
	}
}
func TestStateOTPHistory(t *testing.T) {
	c := labConfig(Hub)
	for _, in := range []struct {
		step int64
		tag  string
	}{{-1, ""}, {1, ""}, {1, "broken"}, {0, hash("salt")}} {
		d := initial(c)
		d.LastOTP = in.step
		d.OTPTag = in.tag
		if d.valid(c) == nil {
			t.Fatal("invalid OTP history accepted")
		}
	}
	d := initial(c)
	d.LastOTP = 1
	d.OTPTag = hash("salt")
	if err := d.valid(c); err != nil {
		t.Fatal(err)
	}
}
func TestGrantExpirationAndSingleUse(t *testing.T) {
	a := labApp(t, labConfig(Hub))
	now := time.Now()
	a.now = func() time.Time { return now }
	g, code := labGrant(t, a, 2048)
	if _, _, e := a.redeem(Target{"lab", 4}, code); e != errCredential {
		t.Fatal("wrong port accepted")
	}
	now = now.Add(5 * time.Minute)
	if _, s, e := a.redeem(managed, code); e != errCredential || s != "" {
		t.Fatal("expired code")
	}
	if _, _, e := a.issue(grantRequest{Version: a.store.view().Version, Target: managed, ID: g.ID, Days: 1, Limit: 4096, Name: "expired", Domains: g.Domains}); e == nil {
		t.Fatal("resurrected expired code")
	}
	_, code = labGrant(t, a, 1024)
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if _, _, e := a.redeem(managed, code); e == nil {
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Error("not single-use")
	}
	g, token := labRequest(t, a, 300)
	request := readInput{managed, logicalName}
	if _, e := a.serveGrant(t.Context(), readInput{Target{"other", 3}, logicalName}, token); e != errCredential {
		t.Error("cross-site token")
	}
	if _, e := a.serveGrant(t.Context(), readInput{managed, "other.example.test"}, token); e != errDenied {
		t.Error("unauthorized domain")
	}
	now = time.Unix(g.Expires, 0)
	if _, e := a.serveGrant(t.Context(), request, token); e != errCredential {
		t.Error("expired grant")
	}
}
func TestConcurrentQuotaIsAtomic(t *testing.T) {
	a := labApp(t, labConfig(Hub))
	raw, e := a.readOrigin(t.Context(), a.cfg.Origins[0])
	if e != nil {
		t.Fatal(e)
	}
	g, token := labRequest(t, a, int64(2*len(raw)))
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			got, e := a.serveGrant(t.Context(), readInput{managed, logicalName}, token)
			if e == nil && bytes.Equal(got.Body, raw) {
				successes.Add(1)
			} else if e != errQuota || len(got.Body) != 0 {
				t.Error("unaccounted response", e)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 2 || a.store.view().Grants[g.ID].Used != g.Limit {
		t.Fatal("quota mismatch")
	}
	if e = a.revoke(a.store.view().Version, g.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.serveGrant(t.Context(), readInput{managed, logicalName}, token); e != errCredential {
		t.Error("revoked grant")
	}
}
func TestRevokeInFlight(t *testing.T) {
	entered := make(chan struct{})
	resume := make(chan struct{})
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Forwarded-For") != "" {
			t.Error("forwarded sensitive header")
		}
		close(entered)
		<-resume
		fmt.Fprint(w, "withhold")
	}))
	defer origin.Close()
	c := labConfig(Hub)
	c.Origins[0].URL = origin.URL + "/read"
	a := labApp(t, c)
	g, token := labRequest(t, a, 128)
	done := make(chan error, 1)
	go func() {
		result, e := a.serveGrant(t.Context(), readInput{managed, logicalName}, token)
		if len(result.Body) > 0 {
			t.Error("released after revoke")
		}
		done <- e
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		close(resume)
		t.Fatal("backend not reached")
	}
	e := a.revoke(a.store.view().Version, g.ID)
	close(resume)
	if e != nil {
		t.Fatal(e)
	}
	if e := <-done; e != errCredential {
		t.Fatalf("revoke: %v", e)
	}
	if a.store.view().Grants[g.ID].Used != 0 {
		t.Error("charged a withheld response")
	}
}
func TestNoRedirectAndResponseLimit(t *testing.T) {
	var called atomic.Bool
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/elsewhere", 302)
		case "/big":
			fmt.Fprint(w, strings.Repeat("a", MaxBody+1))
		default:
			called.Store(true)
		}
	}))
	defer h.Close()
	a := labApp(t, labConfig(Hub))
	for _, suffix := range []string{"/redirect", "/big"} {
		if b, e := a.readOrigin(t.Context(), Origin{URL: h.URL + suffix}); len(b) > 0 || e != errOffline || called.Load() {
			t.Fatalf("unsafe response %s", suffix)
		}
	}
}
func TestEndToEndTLSNoAlternativeRoute(t *testing.T) {
	h := labApp(t, labConfig(Hub))
	var requests atomic.Int32
	svc := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/link/read" {
			requests.Add(1)
		}
		h.ServeHTTP(w, r)
	}))
	defer svc.Close()
	h.cfg.Listen = strings.TrimPrefix(svc.URL, "https://")
	c := labConfig(Site)
	c.Peers = []Peer{{"lab-hub", "Hub", svc.URL}}
	c.Start = policy.Plan{Default: "lab-hub"}
	a := labApp(t, c)
	roots := x509.NewCertPool()
	roots.AddCert(svc.Certificate())
	a.client.Transport.(*http.Transport).TLSClientConfig.RootCAs = roots
	req := readInput{managed, logicalName}
	if result, e := a.read(t.Context(), req); e != errUnpaired || len(result.Body) != 0 {
		t.Error("fell back without a pairing", e)
	}
	g, code := labGrant(t, h, 1024)
	pair := pairInput{1, managed, "lab-hub", code}
	if e := a.pair(t.Context(), pair); e != nil {
		t.Fatal(e)
	}
	current := a.store.view()
	creds := current.Bindings["lab/3/lab-hub"].Secret
	for _, app := range []*App{a, h} {
		value, _ := json.Marshal(app.snapshot("csrf"))
		for _, s := range []string{creds, code, svc.URL, hash(creds), hash(code)} {
			if bytes.Contains(value, []byte(s)) {
				t.Fatal("snapshot contained hidden data")
			}
		}
	}
	if e := current.valid(a.cfg); e != nil {
		t.Fatal(e)
	}
	if _, e := a.read(t.Context(), readInput{managed, "nonexistent.test"}); e != errCatalog || requests.Load() != 0 {
		t.Fatal("sent unmanaged domain")
	}
	result, e := a.read(t.Context(), req)
	if e != nil || !bytes.Contains(result.Body, []byte(`"role":"hub"`)) || requests.Load() != 1 {
		t.Fatal("unexpected delivery", e)
	}
	if e := h.revoke(h.store.view().Version, g.ID); e != nil {
		t.Fatal(e)
	}
	if result, e = a.read(t.Context(), req); e != errCredential || len(result.Body) > 0 || requests.Load() != 2 {
		t.Fatal("should stop on revocation", e)
	}
	if _, e := a.read(t.Context(), req); e != errCredential || requests.Load() != 2 {
		t.Fatal("sent domain for suspended binding")
	}
	pair.Version = a.store.view().Version
	if e = a.unpair(pair); e != nil {
		t.Fatal(e)
	}
	_, code = labGrant(t, h, 1024)
	pair.Code = code
	pair.Version = a.store.view().Version
	if e := a.pair(t.Context(), pair); e != nil {
		t.Fatal(e)
	}
	pair.Version = a.store.view().Version
	if e := a.refresh(t.Context(), pair); e != nil {
		t.Fatal(e)
	}
	svc.Close()
	if result, e = a.read(t.Context(), req); e != errOffline || len(result.Body) > 0 {
		t.Fatal("failed over to local origin", e)
	}
	if e := a.changePlan(a.store.view().Version, []Target{managed}, policy.Plan{Default: "direct"}, false); e != nil {
		t.Fatal(e)
	}
	if result, e = a.read(t.Context(), req); e != nil || !bytes.Contains(result.Body, []byte(`"role":"site"`)) {
		t.Fatal("explicit local route failed", e)
	}
}
func TestServeLocalAndHealth(t *testing.T) {
	c := labConfig(Site)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	c.Listen = l.Addr().String()
	l.Close()
	parent, e := os.MkdirTemp("", "ch-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(parent)
	dir := filepath.Join(parent, "s")
	bundle := filepath.Join(parent, "b")
	if e := Init(c, dir, bundle, false); e != nil {
		t.Fatal(e)
	}
	a, e := Open(c, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- a.Serve(ctx, dir) }()
	for range 200 {
		if _, e := os.Stat(filepath.Join(dir, "fetch.sock")); e == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	data, e := os.ReadFile(filepath.Join(bundle, "local.pem"))
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(data) {
		t.Fatal("certificate")
	}
	client := outboundClient()
	defer client.CloseIdleConnections()
	client.Transport.(*http.Transport).TLSClientConfig.RootCAs = roots
	res, e := client.Get("https://" + c.Listen + "/healthz")
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 200 || res.TLS.Version != tls.VersionTLS13 {
		t.Fatalf("unexpected status %d", res.StatusCode)
	}
	var out bytes.Buffer
	if e := Fetch(t.Context(), dir, "lab", 3, logicalName, &out); e != nil || !bytes.Contains(out.Bytes(), []byte("site")) {
		t.Fatal("local service", e)
	}
	for i := 1; i <= 8; i++ {
		if i == 3 {
			continue
		}
		out.Reset()
		if e := Fetch(t.Context(), dir, "lab", i, logicalName, &out); e == nil || out.Len() > 0 {
			t.Fatal("unauthorized socket target " + strconv.Itoa(i))
		}
	}
	cancel()
	if e = <-stopped; e != nil {
		t.Fatal(e)
	}
}
func TestFailureLeavesSnapshotUntouched(t *testing.T) {
	a := labApp(t, labConfig(Hub))
	old := a.store.view()
	a.store.path = filepath.Join(t.TempDir(), "missing", "state.json")
	if e := a.changePlan(1, []Target{managed}, policy.Plan{Default: "deny"}, false); e != errInternal || old != a.store.view() {
		t.Error("partial commit")
	}
	if !slices.Equal(a.cfg.scopes(), []string{"lab/3"}) {
		t.Error("scope changed")
	}
}
