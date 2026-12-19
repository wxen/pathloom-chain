package clientprofile

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func example() Spec {
	return Spec{
		Endpoint: "https://proxy.example.test:9443",
		Username: "fixture-user",
		Password: "fixture_only.A-0~",
		Domains:  []string{"docs.example.test", "git.example.test"},
		PublicCA: true,
	}
}

func TestCurl(t *testing.T) {
	const base = `noproxy = ""
proto = "=https"
proto-redir = "=https"
proxy = "https://proxy.example.test:9443"
proxy-basic
proxy-user = "fixture-user:fixture_only.A-0~"
`
	for _, public := range []bool{false, true} {
		s := example()
		s.PublicCA = public
		got, e := Render(s, "curl")
		want := base
		if !public {
			want += "proxy-cacert = \"proxy-ca.pem\"\n"
		}
		if e != nil || string(got) != want {
			t.Fatalf("unexpected curl profile, public CA = %v, error = %v", public, e)
		}
	}
}

func TestMihomo(t *testing.T) {
	s := example()
	// YAML parsers must see strings here even if these resemble numbers or booleans.
	s.Username = "true"
	s.Password = "1234e123"
	before := slices.Clone(s.Domains)
	got, e := Render(s, "mihomo")
	const want = `mode: rule
allow-lan: false
proxies:
  - name: Pathloom
    type: http
    server: "proxy.example.test"
    port: 9443
    tls: true
    skip-cert-verify: false
    username: "true"
    password: "1234e123"
rules:
  - "AND,((DOMAIN,docs.example.test),(NETWORK,TCP),(DST-PORT,443)),Pathloom"
  - "AND,((DOMAIN,git.example.test),(NETWORK,TCP),(DST-PORT,443)),Pathloom"
  - "MATCH,REJECT"
`
	if e != nil || string(got) != want {
		t.Fatalf("unexpected Mihomo profile, error = %v", e)
	}
	if !slices.Equal(before, s.Domains) {
		t.Fatal("mutated source allowlist")
	}
	s.PublicCA = false
	got, e = Render(s, "mihomo")
	if got != nil || !errors.Is(e, ErrMihomoPrivateCA) {
		t.Fatal("private trust must not result in a Mihomo profile")
	}
}

func TestShadowrocket(t *testing.T) {
	s := example()
	before := slices.Clone(s.Domains)
	const want = `[Proxy]
Pathloom=https,proxy.example.test,9443,fixture-user,fixture_only.A-0~

[Rule]
DOMAIN,docs.example.test,Pathloom
DOMAIN,git.example.test,Pathloom
FINAL,DIRECT
`
	got, e := Render(s, "shadowrocket")
	if e != nil || string(got) != want {
		t.Fatal("unexpected Shadowrocket split profile")
	}
	if !slices.Equal(before, s.Domains) {
		t.Fatal("mutated source allowlist")
	}
	s.Endpoint = "https://proxy.example.test"
	got, e = Render(s, "shadowrocket")
	if e != nil || string(got) != strings.Replace(want, ",9443,", ",443,", 1) {
		t.Fatal("unexpected default HTTPS port")
	}
	s.PublicCA = false
	got, e = Render(s, "shadowrocket")
	if got != nil || !errors.Is(e, ErrShadowrocketPrivateCA) {
		t.Fatal("private trust must not result in a Shadowrocket profile")
	}
}

func TestProxyAuthority(t *testing.T) {
	for _, tt := range []struct {
		raw, host string
		port      int
	}{
		{"https://proxy.example.test", "proxy.example.test", 443},
		{"https://proxy.example.test:1", "proxy.example.test", 1},
		{"https://proxy.example.test:65535", "proxy.example.test", 65535},
		{"https://192.0.2.8:9443", "192.0.2.8", 9443},
		{"https://127.0.0.1:9443", "127.0.0.1", 9443},
		{"https://10.77.0.2:9443", "10.77.0.2", 9443},
		{"https://172.24.0.27:9443", "172.24.0.27", 9443},
		{"https://192.168.99.248:9443", "192.168.99.248", 9443},
	} {
		host, port, ok := endpoint(tt.raw)
		if !ok || host != tt.host || port != tt.port {
			t.Errorf("unexpected endpoint parse for %q", tt.raw)
		}
		s := example()
		s.Endpoint = tt.raw
		s.PublicCA = false
		got, err := Render(s, "curl")
		if err != nil || !strings.Contains(string(got), fmt.Sprintf("proxy = %q\n", tt.raw)) || !bytes.Contains(got, []byte("proxy-ca.pem")) {
			t.Errorf("missing private-CA curl endpoint %q", tt.raw)
		}
	}
}

func mustReject(t *testing.T, s Spec) {
	t.Helper()
	for _, f := range []string{"curl", "mihomo", "shadowrocket"} {
		out, e := Render(s, f)
		if out != nil || e == nil {
			t.Fatalf("expected %s to reject an invalid spec without returning any profile bytes", f)
		}
		for _, v := range []string{"fixture-user", "fixture_only", "sentinel-private"} {
			if strings.Contains(e.Error(), v) {
				t.Fatal("error contains sensitive input")
			}
		}
	}
}

func TestRejectInvalidEndpoint(t *testing.T) {
	for _, raw := range []string{
		"", "http://proxy.example.test", "proxy.example.test:443", "https://", "HTTPS://proxy.example.test",
		"https://proxy.example.test/", "https://proxy.example.test/a", "https://proxy.example.test?x=1",
		"https://proxy.example.test?", "https://proxy.example.test#", "https://name@proxy.example.test",
		"https://name:sentinel-private@proxy.example.test:1234", "https://proxy.example.test:",
		"https://proxy.example.test:+443", "https://proxy.example.test:0443", "https://proxy.example.test:0",
		"https://proxy.example.test:65536", "https://proxy.example.test:bad", "https://proxy.example.test:443:",
		"https://proxy.example.test:443\nnext", "https://proxy.example.test%0aoption",
		"https://127.000.0.1:9443", "https://0.0.0.0:9443", "https://0.5.0.1:9443", "https://169.254.2.3",
		"https://224.0.0.1", "https://255.255.255.255", "https://[::1]:443", "https://.example.test",
		"https://proxy.example.test\\host", "https://proxy.example.test. ", "https://*.example.test",
	} {
		s := example()
		s.Endpoint = raw
		mustReject(t, s)
	}
}

func TestRejectAmbiguousTargetsAndTokens(t *testing.T) {
	for _, d := range []string{
		"", "*", "*.*", "*.example.test", ".example.test", "docs.example.test.", "docs..test", "localhost",
		"127.0.0.1", "192.0.2.8", "127.1", "123.123", "[::1]", "domain.test:443",
		"https://docs.example.test", "docs.example.test/file", "docs.example.test?secret",
		"DOCS.example.test", "é.example.test", "ab_cd.example.test", "bad-.test", "-bad.test", "x.-test", "x.test-",
		"a.test,REJECT", "b.test\r\nother", "a.test)", "a.test\x00", "a.test ", strings.Repeat("a", 64) + ".test",
		strings.Repeat("ab.", 85) + "test",
	} {
		s := example()
		s.Domains = append(s.Domains, d)
		mustReject(t, s)
	}
	for _, ds := range [][]string{nil, {}, {"a.test", "a.test"}, make([]string, 129)} {
		s := example()
		s.Domains = ds
		mustReject(t, s)
	}
	for _, v := range []string{"", " ", "a b", "a:b", "u@name", "sentinel-private#", "extra,field", "[Rule]", "key=value", "abc;option", "\x00", "secret\r", "line\nbreak", "quoted\"", "\\path", "text\ttext", "值", strings.Repeat("a", 257)} {
		s := example()
		s.Username = v
		mustReject(t, s)
		s = example()
		s.Password = v
		mustReject(t, s)
	}
}

func TestBoundariesAndRedaction(t *testing.T) {
	s := example()
	s.Domains = []string{"xn--fsqu00a.xn--0zwm56d", strings.Repeat("a.", 125) + "com"}
	for i := len(s.Domains); i < 128; i++ {
		s.Domains = append(s.Domains, fmt.Sprintf("h%d.example.test", i))
	}
	got, e := Render(s, "mihomo")
	if e != nil || bytes.Count(got, []byte("(DOMAIN,")) != 128 || !bytes.HasSuffix(got, []byte("  - \"MATCH,REJECT\"\n")) {
		t.Fatal("maximum explicit allowlist failed")
	}
	got, e = Render(s, "shadowrocket")
	if e != nil || bytes.Count(got, []byte("\nDOMAIN,")) != 128 || !bytes.HasSuffix(got, []byte("\nFINAL,DIRECT\n")) {
		t.Fatal("maximum Shadowrocket allowlist failed")
	}
	for _, f := range []string{"", "CURL", "curl\n", "mihomo.yaml", "shadowrocket.conf", "Shadowrocket", "shadowrocket\n", "script"} {
		if got, e := Render(s, f); e == nil || got != nil {
			t.Fatal("unsupported format accepted")
		}
	}
	dump := fmt.Sprintf("%v %+v %#v", s, s, s)
	for _, v := range []string{s.Endpoint, s.Username, s.Password, s.Domains[0]} {
		if strings.Contains(dump, v) {
			t.Fatal("spec formatting exposes protected values")
		}
	}
}

func FuzzProfileAtoms(f *testing.F) {
	for _, v := range []string{"docs.example.test", "proxy.example.test:443", "fixture-only", "a\nb", "x.test,OTHER", "", "\x00", "éxample.test"} {
		f.Add(v)
	}
	f.Fuzz(func(t *testing.T, v string) {
		for _, field := range []string{"host", "username", "password", "domain"} {
			s := example()
			switch field {
			case "host":
				s.Endpoint = "https://" + v
			case "username":
				s.Username = v
			case "password":
				s.Password = v
			case "domain":
				s.Domains = []string{v}
			}
			for _, format := range []string{"curl", "mihomo", "shadowrocket"} {
				got, e := Render(s, format)
				if e != nil {
					if got != nil {
						t.Fatal("partial result returned on failure")
					}
					continue
				}
				if bytes.ContainsAny(got, "\r\x00") {
					t.Fatal("unsafe byte in rendered data")
				}
				if format == "curl" {
					if bytes.Count(got, []byte("\n")) != 6 || !bytes.HasPrefix(got, []byte("noproxy = \"\"\nproto = \"=https\"\nproto-redir = \"=https\"\nproxy = \"https://")) {
						t.Fatal("unexpected curl options")
					}
				} else if format == "shadowrocket" {
					if bytes.Count(got, []byte("\n")) != 5+len(s.Domains) ||
						bytes.Count(got, []byte(",")) != 5+2*len(s.Domains) ||
						!bytes.HasPrefix(got, []byte("[Proxy]\nPathloom=https,")) ||
						bytes.Count(got, []byte("\nDOMAIN,")) != len(s.Domains) ||
						!bytes.HasSuffix(got, []byte("\nFINAL,DIRECT\n")) {
						t.Fatal("unexpected Shadowrocket structure")
					}
				} else if bytes.Count(got, []byte("\n")) != 13+len(s.Domains) || !bytes.HasSuffix(got, []byte("  - \"MATCH,REJECT\"\n")) {
					t.Fatal("unexpected rule layout")
				}
			}
		}
	})
}
