package chain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
	"github.com/wxen/pathloom-chain/internal/upstream"
)

func testRoute(id string) Upstream {
	return Upstream{ID: id, Label: "Test " + id, Provider: "generic", Transport: "tls", Endpoint: "https://" + id + ".example.org", Domains: []string{approvedHost}}
}
func TestRegisteredUpstreamPolicy(t *testing.T) {
	for _, update := range []func(*Config){
		func(c *Config) { c.Role = Site },
		func(c *Config) { c.Upstreams[0].ID = "direct" },
		func(c *Config) { c.Upstreams[0].Endpoint = "http://plain.example.org:8080" },
		func(c *Config) { c.Upstreams[0].Endpoint = "https://user:pass@host.example.org" },
		func(c *Config) { c.Upstreams[0].Domains = []string{"not-registered.example.org"} },
		func(c *Config) { c.Upstreams[0].Domains = []string{approvedHost, approvedHost} },
		func(c *Config) { c.Upstreams[0].MetadataAccepted = true },
		func(c *Config) { c.Upstreams[0].EndpointFile = "/tmp/a.addr" },
		func(c *Config) { c.Upstreams[0].Endpoint = ""; c.Upstreams[0].EndpointFile = "relative.addr" },
		func(c *Config) {
			c.Upstreams[0].Endpoint = "127.0.0.1:443"
			c.Upstreams[0].Transport = "ip"
			c.Upstreams[0].MetadataAccepted = true
			c.Upstreams[0].Provider = upstream.Webshare
		},
		func(c *Config) {
			c.Upstreams[0].Endpoint = "8.8.8.8:9999"
			c.Upstreams[0].Transport = "ip"
			c.Upstreams[0].Provider = upstream.Webshare
		},
		func(c *Config) { c.Upstreams = append(c.Upstreams, c.Upstreams[0]) },
		func(c *Config) { c.GatewayReport = "../bogus" },
	} {
		c := webConfigForTest(t, Hub)
		c.Upstreams = []Upstream{testRoute("alpha")}
		if e := c.validate(); e != nil {
			t.Fatal(e)
		}
		update(&c)
		if c.validate() == nil {
			t.Error("invalid source accepted")
		}
	}
}
func TestUpstreamIsStickyThroughOutages(t *testing.T) {
	a, s := startTestWeb(t, Hub, func(c *Config) { c.Upstreams = []Upstream{testRoute("first"), testRoute("second")} })
	client, pw := createTestClient(t, a, 1<<20)
	var direct, alt, selected atomic.Int32
	a.dialWeb = func(ctx context.Context, name string) (net.Conn, error) { direct.Add(1); return nil, errDenied }
	a.dialUpstream = func(ctx context.Context, u Upstream, name string) (net.Conn, error) {
		if u.ID != "first" || name != approvedHost {
			alt.Add(1)
		}
		selected.Add(1)
		return nil, upstream.ErrUnavailable
	}
	for _, id := range []string{"first", "second"} {
		if e := a.setUpstream(a.store.view().Version, id, true); e != nil {
			t.Fatal(e)
		}
	}
	plan := policy.Plan{Default: "second", Rules: []policy.Rule{{Kind: "DOMAIN", Value: approvedHost, Action: "first"}}}
	if e := a.changePlan(a.store.view().Version, []Target{managed}, plan, false); e != nil {
		t.Fatal(e)
	}
	before := a.store.view()
	for i := 0; i < 3; i++ {
		if _, _, n := testConnect(t, s, client.ID, pw, approvedHost+":443"); n != 502 {
			t.Fatal(n)
		}
	}
	after := a.store.view()
	if selected.Load() != 3 || alt.Load() != 0 || direct.Load() != 0 || before.Version != after.Version ||
		after.Plans[managed.key()].Decide(approvedHost).Action != "first" || after.Clients[client.ID].Used != 0 ||
		!a.cfg.Upstreams[0].enabled(after) || !a.cfg.Upstreams[1].enabled(after) {
		t.Fatal("route changed after outage")
	}
	if e := a.setUpstream(after.Version, "first", false); e != nil {
		t.Fatal(e)
	}
	if _, _, n := testConnect(t, s, client.ID, pw, approvedHost+":443"); n != 403 || selected.Load() != 3 || alt.Load() != 0 {
		t.Fatal("disabled path rerouted")
	}
}

func TestUpstreamTLSOnlyAndManualDisable(t *testing.T) {
	a, s := startTestWeb(t, Hub, func(c *Config) { c.Upstreams = []Upstream{testRoute("fixed")}; c.Start = policy.Plan{Default: "fixed"} })
	c, key := createTestClient(t, a, 4096)
	if _, _, n := testConnect(t, s, c.ID, key, approvedHost+":443"); n != 403 {
		t.Fatal("upstream used before approval")
	}
	if e := a.setUpstream(a.store.view().Version, "fixed", true); e != nil {
		t.Fatal(e)
	}
	a.dialUpstream = func(ctx context.Context, u Upstream, name string) (net.Conn, error) {
		l, r := net.Pipe()
		go func() { defer r.Close(); _, _ = io.Copy(r, r) }()
		return l, nil
	}
	conn, reader, n := testConnect(t, s, c.ID, key, approvedHost+":443")
	if n != 200 {
		t.Fatal(n)
	}
	_, _ = conn.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
	testClosed(t, conn, reader)
	if a.store.view().Clients[c.ID].Used != 0 {
		t.Fatal("unverified bytes forwarded")
	}
	conn, reader, n = testConnect(t, s, c.ID, key, approvedHost+":443")
	if n != 200 {
		t.Fatal(n)
	}
	roundTripText(t, conn, reader, string([]byte{22, 3, 1, 0, 4, 1, 0, 0, 0}))
	if e := a.setUpstream(a.store.view().Version, "fixed", false); e != nil {
		t.Fatal(e)
	}
	testClosed(t, conn, reader)
	if e := a.store.view().valid(a.cfg); e != nil {
		t.Fatal(e)
	}
}
func TestUpstreamConsentAndTelemetry(t *testing.T) {
	cfg := webConfigForTest(t, Hub)
	u := testRoute("trusted")
	cfg.Upstreams = []Upstream{u}
	a := labApp(t, cfg)
	auth := syntheticAuth(a)
	body := fmt.Sprintf(`{"version":%d,"id":"trusted","enabled":true}`, a.store.view().Version)
	if w := browserRequest(a, "/api/upstream/enable", body, auth); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := browserRequest(a, "/api/upstream/enable", body, auth); w.Code != 409 {
		t.Fatal("stale change accepted")
	}
	if w := browserRequest(a, "/api/upstream/check", `{"id":"trusted","host":"other.example.org"}`, auth); w.Code != 400 {
		t.Fatal("arbitrary probe target")
	}
	if w := browserRequest(a, "/api/upstream/check", `{"id":"trusted"}`); w.Code != 401 {
		t.Fatal("anonymous probe")
	}
	original := a.store.view()
	for _, err := range []error{upstream.ErrAuth, upstream.ErrTimeout, upstream.ErrTLS, nil} {
		a.checkUpstream = func(ctx context.Context, item Upstream, owner string) error {
			if owner != cfg.Hosts[0] || item.ID != "trusted" {
				t.Error("wrong probe")
			}
			return err
		}
		w := browserRequest(a, "/api/upstream/check", `{"id":"trusted"}`, auth)
		if w.Code != 200 || bytes.Contains(w.Body.Bytes(), []byte("trusted.example.org")) {
			t.Fatal("unexpected response")
		}
		var info linkCheck
		if json.Unmarshal(w.Body.Bytes(), &info) != nil || info.OK != (err == nil) {
			t.Fatal(info)
		}
		if original != a.store.view() {
			t.Fatal("diagnostic mutated persisted state")
		}
	}
	raw, _ := json.Marshal(a.snapshot("synthetic"))
	if strings.Contains(string(raw), u.Endpoint) || strings.Contains(string(raw), u.identity()) {
		t.Fatal("private resource in public view")
	}
	if !u.enabled(original) {
		t.Fatal("approval missing")
	}
	u.Endpoint = "https://different.example.org"
	if u.enabled(original) {
		t.Fatal("new endpoint silently inherited active access")
	}
	u = cfg.Upstreams[0]
	u.Domains = []string{"other.example.org"}
	if u.enabled(original) {
		t.Fatal("scope drift accepted")
	}
}
func TestGatewayReportIsAdvisory(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(root, 0700); e != nil {
		t.Fatal(e)
	}
	a := labApp(t, webConfigForTest(t, Site))
	if a.gatewayView() != nil {
		t.Fatal("unexpected default")
	}
	path := filepath.Join(root, "snapshot.json")
	a.cfg.GatewayReport = path
	now := a.now()
	a.now = func() time.Time { return now }
	initial := a.store.view()
	for _, row := range []struct {
		age                int64
		status, role, want string
		mode               os.FileMode
	}{
		{0, "ready", "workstation", "ready", 0640}, {5, "held", "workstation", "held", 0640}, {0, "ready", "hub", "unknown", 0640},
		{15, "ready", "workstation", "unknown", 0640}, {-2, "ready", "workstation", "unknown", 0640}, {0, "other", "workstation", "unknown", 0640},
		{0, "ready", "workstation", "ready", 0600}, {0, "ready", "workstation", "unknown", 0644},
		{0, "unknown", "workstation", "unknown", 0640},
		{0, "ready", "workstation", "unknown", 0666}, {0, "ready", "workstation", "unknown", 0750},
	} {
		b, _ := json.Marshal(gatewaySnapshot{Scope: row.role, State: row.status, Checked: now.Unix() - row.age, Sent: 33, Received: 79, DNS: 9})
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
		if e = os.Chmod(path, row.mode); e != nil {
			t.Fatal(e)
		}
		if v := a.gatewayView(); v.State != row.want {
			t.Fatalf("state %s, want %s", v.State, row.want)
		}
		if v := a.gatewayView(); v.State == "unknown" && (v.Sent != 0 || v.Received != 0 || v.DNS != 0 || v.Blocked != 0) {
			t.Fatal("unknown snapshot exposed counters")
		}
		if a.store.view() != initial || !a.networkLease(a.store.view()).Ready {
			t.Fatal("monitor changed routing decisions")
		}
	}
}
func TestFileBackedUpstreamIsBoundToPinnedAddress(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(root, 0700); e != nil {
		t.Fatal(e)
	}
	cfg := webConfigForTest(t, Hub)
	path := filepath.Join(root, "one.addr")
	cfg.Upstreams = []Upstream{{ID: "fixed", Label: "fixed", Provider: upstream.ProxySeller, Transport: "ip", MetadataAccepted: true, EndpointFile: path, Domains: []string{approvedHost}}}
	if e = cfg.validate(); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("8.8.8.8:2222\n"), 0600); e != nil {
		t.Fatal(e)
	}
	cfg.loadUpstreams()
	a := labApp(t, cfg)
	if e = a.setUpstream(a.store.view().Version, "fixed", true); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("8.8.4.4:2222\n"), 0600); e != nil {
		t.Fatal(e)
	}
	cfg.loadUpstreams()
	if cfg.Upstreams[0].enabled(a.store.view()) {
		t.Fatal("approval survived address replacement")
	}
	if e = os.Chmod(path, 0644); e != nil {
		t.Fatal(e)
	}
	cfg.loadUpstreams()
	if cfg.Upstreams[0].endpoint() != "" {
		t.Fatal("unexpectedly accepted world-readable source")
	}
	if _, e = a.verifyUpstream(t.Context(), "unknown"); !errors.Is(e, errScope) {
		t.Fatal(e)
	}
	if _, e = a.verifyUpstream(t.Context(), "direct"); !errors.Is(e, errScope) {
		t.Fatal(e)
	}
}

func TestClientPinsPersistAndRespectDenials(t *testing.T) {
	cfg := webConfigForTest(t, Hub)
	cfg.Upstreams = []Upstream{testRoute("alpha"), testRoute("beta")}
	a := labApp(t, cfg)
	for _, u := range cfg.Upstreams {
		if e := a.setUpstream(a.store.view().Version, u.ID, true); e != nil {
			t.Fatal(e)
		}
	}
	create := clientChange{Version: a.store.view().Version, Target: managed, Days: 2, Limit: 8 << 20, Name: "local fixture", Domains: []string{approvedHost, "other.example.org"}, Pins: map[string]string{approvedHost: "alpha", "other.example.org": "direct"}}
	issued, pass, e := a.manageClient(create, "save")
	if e != nil {
		t.Fatal(e)
	}
	p, e := a.identifyClient(issued.ID, pass)
	if e != nil {
		t.Fatal(e)
	}
	check := func(name, want string) {
		t.Helper()
		route, e := a.authorizeWeb(a.store.view(), p, name, a.now())
		if want == "" {
			if e == nil {
				t.Fatal("expected refusal")
			}
			return
		}
		if route != want || e != nil {
			t.Fatal("route mismatch", route, want, e)
		}
	}
	check(approvedHost, "alpha")
	check("other.example.org", "direct")
	if e = a.changePlan(a.store.view().Version, []Target{managed}, policy.Plan{Default: "beta"}, false); e != nil {
		t.Fatal(e)
	}
	check(approvedHost, "alpha")
	check("other.example.org", "direct")
	edit := create
	edit.ID = issued.ID
	edit.Version = a.store.view().Version
	edit.Pins = nil
	edit.Limit += 1
	if _, _, e = a.manageClient(edit, "save"); e != nil {
		t.Fatal(e)
	}
	check(approvedHost, "alpha")
	if e = a.setUpstream(a.store.view().Version, "alpha", false); e != nil {
		t.Fatal(e)
	}
	check(approvedHost, "")
	if e = a.setUpstream(a.store.view().Version, "alpha", true); e != nil {
		t.Fatal(e)
	}
	check(approvedHost, "alpha")
	if e = a.changePlan(a.store.view().Version, []Target{managed}, policy.Plan{Default: policy.Deny}, false); e != nil {
		t.Fatal(e)
	}
	check(approvedHost, "")
	check("other.example.org", "")
	if e = a.changePlan(a.store.view().Version, []Target{managed}, policy.Plan{}, true); e != nil {
		t.Fatal(e)
	}
	edit.Version = a.store.view().Version
	for _, pins := range []map[string]string{{approvedHost: "absent"}, {approvedHost: policy.Deny}, {"other.example.org": "beta"}, {"unknown.example.org": "alpha"}} {
		edit.Pins = pins
		if _, _, e = a.manageClient(edit, "save"); e == nil {
			t.Fatal("invalid pin accepted")
		}
		check(approvedHost, "alpha")
	}
	edit.Pins = map[string]string{}
	if _, _, e = a.manageClient(edit, "save"); e != nil {
		t.Fatal(e)
	}
	check(approvedHost, "beta")
	if e = a.store.view().valid(a.cfg); e != nil {
		t.Fatal(e)
	}
}
func TestApplicationPinsDeniedForSite(t *testing.T) {
	a := labApp(t, webConfigForTest(t, Site))
	c, key, e := a.manageClient(clientChange{Version: a.store.view().Version, Name: "site", Target: managed, Domains: []string{approvedHost}, Days: 1, Limit: 1024, Pins: map[string]string{approvedHost: "direct"}}, "save")
	if e == nil || c.ID != "" || key != "" {
		t.Fatal("site application got route override")
	}
}

func TestRevocationReleasesUpstreamReference(t *testing.T) {
	cfg := webConfigForTest(t, Hub)
	cfg.Upstreams = []Upstream{testRoute("alpha")}
	a := labApp(t, cfg)
	if err := a.setUpstream(a.store.view().Version, "alpha", true); err != nil {
		t.Fatal(err)
	}
	req := clientChange{Version: a.store.view().Version, Name: "retirement", Target: managed, Domains: []string{approvedHost}, Days: 1, Limit: 4096, Pins: map[string]string{approvedHost: "alpha"}}
	issued, key, err := a.manageClient(req, "save")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.setUpstream(a.store.view().Version, "alpha", false); err != nil {
		t.Fatal(err)
	}
	removed := cfg
	removed.Upstreams = nil
	if a.store.view().Clients[issued.ID].validate(removed) {
		t.Fatal("live pin lost its binding")
	}
	revoked, _, err := a.manageClient(clientChange{ID: issued.ID, Version: a.store.view().Version}, "revoke")
	if err != nil || len(revoked.Pins) > 0 {
		t.Fatal("retained revoked pin")
	}
	if _, err = a.identifyClient(issued.ID, key); err == nil {
		t.Fatal("credential retained")
	}
	if err = a.store.view().valid(removed); err != nil {
		t.Fatal(err)
	}
	legacy := a.store.view().Clients[issued.ID]
	legacy.Pins = req.Pins
	if !legacy.validate(removed) {
		t.Fatal("retired inactive link prevented startup")
	}
	legacy.Digest = hash(key)
	if legacy.validate(removed) {
		t.Fatal("unexpected active digest on revoked client")
	}
}

func TestWithdrawalInvalidatesHealthEvidence(t *testing.T) {
	cfg := webConfigForTest(t, Hub)
	cfg.Upstreams = []Upstream{testRoute("fixed")}
	a := labApp(t, cfg)
	toggle := func(enabled bool) {
		t.Helper()
		if err := a.setUpstream(a.store.view().Version, "fixed", enabled); err != nil {
			t.Fatal(err)
		}
	}
	toggle(true)
	a.checkUpstream = func(context.Context, Upstream, string) error { return nil }
	if r, e := a.verifyUpstream(t.Context(), "fixed"); e != nil || !r.OK {
		t.Fatal(e)
	}
	if a.linkViews(a.store.view())[0]["healthy"] != true {
		t.Fatal("missing result")
	}
	a.checkUpstream = func(context.Context, Upstream, string) error {
		toggle(false)
		toggle(true)
		return nil
	}
	if r, e := a.verifyUpstream(t.Context(), "fixed"); e != nil || r.OK || r.Result != "unverified" {
		t.Fatal(e, r.Result)
	}
	view := a.linkViews(a.store.view())[0]
	if view["healthy"] != false || view["checked"] != int64(0) || view["enabled"] != true {
		t.Fatal("stale health result retained")
	}
}
