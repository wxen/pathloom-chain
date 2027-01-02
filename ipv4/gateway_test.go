package ipv4

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestProfileAndKeyIsolation(t *testing.T) {
	r, private, pub := fixture(t)
	check(t, r.Approve(service()))
	check(t, r.Publish("web", time.Hour, now))
	_, other := keyPair(t)
	check(t, r.Issue("phone", other, Dedicated, ip("192.0.2.11")))
	g, err := r.Grant("laptop")
	check(t, err)
	b, err := json.Marshal(g)
	check(t, err)
	if bytes.Contains(b, []byte(other)) || bytes.Contains(b, []byte("phone")) || bytes.Contains(b, []byte("198.51.100")) {
		t.Fatal("cross-device data in grant")
	}
	g, err = ParseGrant(b)
	check(t, err)
	var encoded []byte
	encoded, err = r.Encode()
	check(t, err)
	status, err := json.Marshal(r.Status(now))
	check(t, err)
	full, err := json.Marshal(r.Gateway(now))
	check(t, err)
	for _, buf := range [][]byte{encoded, b, status, full} {
		if bytes.Contains(buf, private) || bytes.Contains(buf, []byte("PrivateKey")) {
			t.Fatal("private key escaped the device")
		}
	}
	if bytes.Contains(status, []byte(pub)) || bytes.Contains(status, []byte(g.GatewayKey)) {
		t.Fatal("public key in status")
	}
	for _, end := range []string{"", "\n", "\r\n"} {
		key := append(bytes.Clone(private), end...)
		got, err := PublicKey(key)
		check(t, err)
		if got != pub {
			t.Fatal("wrong derived key")
		}
		pub2, err := KeyFile([]byte(pub + end))
		check(t, err)
		if pub2 != pub {
			t.Fatal("public key format mismatch")
		}
		out, err := g.Profile(key, true, true)
		check(t, err)
		expected := "[Interface]\nPrivateKey = " + string(private) + "\nAddress = 10.71.0.2/32\n\n[Peer]\nPublicKey = " + g.GatewayKey +
			"\nEndpoint = 192.0.2.10:51820\nAllowedIPs = 0.0.0.0/0\nPersistentKeepalive = 25\n"
		if string(out) != expected {
			t.Fatal("unexpected client fields")
		}
		clear(out)
	}
	_, err = g.Profile(private, false, false)
	wantError(t, err)
	wrong, _ := keyPair(t)
	_, err = g.Profile(wrong, true, true)
	wantError(t, err)
	for _, bad := range [][]byte{nil, []byte("secret"), []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))),
		append(bytes.Clone(private), "\nPostUp = unsafe"...)} {
		_, err = g.Profile(bad, true, true)
		wantError(t, err)
	}
	g.GatewayKey += "\nDNS = unsafe"
	_, err = g.Profile(private, true, false)
	wantError(t, err)
}

func TestGatewayRules(t *testing.T) {
	r, _, pub := fixture(t)
	check(t, r.Approve(service()))
	closed := r.Gateway(now)
	if strings.Contains(closed.Rules, "dnat to") {
		t.Fatal("approval opened service")
	}
	check(t, r.Publish("web", time.Minute, now))
	b := r.Gateway(now)
	for _, bad := range []string{"flush ruleset", "flush table", "delete table", "flush chain inet pathloom_host input", "flush chain inet pathloom_host forward", "PrivateKey", "PostUp", "0.0.0.0/0"} {
		if strings.Contains(b.Attach+b.Rules+b.Disable+b.Peers, bad) {
			t.Fatalf("unexpected %q", bad)
		}
	}
	for _, required := range []string{
		"create table ip pathloom_ipv4",
		"insert rule inet pathloom_host input jump pl4_input",
		"insert rule inet pathloom_host forward jump pl4_forward",
		"type filter hook forward priority -20",
	} {
		if !strings.Contains(b.Attach, required) {
			t.Fatal("missing attachment", required)
		}
	}
	for _, required := range []string{
		`iifname "eth0" ip saddr { 198.51.100.7/32 } ip daddr 192.0.2.10 tcp dport 18443`,
		`dnat to 10.71.0.2:443`, `snat to 192.0.2.10`, `ip daddr 10.71.0.2 tcp dport 443 ct direction original`,
		`tcp sport 443 ct direction reply`, `ct original ip daddr 192.0.2.10 ct original proto-dst 18443`,
		`iifname "plwg0" drop`, `oifname "plwg0" drop`, `ct direction reply ct status snat`,
	} {
		if !strings.Contains(b.Rules, required) {
			t.Fatal("missing guard", required)
		}
	}
	if strings.Count(b.Rules, "meta time >= 1800000000 meta time < 1800000060") != 5 {
		t.Fatal("window must cover DNAT and both directions in both filters")
	}
	if !strings.Contains(b.Peers, pub) || !strings.Contains(b.Peers, "AllowedIPs = 10.71.0.2/32") {
		t.Fatal("peer binding missing")
	}
	for _, s := range []string{b.Disable, r.Gateway(now.Add(time.Minute)).Rules, r.Gateway(now.Add(-time.Second)).Rules} {
		if strings.Contains(s, "dnat to") || strings.Contains(s, "ct status dnat") {
			t.Fatal("publication outside its time window")
		}
	}
	if strings.Contains(b.Disable, " accept") || strings.Contains(b.Disable, "snat to") {
		t.Fatal("disable was permissive")
	}
	check(t, r.SetState("laptop", Revoked))
	empty := r.Gateway(now)
	if strings.Contains(empty.Rules, " accept") || strings.Contains(empty.Peers, "[Peer]") {
		t.Fatal("revoked device still reachable")
	}
}

func TestStandaloneRules(t *testing.T) {
	c := example(t)
	c.HostTable = ""
	r, err := New(c)
	check(t, err)
	_, key := keyPair(t)
	check(t, r.Issue("laptop", key, Shared, netip.Addr{}))
	b := r.Gateway(now)
	if strings.Contains(b.Attach+b.Rules+b.Disable, "inet ") {
		t.Fatal("unexpected host filter hook")
	}
}

func FuzzParseGrant(f *testing.F) {
	r, _, _ := fixture(f)
	g, err := r.Grant("laptop")
	check(f, err)
	b, err := json.Marshal(g)
	check(f, err)
	f.Add(b)
	f.Add([]byte("{}"))
	f.Add([]byte(`{"schema":1,"schema":2}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		if parsed, err := ParseGrant(b); err == nil {
			out, err := json.Marshal(parsed)
			check(t, err)
			roundtrip, err := ParseGrant(out)
			check(t, err)
			if parsed != roundtrip {
				t.Fatal("grant roundtrip failed")
			}
		}
	})
}

func TestCompleteGatewayProfile(t *testing.T) {
	cfg := example(t)
	key, gateway := keyPair(t)
	cfg.PublicKey = gateway
	r, err := New(cfg)
	check(t, err)
	firstPrivate, first := keyPair(t)
	_, second := keyPair(t)
	check(t, r.Issue("laptop", first, Shared, netip.Addr{}))
	check(t, r.Issue("phone", second, Dedicated, cfg.DedicatedIPv4[0]))
	check(t, r.SetState("phone", Paused))
	_, err = r.GatewayProfile(firstPrivate)
	wantError(t, err)
	full, err := r.GatewayProfile(key)
	check(t, err)
	defer clear(full)
	if !bytes.Contains(full, key) || !bytes.Contains(full, []byte(first)) || bytes.Contains(full, []byte(second)) ||
		bytes.Contains(full, firstPrivate) || !bytes.Contains(full, []byte("ListenPort = 51820")) {
		t.Fatal("expected the gateway identity and only active public peers")
	}
	check(t, r.SetState("laptop", Revoked))
	empty, err := r.GatewayProfile(key)
	check(t, err)
	defer clear(empty)
	if !bytes.Contains(empty, key) || bytes.Contains(empty, []byte("[Peer]")) {
		t.Fatal("incorrect empty peer sync")
	}
}
