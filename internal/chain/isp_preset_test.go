package chain

import (
	"github.com/wxen/pathloom-chain/internal/upstream"
	"reflect"
	"testing"
)

func TestAssignedISPRequiresFixedHTTPS(t *testing.T) {
	for _, v := range []struct {
		provider, transport, endpoint string
		ok                            bool
	}{
		{"oxylabs", "tls", "https://disp.oxylabs.io:8001", true},
		{"oxylabs", "tls", "https://isp.oxylabs.io:8002", true},
		{"oxylabs", "ip", "https://disp.oxylabs.io:8001", false},
		{"oxylabs", "socks5", "1.1.1.1:8001", false},
		{"oxylabs", "tls", "https://disp.oxylabs.io:8000", false},
		{"oxylabs", "tls", "https://isp.oxylabs.io", false},
		{"oxylabs", "tls", "https://isp.oxylabs.io:08001", false},
		{"oxylabs", "tls", "https://disp.oxylabs.io:65536", false},
		{"oxylabs", "tls", "https://isp.oxylabs.io:8001/", false},
		{"oxylabs", "tls", "https://sample@disp.oxylabs.io:8001", false},
		{"oxylabs", "tls", "https://disp.oxylabs.io:8001?option=1", false},
		{"oxylabs", "tls", "https://isp.oxylabs.io.example.org:8001", false},
		{"oxylabs", "tls", "http://isp.oxylabs.io:8001", false},
		{"oxylabs", "tls", "https://pr.oxylabs.io:8001", false},
		{"oxylabs", "tls", "https://[bad", false},
		{"generic", "tls", "https://isp.oxylabs.io:8000", false},
		{"generic", "tls", "https://disp.oxylabs.io:8001", true},
		{"generic", "tls", "https://other.example.org:8000", true},
	} {
		p, err := assignedProvider(v.provider, v.transport, v.endpoint)
		if (err == nil) != v.ok || (v.ok && p != upstream.Generic) {
			t.Fatalf("unexpected result %s %s", v.transport, v.endpoint)
		}
	}
}

func TestExistingFixedISPAliasRoundTrip(t *testing.T) {
	app, dir := nodeFixture(t)
	ns := app.nodes
	v := nodeCommand{ID: "japan", Label: "Dedicated", Provider: "generic", Transport: "tls", Endpoint: "https://disp.oxylabs.io:8001", Enabled: true}
	adminTest(t, ns, "upstream", v)
	_, id, pw := issueTest(t, ns, "Sample", "device", "MATCH,japan", 0)
	active, err := ns.start(t.Context(), id, pw, "")
	if err != nil {
		t.Fatal(err)
	}
	old := *ns.db.Upstreams["japan"]
	v.Provider = "oxylabs"
	adminTest(t, ns, "upstream", v)
	if active.ctx.Err() != nil || !reflect.DeepEqual(*ns.db.Upstreams["japan"], old) {
		t.Fatal("changing the label of an equivalent provider interrupted a working session")
	}
	v.Version = ns.db.Version
	v.Endpoint = "https://disp.oxylabs.io:8000"
	if _, err := ns.admin("upstream", v); err == nil || ns.db.Version != v.Version || active.ctx.Err() != nil {
		t.Fatal("rotating endpoint changed saved state")
	}
	if *ns.db.Upstreams["japan"] != old {
		t.Fatal("old definition was replaced")
	}
	reloaded, err := openNodes(app.cfg, dir)
	if err != nil || *reloaded.db.Upstreams["japan"] != old || reloaded.db.Credentials[id].Password != pw {
		t.Fatal("saved transport or credentials changed")
	}
}
