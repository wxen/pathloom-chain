// Package policy evaluates ordered rules on logical service names. It never
// performs DNS resolution or opens a network connection.
package policy

import (
	"errors"
	"fmt"
	"golang.org/x/net/idna"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
)

const (
	Direct   = "direct"
	Deny     = "deny"
	MaxRules = 128
)

type Rule struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Action string `json:"action"`
}
type Plan struct {
	Rules   []Rule `json:"rules"`
	Default string `json:"default"`
}
type Match struct {
	Action string `json:"action"`
	// Zero means the explicit default, otherwise the one-based rule number.
	Index int `json:"index"`
}

var ErrName = errors.New("请填写完整域名或不含路径、端口、账户、参数和片段的 HTTP(S) 根地址")

func Name(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 1024 || strings.ContainsAny(s, "\\?#%@*") ||
		strings.IndexFunc(s, func(c rune) bool { return unicode.IsControl(c) || unicode.IsSpace(c) }) >= 0 {
		return "", ErrName
	}
	if strings.Contains(s, "://") {
		u, e := url.Parse(s)
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
			u.Hostname() != u.Host || (u.Path != "" && u.Path != "/") || u.RawPath != "" {
			return "", ErrName
		}
		s = u.Host
	}
	if strings.ContainsAny(s, "/:[]") {
		return "", ErrName
	}
	a, e := idna.Lookup.ToASCII(s)
	if e != nil {
		return "", ErrName
	}
	a = strings.TrimSuffix(strings.ToLower(a), ".")
	if len(a) > 253 || !strings.Contains(a, ".") {
		return "", ErrName
	}
	if _, e := netip.ParseAddr(a); e == nil {
		return "", ErrName
	}
	asciiLabels := strings.Split(a, ".")
	for _, label := range asciiLabels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", ErrName
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", ErrName
			}
		}
	}
	top := asciiLabels[len(asciiLabels)-1]
	if strings.Trim(top, "0123456789") == "" {
		return "", ErrName
	}
	return a, nil
}
func matches(r Rule, name string) bool {
	return name == r.Value || r.Kind == "DOMAIN-SUFFIX" && strings.HasSuffix(name, "."+r.Value)
}

// Normalize rejects shadowed rules, preventing the visual editor from implying
// that a later exception can override a broader rule above it.
func (p Plan) Normalize(allowed map[string]bool) (Plan, error) {
	if p.Default == "" || !allowed[p.Default] {
		return Plan{}, errors.New("请选择一个可用的默认动作")
	}
	if len(p.Rules) > MaxRules {
		return Plan{}, fmt.Errorf("每份策略最多 %d 条规则", MaxRules)
	}
	out := Plan{Rules: []Rule{}, Default: p.Default}
	for i, r := range p.Rules {
		if r.Kind != "DOMAIN" && r.Kind != "DOMAIN-SUFFIX" {
			return Plan{}, fmt.Errorf("第 %d 条的匹配类型不受支持", i+1)
		}
		if !allowed[r.Action] || r.Action == "" {
			return Plan{}, fmt.Errorf("第 %d 条的目标未获授权", i+1)
		}
		name, err := Name(r.Value)
		if err != nil {
			return Plan{}, fmt.Errorf("第 %d 条规则 · %w", i+1, err)
		}
		r.Value = name
		for j, prev := range out.Rules {
			if matches(prev, name) && (r.Kind == "DOMAIN" || prev.Kind == "DOMAIN-SUFFIX") {
				return Plan{}, fmt.Errorf("第 %d 条已被第 %d 条覆盖，请把例外移到前面或删除重复规则", i+1, j+1)
			}
		}
		out.Rules = append(out.Rules, r)
	}
	return out, nil
}

// Decide requires a normalized plan. Invalid inputs always return deny.
func (p Plan) Decide(name string) Match {
	n, err := Name(name)
	if err != nil || p.Default == "" {
		return Match{Action: Deny}
	}
	for i, r := range p.Rules {
		if matches(r, n) {
			if r.Action == "" {
				return Match{Action: Deny}
			}
			return Match{Action: r.Action, Index: i + 1}
		}
	}
	return Match{Action: p.Default}
}

// Parse handles the declarative DOMAIN, DOMAIN-SUFFIX and MATCH subset only.
// All unsupported lines fail the entire import. No scripts or remote includes.
func Parse(source string, actions map[string]bool) (Plan, error) {
	if len(source) > 32768 {
		return Plan{}, errors.New("规则文本超过 32 KiB")
	}
	p := Plan{Rules: []Rule{}}
	for i, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if p.Default != "" {
			return Plan{}, fmt.Errorf("第 %d 行位于 MATCH 之后", i+1)
		}
		parts := strings.Split(line, ",")
		for j := range parts {
			parts[j] = strings.TrimSpace(parts[j])
		}
		kind := strings.ToUpper(parts[0])
		a := parts[len(parts)-1]
		switch strings.ToUpper(a) {
		case "DIRECT":
			a = Direct
		case "REJECT", "DENY":
			a = Deny
		}
		switch {
		case kind == "MATCH" && len(parts) == 2 && a != "":
			p.Default = a
		case (kind == "DOMAIN" || kind == "DOMAIN-SUFFIX") && len(parts) == 3:
			p.Rules = append(p.Rules, Rule{Kind: kind, Value: parts[1], Action: a})
		default:
			return Plan{}, fmt.Errorf("第 %d 行格式错误或类型不支持", i+1)
		}
	}
	if p.Default == "" {
		return Plan{}, errors.New("请用 MATCH 明确指定默认动作")
	}
	return p.Normalize(actions)
}
