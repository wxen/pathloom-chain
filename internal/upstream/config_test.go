package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"testing"
)

// Synthetic public classes are only used as data in the local fixtures.
// Any TCP test endpoint binds and dials only the IPv4 loopback interface.
var proxyIP = netip.MustParseAddr("11.22.33.44")
var approvedIP = netip.MustParseAddr("22.33.44.55")
var approvedV6 = netip.MustParseAddr("2600:1:2:3::10")

func testConfig() Config {
	return Config{Provider: Generic, Endpoint: "https://proxy.example.test:8443"}
}
func testCredentials() Credentials {
	return Credentials{Username: "fixture-user", Password: "fixture-only:secret"}
}

func TestConfigOriginOnly(t *testing.T) {
	for _, provider := range []string{Generic, Webshare, ProxySeller} {
		for _, ep := range []struct {
			origin, host string
			port         uint16
		}{
			{"https://proxy.example.test", "proxy.example.test", 443},
			{"https://proxy.example.test:1", "proxy.example.test", 1},
			{"https://proxy.example.test:65535", "proxy.example.test", 65535},
			{"https://" + proxyIP.String(), proxyIP.String(), 443},
			{"https://[" + approvedV6.String() + "]:9443", approvedV6.String(), 9443},
			{"https://[" + approvedV6.String() + "]", approvedV6.String(), 443},
		} {
			cfg := Config{Provider: provider, Endpoint: ep.origin}
			value, err := cfg.parse()
			if err != nil || value.host != ep.host || value.port != ep.port {
				t.Fatalf("unexpected parse for %s", provider)
			}
		}
	}
	for i, raw := range []string{
		"", "proxy.example.test", "//proxy.example.test", "https://", "https://host", "https://.a.test",
		"https://a..test", "https://a.test.", "https://*.test", "https://-host.test", "https://a-.test",
		"https://proxy.example.test:", "https://a.test:+1", "https://a.test:01", "https://a.test:0",
		"https://a.test:65536", "https://a.test:bad", "https://a.test:1:2", "https://a.test/", "https://a.test/path",
		"https://a.test?x=1", "https://a.test?", "https://a.test#", "https://a.test#frag", "https://a.test\n", "https://@a.test",
		"https://fixture-user:fixture-only@proxy.example.test", "https://proxy.example.test\\other",
		"https://[proxy.example.test]:443", "https://[11.22.33.44]", "https://EXAMPLE.test", "https://a.1", "https://bad_.test",
		"https://bad!.test", "https://bad%.test", "https://.test:444", "https://[fe80::1%25en0]:443",
		"https://[" + strings.Repeat("7", 70) + "]", "https://" + strings.Repeat("x", 64) + ".test",
		"https://" + strings.Repeat("x", 302) + ".test", "https://127.0.0.1:8080", "https://[::1]",
		"https://[::ffff:11.22.33.44]", "https://10.0.0.7:3128", "https://192.0.2.10:9443",
	} {
		if e := (Config{Provider: Generic, Endpoint: raw}).Validate(); e == nil {
			t.Errorf("accepted malformed endpoint #%d", i)
		}
	}
	for _, bad := range []string{"", "unexpected", "proxy_seller", "proxy-seller ", "webshare\n"} {
		if !errors.Is((Config{Provider: bad, Endpoint: testConfig().Endpoint}).Validate(), ErrConfig) {
			t.Error("unknown provider accepted")
		}
	}
}

func TestSensitiveValuesAreNotFormatted(t *testing.T) {
	c := testCredentials()
	if c.Validate() != nil || (Credentials{}).Validate() != nil {
		t.Fatal("ordinary credentials refused")
	}
	for _, bad := range []Credentials{{Username: "u"}, {Password: "p"}, {"a:b", "p"}, {"u", "x\ny"}, {" user", "x"},
		{"u", strings.Repeat("a", 257)}, {"u", "b\x7f"}, {"u", "秘密"}} {
		if bad.Validate() != ErrCredentials {
			t.Error("bad credentials not rejected")
		}
	}
	raw, e := json.Marshal(c)
	if e != nil || string(raw) != "{}" {
		t.Fatal("credential serialization exposed a field")
	}
	var decoded Credentials
	if err := json.Unmarshal([]byte(`{"username":"fixture-user","password":"fixture-only"}`), &decoded); err != ErrCredentials {
		t.Fatal("silently discarded authentication fields")
	}
	for _, v := range []any{c, &c, testConfig(), &Config{Provider: Generic, Endpoint: "https://fixture-user:fixture-only@proxy.example.test"}} {
		text := fmt.Sprintf("%s %v %+v %#v", v, v, v, v)
		if strings.Contains(text, "fixture-") || strings.Contains(text, "proxy.example.test") {
			t.Fatal("diagnostics contain configuration data")
		}
	}
}

func TestAddresses(t *testing.T) {
	for _, s := range []string{"0.0.0.0", "0.1.2.3", "10.0.0.5", "127.0.0.1", "100.64.0.1", "169.254.0.1",
		"172.16.0.1", "192.0.0.1", "192.0.2.1", "192.31.196.1", "192.52.193.1", "192.88.99.1",
		"192.168.7.1", "192.175.48.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "224.0.0.1",
		"240.0.0.1", "255.255.255.255", "::", "::1", "::ffff:10.1.2.3", "::ffff:127.0.0.1", "fe80::1%lo",
		"fc00::2", "ff02::1", "100::1", "64:ff9b::1", "2001::abcd", "2001:db8::2", "2002::1",
		"2620:4f:8000::1", "3fff::1", "4000::1", "2600::2%local"} {
		if AllowedDestination(netip.MustParseAddr(s)) {
			t.Errorf("special-use address accepted %s", s)
		}
	}
	if AllowedDestination(netip.Addr{}) || !AllowedDestination(approvedIP) || !AllowedDestination(approvedV6) {
		t.Fatal("incorrect address class")
	}
}

func TestPreflightWithoutNetwork(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	// These exported API cases must terminate before even a resolver lookup.
	cfg := Config{Provider: Generic, Endpoint: "http://proxy.invalid"}
	for _, c := range []Credentials{{}, testCredentials()} {
		if conn, e := Dial(ctx, cfg, c, approvedIP); conn != nil || !errors.Is(e, ErrInsecure) {
			t.Fatal("plaintext transport accepted")
		}
	}
	if e := Probe(ctx, cfg, approvedIP); !errors.Is(e, ErrInsecure) {
		t.Fatal("unexpected plaintext check")
	}
	cfg.Endpoint = "https://" + proxyIP.String()
	if conn, e := Dial(ctx, cfg, testCredentials(), netip.Addr{}); conn != nil || e != ErrTarget {
		t.Fatal("invalid target accepted")
	}
	if conn, e := Dial(ctx, cfg, Credentials{Username: "only"}, approvedIP); conn != nil || e != ErrCredentials {
		t.Fatal("one-sided authentication")
	}
	if conn, e := (transport{}).open(t.Context(), cfg, Credentials{}, proxyIP); conn != nil || e != ErrTarget {
		t.Fatal("self-reference accepted")
	}
	if conn, e := Dial(ctx, cfg, Credentials{}, approvedIP); conn != nil || !errors.Is(e, context.Canceled) {
		t.Fatal("accepted cancelled connection")
	}
}

func TestResolverAllAnswersAndSingleSelection(t *testing.T) {
	cfg := testConfig()
	endpoint, _ := cfg.parse()
	for _, tc := range []struct {
		ips     []netip.Addr
		want    netip.Addr
		wantErr error
	}{
		{[]netip.Addr{approvedV6, proxyIP}, proxyIP, nil}, {[]netip.Addr{proxyIP, approvedV6}, proxyIP, nil},
		{[]netip.Addr{approvedV6}, approvedV6, nil}, {nil, netip.Addr{}, ErrUnavailable},
		{make([]netip.Addr, 65), netip.Addr{}, ErrUnavailable},
		{[]netip.Addr{proxyIP, netip.MustParseAddr("10.2.3.4")}, netip.Addr{}, ErrConfig},
	} {
		queries := 0
		tr := transport{lookup: func(_ context.Context, network, name string) ([]netip.Addr, error) {
			queries++
			if network != "ip" || name != endpoint.host+"." {
				t.Fatal("unexpected lookup")
			}
			return tc.ips, nil
		}}
		got, e := tr.address(t.Context(), endpoint)
		if queries != 1 || got.Addr() != tc.want || !errors.Is(e, tc.wantErr) {
			t.Fatalf("incorrect address selection for %d replies", len(tc.ips))
		}
	}
	attempts := 0
	tr := transport{
		lookup: func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{proxyIP, approvedV6}, nil
		},
		dial: func(_ context.Context, network, address string) (net.Conn, error) {
			attempts++
			if network != "tcp" || address != netip.AddrPortFrom(proxyIP, endpoint.port).String() {
				t.Fatal("selected a different route")
			}
			return nil, errors.New("private-fixture rejected")
		},
	}
	if _, e := tr.open(t.Context(), cfg, testCredentials(), approvedIP); e != ErrUnavailable || attempts != 1 {
		t.Fatal("failure was not terminal and redacted")
	}
	tr.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return nil, errors.New("private-fixture resolver failure")
	}
	if _, e := tr.open(t.Context(), cfg, testCredentials(), approvedIP); e != ErrUnavailable || attempts != 1 {
		t.Fatal("resolver error was not terminal and redacted")
	}
}
