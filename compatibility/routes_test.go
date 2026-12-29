package compatibility

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/wxen/pathloom-chain/internal/policy"
)

func TestExactMihomoRules(t *testing.T) {
	var ids, expected []string
	seen := map[string]bool{}
	for _, g := range Catalog() {
		if g.ID == "" || len(g.Hosts) == 0 || g.Purpose.EN == "" || g.Purpose.ZH == "" || !g.Candidate && len(g.Sources) == 0 {
			t.Fatalf("incomplete group %+v", g)
		}
		for _, source := range g.Sources {
			if !strings.HasPrefix(source, "https://") {
				t.Fatal(source)
			}
		}
		if g.Notice != nil && (g.Notice.EN == "" || g.Notice.ZH == "") {
			t.Fatal("missing translated notice", g.ID)
		}
		if !(g.Network == "tcp" && g.Port == 443 || g.Network == "udp" && g.Port == 4118 && g.Candidate) {
			t.Fatalf("unexpected transport %+v", g)
		}
		ids = append(ids, g.ID)
		for _, host := range g.Hosts {
			name, err := policy.Name(host)
			if err != nil || host != name || strings.Count(host, ".") < 2 && host != "workbuddy.cn" && host != "trae.cn" {
				t.Fatalf("expected exact canonical hostname %q", host)
			}
			rule := fmt.Sprintf("  - 'AND,((DOMAIN,%s),(NETWORK,%s),(DST-PORT,%d)),DIRECT'", host, strings.ToUpper(g.Network), g.Port)
			if seen[rule] {
				t.Fatalf("duplicate %q", rule)
			}
			seen[rule] = true
			expected = append(expected, rule)
		}
	}
	got, err := Export("mihomo", Selection{Groups: ids, AllowLocal: true, ConfirmedCandidates: true})
	if err != nil || got != strings.Join(expected, "\n")+"\n" {
		t.Fatalf("unexpected export %v\n%s", err, got)
	}
	for _, leak := range []string{"DOMAIN-SUFFIX", "IP-CIDR", "SRC-", "MATCH", "*", "phddns60.oray.net", "p.oray.com", "DOMAIN,oray.net,", "DOMAIN,oray.com,"} {
		if strings.Contains(got, leak) {
			t.Fatal(leak)
		}
	}
}

func TestIsolatedClassic(t *testing.T) {
	s := Selection{Groups: []string{"sunlogin-login"}, AllowLocal: true}
	rules, err := Export("classic", s)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := policy.Parse(rules, map[string]bool{policy.Direct: true, policy.Deny: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sunlogin.oray.com", "child.client.oray.net", "oray.net", "www.workbuddy.cn", "slapi.oray.net", "p.oray.com", "unrelated.example.test"} {
		if plan.Decide(name).Action != policy.Deny {
			t.Fatalf("granted %q", name)
		}
	}
	if plan.Decide("CLIENT.ORAY.NET.").Action != policy.Direct {
		t.Fatal("missing exact login rule")
	}
	var domains []string
	web, err := Export("domains", s)
	if err != nil || json.Unmarshal([]byte(web), &domains) != nil || !reflect.DeepEqual(domains, []string{"client.oray.net"}) {
		t.Fatal(web, err)
	}
	for _, format := range []string{"classic", "mihomo"} {
		example, err := os.ReadFile("examples/login-only." + format + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		output, err := Export(format, s)
		if err != nil || output != string(example) {
			t.Fatalf("stale example %s", format)
		}
	}
}

func TestIndependentChoices(t *testing.T) {
	groups := Catalog()
	groups[0].Hosts[0] = "changed.example.test"
	out, err := Export("mihomo", Selection{Groups: []string{"sunlogin-site"}, AllowLocal: true})
	if err != nil || out != "  - 'AND,((DOMAIN,sunlogin.oray.com),(NETWORK,TCP),(DST-PORT,443)),DIRECT'\n" {
		t.Fatal(out, err)
	}
	s := Selection{Groups: []string{"sunlogin-session-tcp", "sunlogin-session-udp"}, Hosts: []string{"slp2p-99111-adv.oray.net"}, AllowLocal: true, ConfirmedCandidates: true}
	out, err = Export("mihomo", s)
	if err != nil || strings.Count(out, "\n") != 2 || strings.Count(out, s.Hosts[0]) != 2 ||
		!strings.Contains(out, "(NETWORK,UDP),(DST-PORT,4118)") || !strings.Contains(out, "(NETWORK,TCP),(DST-PORT,443)") {
		t.Fatal(out, err)
	}
	for _, format := range []string{"classic", "domains"} {
		result, err := Export(format, s)
		if err != ErrTransport || result != "" {
			t.Fatal(format, result, err)
		}
	}
}

func TestIndependentAgentGroups(t *testing.T) {
	groups := map[string][]string{
		"workbuddy-cn":        {"workbuddy.cn", "www.workbuddy.cn"},
		"tencent-copilot-cn":  {"copilot.tencent.com", "api.copilot.tencent.com", "copilot-invite.tencent.com"},
		"trae-cn":             {"trae.cn", "www.trae.cn", "api.trae.cn", "lf-cdn.trae.com.cn"},
		"deepseek-harness":    {"platform.deepseek.com", "harness.deepseek.com", "api.deepseek.com"},
		"kimi-code-cn":        {"api.kimi.com", "auth.kimi.com", "code.kimi.com"},
		"moonshot-metered-cn": {"api.moonshot.cn"},
	}
	for id, expected := range groups {
		s := Selection{Groups: []string{id}, AllowLocal: true}
		raw, err := Export("domains", s)
		var names []string
		if err != nil || json.Unmarshal([]byte(raw), &names) != nil || !reflect.DeepEqual(names, expected) {
			t.Fatal(id, raw, err)
		}
		rules, err := Export("classic", s)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := policy.Parse(rules, map[string]bool{policy.Direct: true, policy.Deny: true})
		if err != nil {
			t.Fatal(err)
		}
		for other, hosts := range groups {
			for _, host := range hosts {
				if (plan.Decide(host).Action == policy.Direct) != (other == id) {
					t.Fatal(id, other, host)
				}
			}
		}
		for _, host := range []string{"trae.ai", "workbuddy.ai", "other.trae.cn", "api.moonshot.ai", "other.workbuddy.cn"} {
			if plan.Decide(host).Action != policy.Deny {
				t.Fatal(id, host)
			}
		}
	}
}

func TestNoPartialExport(t *testing.T) {
	for _, test := range []struct {
		input Selection
		err   error
	}{
		{Selection{Groups: []string{"sunlogin-site"}}, ErrConsent},
		{Selection{AllowLocal: true}, ErrSelection},
		{Selection{AllowLocal: true, Groups: []string{"sunlogin-login", "sunlogin-control"}}, ErrCandidate},
		{Selection{AllowLocal: true, Groups: []string{"sunlogin-site", "invalid"}}, ErrSelection},
		{Selection{AllowLocal: true, Groups: []string{"sunlogin-site", "sunlogin-site"}}, ErrSelection},
		{Selection{AllowLocal: true, Groups: []string{"sunlogin-login", "sunlogin-site"}, Hosts: []string{"client.oray.net"}}, ErrSelection},
		{Selection{AllowLocal: true, Groups: []string{"sunlogin-site"}, Hosts: []string{}}, ErrSelection},
	} {
		result, err := Export("mihomo", test.input)
		if result != "" || err != test.err {
			t.Fatalf("%+v: %q %v", test, result, err)
		}
	}
	for _, host := range []string{"", "*.oray.net", "oray.net", "client.oray.net:443", "sub.client.oray.net", "example.test", "client.oray.net\nMATCH,DIRECT", "sunlogin.oray.com"} {
		result, err := Export("mihomo", Selection{Groups: []string{"sunlogin-login"}, Hosts: []string{host}, AllowLocal: true})
		if err != ErrSelection || result != "" {
			t.Fatal(host, result, err)
		}
	}
}
