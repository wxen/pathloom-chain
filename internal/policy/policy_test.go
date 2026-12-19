package policy

import (
	"strings"
	"testing"
)

func TestDomain(t *testing.T) {
	for raw, want := range map[string]string{"HTTPS://Docs.Example.Test/": "docs.example.test", "docs.example.test.": "docs.example.test", "  example.test  ": "example.test", "例子.测试": "xn--fsqu00a.xn--0zwm56d"} {
		if n, err := Name(raw); err != nil || n != want {
			t.Errorf("%q: %s %v", raw, n, err)
		}
	}
	for _, raw := range []string{"", "192.0.2.99", "[::1]", "1.2.3.045", "test", "test.", "*.example.test", "a..test", ".test", "test.test..", "https://example.test:443/", "https://example.test:", "http://a@b.test/", "a.test/path", "http://a.test/a", "//a.test", "https://a.test?", "a.test#", "https://a.test/%2f", "abc\n.test", "a.test:@", "https://a.test#s", "file://lib.test", "-a.test", "a.test-", "ab_cd.test", "x." + strings.Repeat("a", 64), "0x7f.1"} {
		if _, err := Name(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

var actions = map[string]bool{Direct: true, Deny: true, "hub": true}

func TestParseAndMatch(t *testing.T) {
	p, err := Parse("# 1\nDOMAIN, docs.example.test, DIRECT\nDOMAIN-SUFFIX,example.test,hub\nMATCH,REJECT\n", actions)
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]Match{"docs.example.test": {Direct, 1}, "any.example.test": {"hub", 2}, "example.test": {"hub", 2}, "badexample.test": {Deny, 0}, "example.test.foreign": {Deny, 0}, "https://example.test/secret": {Deny, 0}} {
		if got := p.Decide(raw); got != want {
			t.Errorf("%s got %#v", raw, got)
		}
	}
}
func TestNoImplicitExpansion(t *testing.T) {
	for _, s := range []string{"MATCH,other", "DOMAIN,a.test,hub", "MATCH,direct\nDOMAIN,x.test,hub", "SCRIPT,abc,hub\nMATCH,direct", "DOMAIN,x.test/path,hub\nMATCH,direct", "DOMAIN-SUFFIX,x.test,hub\nDOMAIN,b.x.test,deny\nMATCH,direct", "DOMAIN,x.test,hub\nDOMAIN,X.TEST.,deny\nMATCH,direct", "MATCH,DIRECT\nMATCH,DENY", "MATCH,", "MATCH,DIRECT,extra", strings.Repeat("#", 33000)} {
		if _, e := Parse(s, actions); e == nil {
			t.Errorf("accepted invalid input %.55s", s)
		}
	}
	if p, e := Parse("DOMAIN,x.test,deny\nDOMAIN-SUFFIX,x.test,hub\nMATCH,direct", actions); e != nil || p.Decide("child.x.test").Action != "hub" {
		t.Error("narrow exception first should work")
	}
}
func TestLimitsAndDeny(t *testing.T) {
	if (Plan{}).Decide("a.test").Action != Deny {
		t.Fatal("unset default did not deny")
	}
	if _, e := (Plan{Rules: make([]Rule, 129), Default: Deny}).Normalize(actions); e == nil {
		t.Fatal("accepted excessive rules")
	}
}
func FuzzName(f *testing.F) {
	f.Add("https://例子.测试/")
	f.Add("a.test")
	f.Add("x.test#section")
	f.Fuzz(func(t *testing.T, raw string) {
		if name, err := Name(raw); err == nil {
			if got, e := Name(name); e != nil || got != name {
				t.Errorf("not idempotent %q", name)
			}
		}
	})
}
