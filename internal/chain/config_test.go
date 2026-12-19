package chain

import (
	"bytes"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/wxen/pathloom-chain/internal/policy"
)

// Only reserved test names and local synthetic configuration. No DNS or sockets.
func fixtureAuthConfig(role string) Config {
	return Config{
		Role: role, Title: "Test panel", Listen: "127.0.0.1:8443",
		Hosts: []string{"panel.example.test"}, RequireOTP: role == Hub,
		Sites: []Switch{{
			ID: "lab", Label: "Test switch", Model: "TL-SG108E",
			Labels:  []string{"A", "B", "C", "D", "E", "F", "G", "H"},
			Enabled: []int{4, 6},
		}},
		Origins: []Origin{{Domain: "api.example.test", Label: "Test service", Group: policy.Direct, URL: "builtin:status"}},
		Start: policy.Plan{Default: policy.Deny, Rules: []policy.Rule{{
			Kind: "DOMAIN", Value: "https://API.example.test/", Action: policy.Direct,
		}}},
	}
}

func fixtureAuthWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestConfigRolesAndTargets(t *testing.T) {
	c := fixtureAuthConfig(Site)
	c.Listen = ":8443"
	c.AllowedLAN = []string{"10.42.0.0/24"}
	c.Peers = []Peer{{ID: "lab-hub", Label: "Test hub", BaseURL: "https://hub.example.test"}}
	c.Start.Default = "lab-hub"
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	if c.Start.Rules[0].Value != "api.example.test" || c.Start.Default != "lab-hub" {
		t.Fatal("initial plan did not preserve its policy while normalizing the domain")
	}
	if !slices.Equal(c.scopes(), []string{"lab/4", "lab/6"}) {
		t.Fatal("unexpected scopes")
	}
	for _, target := range []Target{{"lab", 0}, {"lab", 5}, {"lab", 9}, {"other", 4}} {
		if c.permits(target) {
			t.Errorf("unexpected target permission: %v", target)
		}
	}
	if !c.permits(Target{"lab", 4}) {
		t.Fatal("expected target refused")
	}
	if peer, ok := c.peer("lab-hub"); !ok || peer != c.Peers[0] {
		t.Fatal("expected peer missing")
	}
	if _, ok := c.peer("unknown"); ok {
		t.Fatal("unknown peer accepted")
	}
	if o, ok := c.service(policy.Direct, "api.example.test"); !ok || o != c.Origins[0] {
		t.Fatal("expected service missing")
	}
	if _, ok := c.service("other", "api.example.test"); ok {
		t.Fatal("service from a different group accepted")
	}
	hub := fixtureAuthConfig(Hub)
	hub.ACME = true
	hub.Listen = ":443"
	extra := hub.Sites[0]
	extra.ID = "other"
	hub.Sites = append(hub.Sites, extra)
	alt := hub.Origins[0]
	alt.Group = "staging"
	alt.URL = "http://[::1]:10443/status"
	hub.Origins = append(hub.Origins, alt)
	hub.Start.Default = alt.Group
	if err := hub.validate(); err != nil {
		t.Fatal(err)
	}
	if !hub.actions()["staging"] || !hub.permits(Target{"other", 6}) {
		t.Fatal("missing explicit hub scope")
	}
}

func TestConfigRoleBoundaries(t *testing.T) {
	peer := Peer{ID: "sample", Label: "Sample hub", BaseURL: "https://hub.example.test"}
	cases := []struct {
		name   string
		role   string
		change func(*Config)
	}{
		{"bad-role", "invalid", func(*Config) {}},
		{"hub-requires-otp", Hub, func(c *Config) { c.RequireOTP = false }},
		{"hub-no-report", Hub, func(c *Config) { c.Report = "/test-only.json" }},
		{"hub-no-peers", Hub, func(c *Config) { c.Peers = []Peer{peer} }},
		{"hub-no-site-ranges", Hub, func(c *Config) { c.AllowedLAN = []string{"10.42.0.0/24"} }},
		{"hub-wildcard-without-acme", Hub, func(c *Config) { c.Listen = ":443" }},
		{"hub-private-without-acme", Hub, func(c *Config) { c.Listen = "10.42.0.1:8443" }},
		{"acme-wrong-binding", Hub, func(c *Config) { c.ACME = true; c.Listen = "127.0.0.1:443" }},
		{"acme-wrong-port", Hub, func(c *Config) { c.ACME = true; c.Listen = ":8443" }},
		{"acme-ip", Hub, func(c *Config) { c.ACME = true; c.Listen = ":443"; c.Hosts = []string{"127.0.0.1"} }},
		{"acme-many-names", Hub, func(c *Config) { c.ACME = true; c.Listen = ":443"; c.Hosts = append(c.Hosts, "other.example.test") }},
		{"site-no-acme", Site, func(c *Config) { c.ACME = true; c.Listen = ":443"; c.AllowedLAN = []string{"10.42.0.0/24"} }},
		{"site-report-relative", Site, func(c *Config) { c.Report = "relative.json" }},
		{"site-multiple-switches", Site, func(c *Config) { s := c.Sites[0]; s.ID = "other"; c.Sites = append(c.Sites, s) }},
		{"empty-title", Site, func(c *Config) { c.Title = "" }},
		{"long-title", Site, func(c *Config) { c.Title = strings.Repeat("字", 37) }},
		{"empty-hosts", Site, func(c *Config) { c.Hosts = nil }},
		{"no-switches", Site, func(c *Config) { c.Sites = nil }},
		{"duplicate-switch", Hub, func(c *Config) { c.Sites = append(c.Sites, c.Sites[0]) }},
		{"bad-switch-id", Site, func(c *Config) { c.Sites[0].ID = "lab/4" }},
		{"wrong-model", Site, func(c *Config) { c.Sites[0].Model = "other" }},
		{"short-label-list", Site, func(c *Config) { c.Sites[0].Labels = c.Sites[0].Labels[:7] }},
		{"format-control", Site, func(c *Config) { c.Sites[0].Labels[0] = "P\u202eQ" }},
		{"control", Site, func(c *Config) { c.Sites[0].Label = "a\nb" }},
		{"whitespace", Site, func(c *Config) { c.Sites[0].Label = " trailing " }},
		{"no-scope", Site, func(c *Config) { c.Sites[0].Enabled = nil }},
		{"low-port", Site, func(c *Config) { c.Sites[0].Enabled = []int{0} }},
		{"high-port", Site, func(c *Config) { c.Sites[0].Enabled = []int{9} }},
		{"duplicate-port", Site, func(c *Config) { c.Sites[0].Enabled = []int{4, 4} }},
		{"duplicate-peer", Site, func(c *Config) { c.Peers = []Peer{peer, peer} }},
		{"reserved-peer-direct", Site, func(c *Config) { p := peer; p.ID = policy.Direct; c.Peers = []Peer{p} }},
		{"reserved-peer-deny", Site, func(c *Config) { p := peer; p.ID = policy.Deny; c.Peers = []Peer{p} }},
		{"reserved-peer-reject", Site, func(c *Config) { p := peer; p.ID = "reject"; c.Peers = []Peer{p} }},
		{"duplicate-catalog-entry", Hub, func(c *Config) { c.Origins = append(c.Origins, c.Origins[0]) }},
		{"reserved-group", Hub, func(c *Config) { c.Origins[0].Group = policy.Deny }},
		{"reject-group", Hub, func(c *Config) { c.Origins[0].Group = "reject" }},
		{"site-custom-group", Site, func(c *Config) { c.Origins[0].Group = "staging" }},
		{"catalog-noncanonical", Hub, func(c *Config) { c.Origins[0].Domain = "API.example.test" }},
		{"self-reference", Hub, func(c *Config) { c.Origins[0].URL = "http://127.0.0.1:8443/status" }},
		{"unknown-default", Site, func(c *Config) { c.Start.Default = "unlisted" }},
		{"unknown-destination", Site, func(c *Config) { c.Start.Rules[0].Action = "unlisted" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := fixtureAuthConfig(tc.role)
			tc.change(&c)
			if err := c.validate(); err == nil {
				t.Error("invalid configuration accepted")
			}
		})
	}
}

func TestConfigNetworkBoundaries(t *testing.T) {
	for _, host := range []string{"", "localhost", "PANEL.example.test", "panel.example.test.", "*.example.test", "::1", "192.0.2.7", "0.0.0.0", "https://panel.example.test", "panel.example.test:443"} {
		if validHost(host) {
			t.Errorf("invalid host accepted: %q", host)
		}
	}
	for _, addr := range []string{"", ":8443", "[::]:8443", "10.42.0.1:8443", "test.example.test:443", "192.0.2.7:443", "127.0.0.1:-1", "127.0.0.1:0", "127.0.0.1:08443", "127.0.0.1:65536", "[fe80::1%test]:443"} {
		c := fixtureAuthConfig(Site)
		c.Listen = addr
		if c.validate() == nil {
			t.Errorf("invalid or unrestricted site listener accepted: %q", addr)
		}
	}
	for _, block := range []string{"0.0.0.0/0", "10.0.0.0/8", "10.42.0.1/24", "10.42.0.0/15", "192.0.2.0/24", "127.0.0.1/32", "fd00::/64", "::ffff:10.42.0.0/120", "invalid"} {
		c := fixtureAuthConfig(Site)
		c.AllowedLAN = []string{block}
		if c.validate() == nil {
			t.Errorf("invalid LAN block accepted: %q", block)
		}
	}
	c := fixtureAuthConfig(Site)
	c.Listen = "10.42.0.1:8443"
	c.AllowedLAN = []string{"10.42.0.0/24", "172.22.0.0/16", "192.168.60.6/32"}
	c.Hosts = append(c.Hosts, "10.42.0.1")
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"panel.example.test", "panel.example.test:443", "other.example.test:8443", "panel.example.test.:8443", "panel.example.test:08443"} {
		if c.allowsHost(host) {
			t.Errorf("unexpected HTTP authority: %q", host)
		}
	}
	if !c.allowsHost("PANEL.example.test:8443") || !c.allowsHost("10.42.0.1:8443") {
		t.Fatal("declared authority rejected")
	}
	c.Listen = ":443"
	if !c.allowsHost("PANEL.example.test") || !c.allowsHost("panel.example.test:443") {
		t.Fatal("standard HTTPS authority rejected")
	}
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "::1": true, "::ffff:10.42.0.12": true, "10.42.0.12": true, "172.22.88.91": true, "192.168.60.6": true,
		"10.42.1.1": false, "172.23.0.1": false, "192.168.60.7": false, "fd00::1": false, "192.0.2.9": false, "::ffff:192.0.2.9": false,
	} {
		if c.allowsIP(netip.MustParseAddr(ip)) != want {
			t.Errorf("unexpected LAN decision for %q", ip)
		}
	}
	hub := fixtureAuthConfig(Hub)
	if c.allowsIP(netip.Addr{}) || hub.allowsIP(netip.Addr{}) {
		t.Fatal("invalid peer allowed")
	}
}

func TestConfigCollectionLimits(t *testing.T) {
	// Ensure each ceiling admits the boundary and rejects one more otherwise
	// valid entry. Duplicate IDs or invalid values must not mask a size check.
	for _, spec := range []struct {
		name string
		role string
		max  int
		add  func(*Config, string)
	}{
		{"hosts", Site, 8, func(c *Config, id string) { c.Hosts = append(c.Hosts, id+".example.test") }},
		{"sites", Hub, 50, func(c *Config, id string) {
			s := fixtureAuthConfig(Site).Sites[0]
			s.ID = id
			c.Sites = append(c.Sites, s)
		}},
		{"peers", Site, 16, func(c *Config, id string) {
			c.Peers = append(c.Peers, Peer{ID: id, Label: id, BaseURL: "https://" + id + ".example.test"})
		}},
		{"origins", Hub, 128, func(c *Config, id string) {
			c.Origins = append(c.Origins, Origin{Domain: id + ".example.test", Group: policy.Direct, Label: id, URL: "builtin:status"})
		}},
	} {
		t.Run(spec.name, func(t *testing.T) {
			cfg := fixtureAuthConfig(spec.role)
			start := 1
			if spec.name == "peers" {
				start = 0
			}
			for i := start; i < spec.max; i++ {
				spec.add(&cfg, "id-"+strconv.Itoa(i))
			}
			if err := cfg.validate(); err != nil {
				t.Fatal(err)
			}
			spec.add(&cfg, "beyond-limit")
			if cfg.validate() == nil {
				t.Fatal("oversized collection accepted")
			}
		})
	}
}

func TestConfigEndpointSyntax(t *testing.T) {
	for _, endpoint := range []string{"builtin:status", "http://127.0.0.1:1024/", "http://[::1]:65535/status-v1/data.json"} {
		if !validOriginURL(endpoint) {
			t.Errorf("valid local origin refused: %q", endpoint)
		}
	}
	for _, endpoint := range []string{
		"builtin:other", "https://127.0.0.1:8000/status", "http://localhost:8000/status", "http://192.0.2.1:8000/status",
		"http://[::ffff:127.0.0.1]:8000/status", "http://127.0.0.1:1023/", "http://127.0.0.1:65536/", "http://127.0.0.1:08000/",
		"http://test@127.0.0.1:8000/", "http://127.0.0.1:8000", "http://127.0.0.1:8000/a/../b", "http://127.0.0.1:8000/a//b",
		"http://127.0.0.1:8000/%2F", "http://127.0.0.1:8000/a?", "http://127.0.0.1:8000/a?q=test", "http://127.0.0.1:8000/a#x",
		"http://127.0.0.1:8000/" + strings.Repeat("a", 400),
	} {
		if validOriginURL(endpoint) {
			t.Errorf("invalid origin accepted: %q", endpoint)
		}
	}
	for _, endpoint := range []string{"https://hub.example.test", "https://hub.example.test:8443", "https://127.0.0.1:8443"} {
		if !validPeerURL(endpoint) {
			t.Errorf("valid peer refused: %q", endpoint)
		}
	}
	for _, endpoint := range []string{
		"http://hub.example.test", "https://hub.example.test/", "https://test@hub.example.test", "https://hub.example.test?", "https://hub.example.test#x",
		"https://hub.example.test:", "https://hub.example.test:0", "https://hub.example.test:65536", "https://hub.example.test:08443", "https://[hub.example.test]:443",
	} {
		if validPeerURL(endpoint) {
			t.Errorf("invalid peer accepted: %q", endpoint)
		}
	}
}

func TestConfigLoadBoundedAndUnambiguous(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "config.json")
	data, err := json.Marshal(fixtureAuthConfig(Site))
	if err != nil {
		t.Fatal(err)
	}
	max := 256 << 10
	limit := append(bytes.Clone(data), bytes.Repeat([]byte(" "), max-len(data))...)
	fixtureAuthWrite(t, filename, limit)
	cfg, err := LoadConfig(filename)
	if err != nil || len(cfg.Start.Rules) != 1 || cfg.Start.Rules[0].Value != "api.example.test" {
		t.Fatal("valid configuration at size limit rejected or not normalized")
	}
	link := filepath.Join(dir, "alias")
	if err := os.Symlink(filename, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, dir, filepath.Join(dir, "missing")} {
		if _, err := LoadConfig(path); err == nil {
			t.Error("unexpected config source accepted")
		}
	}
	fixtureAuthInject := func(field string) []byte { return append([]byte("{"+field+","), data[1:]...) }
	cases := map[string][]byte{
		"too large":            append(limit, ' '),
		"two documents":        append(bytes.Clone(data), data...),
		"trailing null":        append(bytes.Clone(data), []byte(" null")...),
		"unknown field":        fixtureAuthInject(`"unexpected":true`),
		"unknown nested field": bytes.Replace(data, []byte(`"model":`), []byte(`"extra":false,"model":`), 1),
		"repeated field":       fixtureAuthInject(`"role":"hub"`),
		"escaped duplicate":    fixtureAuthInject(`"ro\u006ce":"hub"`),
		"case alias":           fixtureAuthInject(`"ROLE":"hub"`),
		"nested duplicate":     bytes.Replace(data, []byte(`"enabled":`), []byte(`"enabled":[7],"enabled":`), 1),
		"invalid UTF-8":        bytes.Replace(data, []byte("Test panel"), []byte{0xff}, 1),
		"empty":                nil,
		"null":                 []byte("null"),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			fixtureAuthWrite(t, filename, b)
			if _, err := LoadConfig(filename); err == nil {
				t.Fatal("ambiguous or unsupported input accepted")
			}
		})
	}
}

func TestConfigDecoderDepthLimit(t *testing.T) {
	var value any
	if err := decode([]byte(`[{"allowed":[1,2,3]}]`), &value); err != nil {
		t.Fatal("ordinary nested document rejected")
	}
	tooDeep := strings.Repeat("[", 25) + "0" + strings.Repeat("]", 25)
	if err := decode([]byte(tooDeep), &value); err == nil {
		t.Fatal("excessive nesting accepted")
	}
}
