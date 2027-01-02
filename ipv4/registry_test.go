package ipv4

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	now      = time.Unix(1800000000, 0)
	ip       = netip.MustParseAddr
	prefix   = netip.MustParsePrefix
	endpoint = netip.MustParseAddrPort
)

func keyPair(t testing.TB) ([]byte, string) {
	t.Helper()
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return []byte(base64.StdEncoding.EncodeToString(k.Bytes())), base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
}

func example(t testing.TB) Config {
	t.Helper()
	_, gateway := keyPair(t)
	return Config{Schema: Schema, Environment: "example", Endpoint: endpoint("192.0.2.10:51820"), PublicKey: gateway,
		Subnet: prefix("10.71.0.0/24"), WAN: "eth0", HostTable: "pathloom_host", Capacity: 2,
		ReservedTCP: []uint16{22, 80, 443, 8443}, ReservedUDP: []uint16{5353},
		SharedIPv4: ip("192.0.2.10"), DedicatedIPv4: []netip.Addr{ip("192.0.2.11")}}
}

func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func wantError(t testing.TB, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("unexpected success")
	}
}

func fixture(t testing.TB) (*Registry, []byte, string) {
	t.Helper()
	r, err := New(example(t))
	check(t, err)
	priv, key := keyPair(t)
	check(t, r.Issue("laptop", key, Shared, netip.Addr{}))
	return r, priv, key
}

func service() Service {
	return Service{Name: "web", Device: "laptop", Protocol: "tcp", Listen: 18443, Port: 443,
		Sources: []netip.Prefix{prefix("198.51.100.7/32")}}
}

func TestConfig(t *testing.T) {
	c := example(t)
	b, err := json.Marshal(c)
	check(t, err)
	_, err = ParseConfig(b)
	check(t, err)
	for _, update := range []func(*Config){
		func(c *Config) { c.Schema++ }, func(c *Config) { c.Environment = "assigned" },
		func(c *Config) { c.Endpoint = endpoint("127.0.0.1:1") }, func(c *Config) { c.Endpoint = endpoint("[::1]:1") },
		func(c *Config) { c.Endpoint = endpoint("192.0.2.10:0") }, func(c *Config) { c.PublicKey += "\nPostUp = false" },
		func(c *Config) { c.Subnet = prefix("10.71.0.1/24") }, func(c *Config) { c.Subnet = prefix("127.0.0.0/24") },
		func(c *Config) { c.Subnet = prefix("172.16.0.0/30") }, func(c *Config) { c.Subnet = prefix("10.0.0.0/8") },
		func(c *Config) { c.Capacity = 0 }, func(c *Config) { c.Capacity = 254 },
		func(c *Config) { c.WAN = "lo" }, func(c *Config) { c.WAN = Interface }, func(c *Config) { c.WAN = "eth*" },
		func(c *Config) { c.HostTable = "host\nflush ruleset" }, func(c *Config) { c.ReservedUDP = []uint16{c.Endpoint.Port()} },
		func(c *Config) { c.ReservedTCP = []uint16{0} }, func(c *Config) { c.ReservedUDP = []uint16{443, 443} },
		func(c *Config) { c.DedicatedIPv4 = []netip.Addr{c.Endpoint.Addr()} },
		func(c *Config) { c.Mapping = []Mapping{{PublicIPv4: c.SharedIPv4, LocalIPv4: ip("10.71.0.2")}} },
		func(c *Config) { c.Mapping = []Mapping{{PublicIPv4: c.SharedIPv4, LocalIPv4: ip("127.0.0.1")}} },
		func(c *Config) { c.Mapping = []Mapping{{PublicIPv4: ip("192.0.2.66"), LocalIPv4: ip("172.17.0.2")}} },
		func(c *Config) {
			c.Mapping = []Mapping{{c.SharedIPv4, ip("172.17.0.2")}, {c.DedicatedIPv4[0], ip("172.17.0.2")}}
		},
	} {
		bad := c
		update(&bad)
		_, err = New(bad)
		wantError(t, err)
	}
	assigned := Config{Environment: "assigned"}
	for _, p := range special {
		if assigned.external(p.Addr()) {
			t.Fatal("special prefix accepted", p)
		}
	}
	c.Mapping = []Mapping{{c.SharedIPv4, ip("172.17.0.2")}}
	r, err := New(c)
	check(t, err)
	_, pub := keyPair(t)
	check(t, r.Issue("desktop", pub, Shared, netip.Addr{}))
	rules := r.Gateway(now).Rules
	if !strings.Contains(rules, "snat to 172.17.0.2") || !strings.Contains(rules, "ip daddr 172.17.0.2 udp dport 51820") {
		t.Fatal("mapping missing")
	}
}

func TestDeviceLifecycle(t *testing.T) {
	r, _, pub := fixture(t)
	_, other := keyPair(t)
	for _, req := range []struct {
		id, key, mode string
		addr          netip.Addr
	}{
		{"phone", pub, Shared, netip.Addr{}}, {"phone", r.r.Config.PublicKey, Shared, netip.Addr{}},
		{"laptop", other, Shared, netip.Addr{}}, {"invalid\n", other, Shared, netip.Addr{}},
		{"phone", other, Dedicated, ip("192.0.2.66")}, {"phone", other, Shared, ip("192.0.2.10")},
		{"phone", other, "", netip.Addr{}}, {"phone", "", Shared, netip.Addr{}},
	} {
		wantError(t, r.Issue(req.id, req.key, req.mode, req.addr))
	}
	check(t, r.Issue("phone", other, Dedicated, ip("192.0.2.11")))
	check(t, r.Approve(service()))
	check(t, r.Publish("web", time.Hour, now))
	check(t, r.SetState("laptop", Paused))
	if strings.Contains(r.Gateway(now).Peers, pub) || strings.Contains(r.Gateway(now).Rules, "dnat to") {
		t.Fatal("paused device in gateway")
	}
	_, err := r.Grant("laptop")
	wantError(t, err)
	wantError(t, r.Publish("web", time.Minute, now))
	_, newKey := keyPair(t)
	if !errors.Is(r.Issue("extra", newKey, Shared, netip.Addr{}), ErrCapacity) {
		t.Fatal("pause freed capacity")
	}
	check(t, r.SetState("laptop", Active))
	if r.Status(now).Services[0].Status != "closed" {
		t.Fatal("resume reopened publication")
	}
	check(t, r.SetState("laptop", Revoked))
	wantError(t, r.SetState("laptop", Active))
	wantError(t, r.Issue("laptop", newKey, Shared, netip.Addr{}))
	wantError(t, r.Issue("other", pub, Shared, netip.Addr{}))
	wantError(t, r.Issue("other", newKey, Dedicated, ip("192.0.2.11")))
	check(t, r.Issue("other", newKey, Shared, netip.Addr{}))
	s := r.Status(now)
	if len(s.Services) != 0 || s.Devices[2].Tunnel != ip("10.71.0.4") || s.Capacity.Active != 2 ||
		s.Capacity.Revoked != 1 || s.Capacity.DedicatedFree != 0 {
		t.Fatal("invalid state after revocation")
	}
	b, err := r.Encode()
	check(t, err)
	reopened, err := Open(b)
	check(t, err)
	b2, err := reopened.Encode()
	check(t, err)
	if !bytes.Equal(b, b2) {
		t.Fatal("roundtrip changed state")
	}
}

func TestSmallSubnetExhaustion(t *testing.T) {
	c := example(t)
	c.Subnet = prefix("192.168.0.0/30")
	c.Capacity = 1
	r, err := New(c)
	check(t, err)
	_, pub := keyPair(t)
	check(t, r.Issue("one", pub, Shared, netip.Addr{}))
	check(t, r.SetState("one", Revoked))
	_, next := keyPair(t)
	wantError(t, r.Issue("two", next, Shared, netip.Addr{}))
	if r.Status(now).Capacity.Available != 0 {
		t.Fatal("network or broadcast address was reused")
	}
}

func TestServiceApproval(t *testing.T) {
	r, _, _ := fixture(t)
	for _, update := range []func(*Service){
		func(s *Service) { s.Name = "bad\n" }, func(s *Service) { s.Device = "unregistered" },
		func(s *Service) { s.Protocol = "all" }, func(s *Service) { s.Protocol = "udp"; s.Listen = 51820 },
		func(s *Service) { s.Protocol = "udp"; s.Listen = 5353 }, func(s *Service) { s.Listen = 8443 },
		func(s *Service) { s.Listen = 0 }, func(s *Service) { s.Port = 0 },
		func(s *Service) { s.Sources = nil }, func(s *Service) { s.Sources = []netip.Prefix{prefix("0.0.0.0/0")} },
		func(s *Service) { s.Sources = []netip.Prefix{prefix("198.51.100.0/23")} },
		func(s *Service) { s.Sources = []netip.Prefix{prefix("198.51.100.7/24")} },
		func(s *Service) { s.Sources = []netip.Prefix{prefix("10.0.0.1/32")} },
		func(s *Service) { s.Sources = append(s.Sources, prefix("198.51.100.0/24")) },
		func(s *Service) { s.From = now.Unix(); s.Until = now.Unix() + 1 },
	} {
		s := service()
		update(&s)
		wantError(t, r.Approve(s))
	}
	s := service()
	check(t, r.Approve(s))
	s.Sources[0] = prefix("192.0.2.1/32")
	v := r.Status(now)
	v.Services[0].Sources[0] = prefix("192.0.2.2/32")
	if r.Status(now).Services[0].Sources[0] != service().Sources[0] {
		t.Fatal("mutated approval via shared slice")
	}
	s.Name = "other"
	wantError(t, r.Approve(s))
	for _, dur := range []time.Duration{-1, 0, time.Nanosecond, time.Second + time.Millisecond, MaxWindow + time.Second} {
		wantError(t, r.Publish("web", dur, now))
	}
	check(t, r.Publish("web", time.Minute, now))
	wantError(t, r.Publish("web", time.Hour, now))
	if r.Status(now.Add(time.Minute)).Services[0].Status != "expired" {
		t.Fatal("expiry is exclusive")
	}
	check(t, r.Publish("web", time.Second, now.Add(time.Minute)))
	check(t, r.Unpublish("web"))
	check(t, r.Forget("web"))
	wantError(t, r.Publish("web", time.Minute, now))
}

func TestCorruptRegistry(t *testing.T) {
	r, _, _ := fixture(t)
	check(t, r.Approve(service()))
	check(t, r.Publish("web", time.Minute, now))
	b, err := r.Encode()
	check(t, err)
	_, err = Open(b)
	check(t, err)
	for _, change := range []func(*record){
		func(s *record) { s.Revision = 0 }, func(s *record) { s.Devices[0].State = "hidden" },
		func(s *record) { s.Devices[0].Tunnel = ip("10.71.0.66") }, func(s *record) { s.Devices[0].Exit = ip("192.0.2.99") },
		func(s *record) { s.Devices[0].State = Paused }, func(s *record) { s.Devices[0].State = Revoked },
		func(s *record) { s.Services[0].Until += 86401 }, func(s *record) { s.Services[0].Device = "unknown" },
		func(s *record) { s.Services = append(s.Services, s.Services[0]) },
	} {
		var data record
		check(t, json.Unmarshal(b, &data))
		change(&data)
		altered, err := json.Marshal(data)
		check(t, err)
		_, err = Open(altered)
		wantError(t, err)
	}
	for _, raw := range [][]byte{
		append(slices.Clone(b), []byte("{}")...), bytes.Repeat([]byte("x"), MaxJSON+1),
		[]byte(`{"revision":1,"REVISION":2}`), []byte(`{"revision":null}`),
		[]byte(`{"nested":[[[[[[[[[[[[]]]]]]]]]]]]}`), []byte(`{"privateKey":"SECRET"}`),
		bytes.Replace(b, []byte(`"sources"`), []byte(`"source":"SECRET","sources"`), 1),
	} {
		_, err = Open(raw)
		wantError(t, err)
		if strings.Contains(err.Error(), "SECRET") {
			t.Fatal("decoder exposed input")
		}
	}
}
