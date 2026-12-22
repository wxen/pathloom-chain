// Package chain runs two independently configured roles: a local site and a
// service hub. Neither role controls the underlying Ethernet switch.
package chain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wxen/pathloom-chain/internal/policy"
)

const (
	Site    = "site"
	Hub     = "hub"
	MaxBody = 1024 * 1024
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

type Config struct {
	Nodes          *NodeOptions `json:"nodes,omitempty"`
	Upstreams      []Upstream   `json:"upstreams,omitempty"`
	GatewayReport  string       `json:"gatewayReport,omitempty"`
	Web            *WebAccess   `json:"web,omitempty"`
	OptionalChecks []choice     `json:"optionalChecks,omitempty"`
	Role           string       `json:"role"`
	Title          string       `json:"title"`
	Listen         string       `json:"listen"`
	Hosts          []string     `json:"hosts"`
	AllowedLAN     []string     `json:"allowedLAN,omitempty"`
	ACME           bool         `json:"acme,omitempty"`
	RequireOTP     bool         `json:"requireOTP"`
	Sites          []Switch     `json:"sites"`
	Peers          []Peer       `json:"peers,omitempty"`
	Origins        []Origin     `json:"origins"`
	Start          policy.Plan  `json:"initialPlan"`
	Report         string       `json:"report,omitempty"`
}

// Port checks are dated operator observations. They are never authentication factors.
type PortCheck struct {
	Port   int    `json:"port"`
	At     int64  `json:"at"`
	Method string `json:"method"`
	Mbps   int    `json:"mbps"`
	Duplex string `json:"duplex"`
}
type Switch struct {
	Checks  []PortCheck `json:"checks,omitempty"`
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Model   string      `json:"model"`
	Labels  []string    `json:"labels"`
	Enabled []int       `json:"enabled"`
}
type Peer struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	BaseURL string `json:"baseURL"`
}
type Origin struct {
	Domain string `json:"domain"`
	Label  string `json:"label"`
	Group  string `json:"group"`
	URL    string `json:"url"`
}
type Target struct {
	Site string `json:"site"`
	Port int    `json:"port"`
}

func (t Target) key() string { return t.Site + "/" + strconv.Itoa(t.Port) }
func (c *Config) permits(t Target) bool {
	if t.Port < 1 || t.Port > 8 {
		return false
	}
	for _, s := range c.Sites {
		if s.ID == t.Site {
			return slices.Contains(s.Enabled, t.Port)
		}
	}
	return false
}
func (c *Config) scopes() []string {
	var result []string
	for _, s := range c.Sites {
		for _, p := range s.Enabled {
			result = append(result, Target{s.ID, p}.key())
		}
	}
	return result
}
func (c *Config) actions() map[string]bool {
	set := map[string]bool{policy.Direct: true, policy.Deny: true}
	for _, p := range c.Peers {
		set[p.ID] = true
	}
	for _, u := range c.Upstreams {
		set[u.ID] = true
	}
	for _, o := range c.Origins {
		set[o.Group] = true
	}
	return set
}
func (c *Config) peer(id string) (Peer, bool) {
	for _, p := range c.Peers {
		if p.ID == id {
			return p, true
		}
	}
	return Peer{}, false
}
func (c *Config) service(group, domain string) (Origin, bool) {
	for _, o := range c.Origins {
		if o.Group == group && o.Domain == domain {
			return o, true
		}
	}
	return Origin{}, false
}
func (c *Config) hasDomain(domain string) bool {
	if c.webName(domain) {
		return true
	}
	for _, o := range c.Origins {
		if o.Domain == domain {
			return true
		}
	}
	return false
}
func validLabel(s string, max int) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && s == strings.TrimSpace(s) && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
}
func validHost(h string) bool {
	if addr, e := netip.ParseAddr(h); e == nil {
		return addr.Zone() == "" && addr.Is4() && (addr.IsLoopback() || addr.IsPrivate())
	}
	name, e := policy.Name(h)
	return e == nil && name == h
}
func validPeerURL(s string) bool {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.String() != s || !validHost(u.Hostname()) {
		return false
	}
	if u.Port() != "" {
		n, e := strconv.Atoi(u.Port())
		return e == nil && n > 0 && n <= 65535 && strconv.Itoa(n) == u.Port()
	}
	return u.Host == u.Hostname()
}

// Only fixed, operator-owned loopback paths may be served. No user-controlled
// scheme, host, path, query, forwarding headers or outbound redirects.
func validOriginURL(s string) bool {
	if s == "builtin:status" {
		return true
	}
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || u.String() != s || len(s) > 400 {
		return false
	}
	if u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return false
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil || port < 1024 || port > 65535 || net.JoinHostPort(u.Hostname(), strconv.Itoa(port)) != u.Host {
		return false
	}
	if u.Path == "" || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "//") {
		return false
	}
	return regexp.MustCompile(`^/[a-zA-Z0-9_./-]*$`).MatchString(u.Path)
}
func (c *Config) validate() error {
	if c.Nodes != nil && (c.Role != Hub || c.Web == nil || !c.Web.Clients || !c.RequireOTP ||
		!strictPath(c.Nodes.KeyFile) || c.Nodes.DevicePort < 1024 || c.Nodes.DevicePort > 65535 ||
		len(c.Hosts) != 1 || !validPeerURL(c.Web.Endpoint)) {
		return errors.New("node access needs a single-host, OTP-protected web hub, a key file and a separate device port")
	}
	if !c.validOptions() {
		return errors.New("invalid optional checks or report directory")
	}
	if c.Role != Site && c.Role != Hub {
		return errors.New("role must be site or hub")
	}
	if !validLabel(c.Title, 36) || len(c.Sites) < 1 || len(c.Sites) > 50 || len(c.Hosts) < 1 || len(c.Hosts) > 8 || len(c.Peers) > 16 || len(c.Origins) > 128 {
		return errors.New("invalid configuration size or title")
	}
	if c.Role == Site && len(c.Sites) != 1 {
		return errors.New("a site controller manages one switch")
	}
	if c.Role == Hub && (!c.RequireOTP || c.Report != "" || len(c.Peers) != 0 || len(c.AllowedLAN) != 0) {
		return errors.New("hub requires OTP and cannot accept site reports, LAN ranges or peers")
	}
	if c.Report != "" && !filepath.IsAbs(c.Report) {
		return errors.New("report path must be absolute")
	}
	for _, h := range c.Hosts {
		if !validHost(h) {
			return errors.New("invalid host, use an ASCII domain or private IPv4")
		}
	}
	host, port, e := net.SplitHostPort(c.Listen)
	n, numErr := strconv.Atoi(port)
	if e != nil || numErr != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return errors.New("invalid listener")
	}
	if host != "" {
		ip, err := netip.ParseAddr(host)
		if err != nil || ip.Zone() != "" || (!ip.IsLoopback() && !ip.IsPrivate() && !ip.IsUnspecified()) {
			return errors.New("listen on wildcard, private or loopback only")
		}
	}
	if c.ACME {
		if c.Role != Hub || len(c.Hosts) != 1 || port != "443" || host != "" {
			return errors.New("ACME requires one DNS host, hub and :443")
		}
		if _, e := netip.ParseAddr(c.Hosts[0]); e == nil {
			return errors.New("ACME requires a DNS name")
		}
	} else if c.Role == Hub && host != "127.0.0.1" && host != "::1" {
		return errors.New("non-loopback hub requires ACME")
	}
	if c.Role == Site && len(c.AllowedLAN) == 0 && host != "127.0.0.1" && host != "::1" {
		return errors.New("site requires explicit private LAN ranges")
	}
	for _, block := range c.AllowedLAN {
		p, e := netip.ParsePrefix(block)
		if e != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 16 || p.Masked() != p {
			return errors.New("use canonical, private IPv4 /16 or smaller LAN ranges")
		}
	}
	ids := map[string]bool{}
	for _, s := range c.Sites {
		if !idPattern.MatchString(s.ID) || ids[s.ID] || !validLabel(s.Label, 40) || s.Model != "TL-SG108E" || len(s.Labels) != 8 || len(s.Enabled) < 1 {
			return errors.New("invalid switch, duplicate site or missing port list")
		}
		ids[s.ID] = true
		for _, label := range s.Labels {
			if !validLabel(label, 32) {
				return errors.New("invalid port label")
			}
		}
		seen := map[int]bool{}
		for _, p := range s.Enabled {
			if p < 1 || p > 8 || seen[p] {
				return errors.New("invalid or duplicate port")
			}
			seen[p] = true
		}
		for _, check := range s.Checks {
			if !seen[check.Port] || check.At < 946684800 || check.At > time.Now().Unix() ||
				(check.Method != "counters" && check.Method != "cable") ||
				(check.Mbps != 10 && check.Mbps != 100 && check.Mbps != 1000) ||
				(check.Duplex != "full" && check.Duplex != "half") || (check.Mbps == 1000 && check.Duplex != "full") {
				return errors.New("invalid port observation or unauthorized port")
			}
			delete(seen, check.Port)
		}
	}
	peers := map[string]bool{policy.Direct: true, policy.Deny: true, "reject": true}
	for _, p := range c.Peers {
		if !idPattern.MatchString(p.ID) || peers[p.ID] || !validLabel(p.Label, 32) || !validPeerURL(p.BaseURL) {
			return errors.New("invalid or duplicate hub destination")
		}
		peers[p.ID] = true
	}
	seen := map[string]bool{}
	for _, o := range c.Origins {
		key := o.Group + "/" + o.Domain
		name, e := policy.Name(o.Domain)
		if e != nil || name != o.Domain || seen[key] || !validLabel(o.Label, 40) || !idPattern.MatchString(o.Group) || !validOriginURL(o.URL) ||
			(o.Group != policy.Direct && (c.Role == Site || peers[o.Group])) {
			return errors.New("invalid, shadowing or duplicate catalog entry")
		}
		if o.URL != "builtin:status" {
			u, _ := url.Parse(o.URL)
			if u.Port() == port {
				return errors.New("origin cannot target this listener")
			}
		}
		seen[key] = true
	}
	if err := c.validateUpstreams(); err != nil {
		return err
	}
	safe, err := c.Start.Normalize(c.actions())
	if err != nil {
		return err
	}
	c.Start = safe
	return c.validateWeb()
}

func uniqueKeys(d *json.Decoder, depth int) error {
	if depth > 24 {
		return errors.New("JSON nesting limit")
	}
	top, e := d.Token()
	if e != nil {
		return e
	}
	delim, ok := top.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return errors.New("unexpected delimiter")
	}
	keys := map[string]bool{}
	for d.More() {
		if delim == '{' {
			k, e := d.Token()
			if e != nil {
				return e
			}
			key, ok := k.(string)
			key = strings.ToLower(key)
			if !ok || keys[key] {
				return errors.New("duplicate JSON key")
			}
			keys[key] = true
		}
		if e := uniqueKeys(d, depth+1); e != nil {
			return e
		}
	}
	_, e = d.Token()
	return e
}
func decode(data []byte, dst any) error {
	if !utf8.Valid(data) {
		return errors.New("invalid UTF-8")
	}
	tokens := json.NewDecoder(bytes.NewReader(data))
	tokens.UseNumber()
	if e := uniqueKeys(tokens, 0); e != nil {
		return e
	}

	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if e := d.Decode(dst); e != nil {
		return e
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("expected exactly one JSON object")
	}
	return nil
}
func readLimited(file string, limit int64) ([]byte, error) {
	info, e := os.Lstat(file)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("invalid file type or size")
	}
	f, e := os.Open(file)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, errors.New("unable to read bounded file")
	}
	return b, nil
}
func LoadConfig(file string) (Config, error) {
	var c Config
	data, e := readLimited(file, 256<<10)
	if e != nil {
		return c, e
	}
	if e = decode(data, &c); e != nil {
		return c, fmt.Errorf("config: %w", e)
	}
	return c, c.validate()
}
func (c *Config) allowsHost(h string) bool {
	_, p, _ := net.SplitHostPort(c.Listen)
	for _, name := range c.Hosts {
		if strings.EqualFold(h, net.JoinHostPort(name, p)) || (p == "443" && strings.EqualFold(h, name)) {
			return true
		}
	}
	return false
}
func (c *Config) allowsIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	if c.Role == Hub || ip.IsLoopback() {
		return true
	}
	for _, s := range c.AllowedLAN {
		p, _ := netip.ParsePrefix(s)
		if p.Contains(ip.Unmap()) {
			return true
		}
	}
	return false
}
