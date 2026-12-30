package chain

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
)

func browserRequest(a *App, path, body string, options ...func(*http.Request)) *httptest.ResponseRecorder {
	method := "POST"
	if body == "" {
		method = "GET"
	}
	r := httptest.NewRequest(method, "https://127.0.0.1:18443"+path, strings.NewReader(body))
	// A server receives a normal origin-form request, not a forward-proxy URI.
	r.URL.Scheme = ""
	r.URL.Host = ""
	r.RequestURI = r.URL.RequestURI()
	r.RemoteAddr = "127.0.0.1:40000"
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://"+r.Host)
	}
	for _, opt := range options {
		opt(r)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}
func syntheticAuth(a *App) func(*http.Request) {
	id := token(32)
	s := session{CSRF: token(24), Created: a.now(), Seen: a.now(), Subject: ownerID}
	a.auth.sessions[hash(id)] = s
	return func(r *http.Request) { r.AddCookie(sessionCookie(id, 100)); r.Header.Set("X-CSRF-Token", s.CSRF) }
}
func TestHTTPBoundaries(t *testing.T) {
	a := labApp(t, labConfig(Site))
	auth := syntheticAuth(a)
	for _, path := range []string{"/", "/panel.css", "/panel.js", "/mark.svg", "/api/info", "/healthz"} {
		w := browserRequest(a, path, "")
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s: status %d, no-store or CSP missing", path, w.Code)
		}
	}
	for _, path := range []string{"/api/state", "/api/plan", "/api/revoke", "/api/pair"} {
		if w := browserRequest(a, path, ""); w.Code != 401 {
			t.Error(path, w.Code)
		}
	}
	if w := browserRequest(a, "/api/state", "", auth); w.Code != 200 {
		t.Error(w.Code)
	}
	for _, opt := range []func(*http.Request){
		func(r *http.Request) { r.TLS = nil },
		func(r *http.Request) { r.Host = "unregistered.example.test" },
		func(r *http.Request) { r.Header.Set("Origin", "https://foreign.example.test") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		func(r *http.Request) { r.Header.Del("Origin") },
		func(r *http.Request) {
			r.RemoteAddr = "203.0.113.28:1234"
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
		},
	} {
		if w := browserRequest(a, "/api/logout", "{}", auth, opt); w.Code != 403 {
			t.Errorf("denial returned %d", w.Code)
		}
	}
	if w := browserRequest(a, "/api/logout", "{}", auth, func(r *http.Request) { r.Header.Del("X-CSRF-Token") }); w.Code != 401 {
		t.Error(w.Code)
	}
	if w := browserRequest(a, "/api/logout", "{}", auth); w.Code != 200 {
		t.Error(w.Code)
	}
	if w := browserRequest(a, "/api/state", "", auth); w.Code != 401 {
		t.Error("logout did not invalidate session")
	}
	for _, path := range []string{"/api/state?a=1", "/api/%73tate", "/auth.json", "/../state.json", "/controller.der", "/link/read", "/panel.js?x=y"} {
		if w := browserRequest(a, path, ""); w.Code < 400 {
			t.Error(path, w.Code)
		}
	}
}
func TestHTTPPlanMutationAndPreview(t *testing.T) {
	c := labConfig(Site)
	a := labApp(t, c)
	auth := syntheticAuth(a)
	p := policy.Plan{Default: "deny", Rules: []policy.Rule{{Kind: "DOMAIN", Value: "https://Report.example.test/", Action: "direct"}}}
	valid := planInput{Version: 1, Targets: []Target{managed}, Plan: p}
	once, _ := json.Marshal(valid)
	invalid := valid
	invalid.Targets = []Target{managed, {"lab", 5}}
	batch, _ := json.Marshal(invalid)
	if w := browserRequest(a, "/api/plan", string(batch), auth); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := browserRequest(a, "/api/plan", string(once), auth); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := browserRequest(a, "/api/plan", string(once), auth); w.Code != 409 {
		t.Fatal("stale write allowed")
	}
	restore, _ := json.Marshal(planInput{Version: 2, Targets: []Target{managed}})
	if w := browserRequest(a, "/api/restore", string(restore), auth); w.Code != 200 {
		t.Fatal(w.Code)
	}
	for _, test := range []struct {
		value  string
		status int
	}{{logicalName, 200}, {logicalName + "/path", 400}, {"192.0.2.1", 400}} {
		data, _ := json.Marshal(map[string]any{"target": managed, "plan": p, "domain": test.value})
		if w := browserRequest(a, "/api/preview", string(data), auth); w.Code != test.status {
			t.Error(w.Body.String())
		}
	}
	if a.store.view().Version != 3 {
		t.Error("preview mutated policy")
	}
	if w := browserRequest(a, "/api/parse", `{"source":"DOMAIN,report.example.test,DIRECT\nMATCH,REJECT"}`, auth); w.Code != 200 || !strings.Contains(w.Body.String(), "deny") {
		t.Error(w.Code)
	}
	for _, bad := range []string{`{"version":3,"version":2}`, `{"extra":true}`, `{}{}`, `{"source":null}`, strings.Repeat("x", 65537)} {
		if w := browserRequest(a, "/api/parse", bad, auth); w.Code != 400 {
			t.Error("malformed input not rejected")
		}
	}
	if w := browserRequest(a, "/api/plan", string(once), auth, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }); w.Code != 400 {
		t.Error(w.Code)
	}
}
func TestDeviceRoleIsolation(t *testing.T) {
	h := labApp(t, labConfig(Hub))
	auth := syntheticAuth(h)
	grant, code := labGrant(t, h, 2000)
	if w := browserRequest(h, "/link/redeem", "{}", auth); w.Code != 403 {
		t.Fatal(w.Code)
	}
	r := testHTTP(h, "/link/redeem", redeemInput{managed, code}, "")
	var res receipt
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &res) != nil || res.Secret == "" {
		t.Fatal("redeem failed")
	}
	if w := testHTTP(h, "/link/redeem", redeemInput{managed, code}, ""); w.Code != 401 {
		t.Error(w.Code)
	}
	for _, path := range []string{"/api/issue", "/api/plan", "/api/revoke"} {
		if w := browserRequest(h, path, "{}", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+res.Secret) }); w.Code != 401 {
			t.Error(path, w.Code)
		}
	}
	if w := testHTTP(h, "/link/status", map[string]Target{"target": managed}, res.Secret); w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte(res.Secret)) {
		t.Fatal("bad public status")
	}
	if w := testHTTP(h, "/link/read", readInput{managed, logicalName}, res.Secret); w.Code != 200 {
		t.Fatal("read failed", w.Code)
	}
	if w := browserRequest(h, "/api/state", "", auth); w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte(res.Secret)) || bytes.Contains(w.Body.Bytes(), []byte(code)) {
		t.Error("response leaks data")
	}
	if w := browserRequest(h, "/api/run", `{"domain":"report.example.test","target":{"site":"lab","port":3}}`, auth); w.Code != 403 {
		t.Fatal("hub unexpectedly permitted site action")
	}
	e := h.revoke(h.store.view().Version, grant.ID)
	if e != nil {
		t.Fatal(e)
	}
	if w := testHTTP(h, "/link/status", map[string]Target{"target": managed}, res.Secret); w.Code != 401 {
		t.Error(w.Code)
	}
}
func TestReportsAndAuditBounded(t *testing.T) {
	c := labConfig(Site)
	c.Report = filepath.Join(t.TempDir(), "sample")
	a := labApp(t, c)
	ok := []byte(`{"schema":1,"checks":[{"id":"privacy","status":"pass","summary":"Test"}]}`)
	if e := os.WriteFile(c.Report, ok, 0600); e != nil {
		t.Fatal(e)
	}
	if ts, checks, _ := a.reportWithRevision(); ts == 0 || len(checks) != 1 {
		t.Fatal("report missing")
	}
	if e := os.Chmod(c.Report, 0644); e != nil {
		t.Fatal(e)
	}
	if _, checks, _ := a.reportWithRevision(); checks != nil {
		t.Error("accepted world-readable report")
	}
	if e := os.Chmod(c.Report, 0600); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{`{"schema":1,"checks":[{"id":"privacy","status":"other","summary":"Bad"}]}`, `{"schema":1,"checks":[{"id":"privacy","status":"pass","summary":"Sample","info":"private"}]}`, strings.Repeat("x", 66000)} {
		if e := os.WriteFile(c.Report, []byte(bad), 0600); e != nil {
			t.Fatal(e)
		}
		if _, checks, _ := a.reportWithRevision(); checks != nil {
			t.Error("accepted invalid report")
		}
	}
	e := a.store.update(func(d *database) error {
		for i := range 130 {
			d.audit(int64(i+1), "service.read", "lab/3", "ok")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if len(a.store.view().Events) != 100 || a.store.view().Events[0].At != 130 {
		t.Error("audit trail not bounded")
	}
}
func TestHTTPRedirectDoesNotReflectInput(t *testing.T) {
	for _, host := range []string{"controller.example.test", "other.test"} {
		r := httptest.NewRequest("GET", "http://"+host+"/token?secret=should-not-propagate", nil)
		w := httptest.NewRecorder()
		redirectTo("controller.example.test").ServeHTTP(w, r)
		if host != "controller.example.test" && w.Code != 400 {
			t.Fatal(w.Code)
		}
		if host == "controller.example.test" && (w.Code != 308 || w.Header().Get("Location") != "https://controller.example.test/") {
			t.Fatal("redirect target")
		}
	}
}
func TestUnusableLocalBindingNeverDials(t *testing.T) {
	c := labConfig(Site)
	c.Peers = []Peer{{"remote", "Remote", "https://127.0.0.1:18555"}}
	c.Start = policy.Plan{Default: "remote"}
	a := labApp(t, c)
	count := 0
	a.client.Transport = mockTransport(func(*http.Request) (*http.Response, error) { count++; return nil, errOffline })
	g, secret := labRequest(t, labApp(t, labConfig(Hub)), 1000)
	for _, kind := range []string{"expired", "suspended", "depleted", "revoked", "clock-rewind"} {
		copy := g
		switch kind {
		case "expired":
			a.now = func() time.Time { return time.Unix(copy.Expires, 0) }
		case "depleted":
			copy.Used = copy.Limit
		case "revoked":
			copy.Revoked = time.Now().Unix()
		case "clock-rewind":
			a.now = func() time.Time { return time.Unix(copy.Created-1, 0) }
		}
		err := a.store.update(func(d *database) error {
			d.Bindings[bindKey(managed, "remote")] = binding{Target: managed, Server: "remote", Address: c.Peers[0].BaseURL, Grant: copy, Secret: secret, Suspended: kind == "suspended"}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, e := a.read(t.Context(), readInput{managed, logicalName}); e == nil || count != 0 {
			t.Error(kind, "should have stopped locally")
		}
		a.now = time.Now
	}
}

type mockTransport func(*http.Request) (*http.Response, error)

func (m mockTransport) RoundTrip(req *http.Request) (*http.Response, error) { return m(req) }
