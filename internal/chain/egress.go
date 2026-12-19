package chain

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
	"github.com/wxen/pathloom-chain/internal/upstream"
	"golang.org/x/sys/unix"
)

// Operator-configured, authenticated application targets only. Administrative
// API requests may select a registered ID but can never supply a destination.
type Upstream struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	Provider         string   `json:"provider"`
	Transport        string   `json:"transport"`
	Endpoint         string   `json:"endpoint,omitempty"`
	EndpointFile     string   `json:"endpointFile,omitempty"`
	MetadataAccepted bool     `json:"metadataAccepted,omitempty"`
	Domains          []string `json:"domains"`
	resolved         string
}

func (Upstream) String() string     { return "Upstream{redacted}" }
func (u Upstream) GoString() string { return u.String() }
func (u Upstream) endpoint() string {
	if u.EndpointFile != "" {
		return u.resolved
	}
	return u.Endpoint
}
func (u Upstream) identity() string {
	if u.endpoint() == "" {
		return ""
	}
	names := slices.Clone(u.Domains)
	slices.Sort(names)
	b, _ := json.Marshal([]any{u.ID, u.Provider, u.Transport, u.endpoint(), u.MetadataAccepted, names})
	return hash(string(b))
}
func (u Upstream) enabled(d *database) bool {
	approved := d.UpstreamApprovals[u.ID]
	return approved != "" && equal(u.identity(), approved)
}
func (u Upstream) allowed(d *database, name string) bool {
	return u.enabled(d) && slices.Contains(u.Domains, name)
}

func (c *Config) upstream(id string) (Upstream, bool) {
	if c.Role == Hub {
		for _, u := range c.Upstreams {
			if u.ID == id {
				return u, true
			}
		}
	}
	return Upstream{}, false
}
func (u Upstream) validEndpoint(c Config) bool {
	if u.Transport == "tls" {
		cfg := upstream.Config{Provider: u.Provider, Endpoint: u.endpoint()}
		if cfg.Validate() != nil {
			return false
		}
		host, e := url.Parse(cfg.Endpoint)
		return e == nil && !slices.Contains(c.Hosts, host.Hostname()) && !c.webName(host.Hostname())
	}
	ap, err := netip.ParseAddrPort(u.endpoint())
	return u.Transport == "ip" && u.MetadataAccepted && (u.Provider == upstream.ProxySeller || u.Provider == upstream.Webshare) &&
		err == nil && ap.String() == u.endpoint() && ap.Addr().Is4() && ap.Port() != 0 && upstream.AllowedDestination(ap.Addr()) && !slices.Contains(c.Hosts, ap.Addr().String())
}

func strictPath(path string) bool {
	return len(path) > 1 && len(path) < 360 && filepath.IsAbs(path) && filepath.Clean(path) == path && !strings.ContainsAny(path, "\x00\n\r")
}
func (c *Config) validateUpstreams() error {
	if c.GatewayReport != "" && !strictPath(c.GatewayReport) {
		return errors.New("invalid gateway report path")
	}
	if len(c.Upstreams) == 0 {
		return nil
	}
	if c.Role != Hub || c.Web == nil || len(c.Upstreams) > 16 {
		return errors.New("upstreams require a web-enabled hub")
	}
	used := map[string]bool{policy.Direct: true, policy.Deny: true, "reject": true}
	for _, o := range c.Origins {
		used[o.Group] = true
	}
	for _, u := range c.Upstreams {
		if !idPattern.MatchString(u.ID) || used[u.ID] || !validLabel(u.Label, 32) || (u.Endpoint == "") == (u.EndpointFile == "") ||
			len(u.Domains) == 0 || len(u.Domains) > 64 {
			return errors.New("invalid upstream identity or scope")
		}
		used[u.ID] = true
		if !slices.Contains([]string{upstream.Webshare, upstream.ProxySeller, upstream.Generic}, u.Provider) ||
			(u.Transport != "ip" && u.Transport != "tls") || u.Transport == "ip" && (!u.MetadataAccepted || u.Provider == upstream.Generic) ||
			u.Transport == "tls" && u.MetadataAccepted {
			return errors.New("unsupported upstream or missing explicit consent")
		}
		if u.EndpointFile != "" {
			if !strictPath(u.EndpointFile) || !strings.HasSuffix(u.EndpointFile, ".addr") {
				return errors.New("invalid local endpoint source")
			}
		} else if !u.validEndpoint(*c) {
			return errors.New("invalid upstream transport address")
		}
		for i, n := range u.Domains {
			if !c.webName(n) || slices.Contains(u.Domains[:i], n) {
				return errors.New("upstream target is outside the web catalog")
			}
		}
	}
	return nil
}

// Operator files are provisioned by a different trusted principal or the service
// account. No network, named pipes, symlinks, writable parents or unbounded reads.
func operatorData(path string, limit int64) ([]byte, os.FileInfo, error) {
	if !strictPath(path) {
		return nil, nil, errInvalid
	}
	dir := filepath.Dir(path)
	resolved, e := filepath.EvalSymlinks(dir)
	if e != nil || dir != resolved {
		return nil, nil, errInvalid
	}
	for p := dir; ; p = filepath.Dir(p) {
		f, e := os.Lstat(p)
		if e != nil || !f.IsDir() {
			return nil, nil, errInvalid
		}
		st, ok := f.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 && int(st.Uid) != os.Geteuid() || f.Mode().Perm()&0022 != 0 && !(p != dir && st.Uid == 0 && f.Mode()&os.ModeSticky != 0) {
			return nil, nil, errInvalid
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if e != nil {
		return nil, nil, errInvalid
	}
	f := os.NewFile(uintptr(fd), "operator file")
	defer f.Close()
	meta, e := f.Stat()
	if e != nil || !meta.Mode().IsRegular() || !slices.Contains([]os.FileMode{0600, 0640}, meta.Mode()) || meta.Size() <= 0 || meta.Size() > limit {
		return nil, nil, errInvalid
	}
	st, ok := meta.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink != 1 || st.Uid != 0 && int(st.Uid) != os.Geteuid() {
		return nil, nil, errInvalid
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) != meta.Size() {
		return nil, nil, errInvalid
	}
	return b, meta, nil
}
func (c *Config) loadUpstreams() {
	c.Upstreams = slices.Clone(c.Upstreams)
	for i := range c.Upstreams {
		u := &c.Upstreams[i]
		if u.EndpointFile == "" {
			continue
		}
		u.resolved = ""
		b, _, err := operatorData(u.EndpointFile, 320)
		if err == nil {
			u.resolved = strings.TrimSuffix(string(b), "\n")
			if !u.validEndpoint(*c) {
				u.resolved = ""
			}
		}
	}
}
func startsTLS(h []byte) bool {
	if len(h) < 6 || h[0] != 22 || h[1] != 3 || h[2] < 1 || h[2] > 3 || h[5] != 1 {
		return false
	}
	l := int(h[3])<<8 | int(h[4])
	return l >= 4 && l <= 16384
}

func publicUpstream(ctx context.Context, u Upstream, name string) (net.Conn, error) {
	if !slices.Contains(u.Domains, name) {
		return nil, errDenied
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", name+".")
	if e != nil || len(ips) == 0 || len(ips) > 64 {
		return nil, errOffline
	}
	target, e := selectPublic(ips)
	if e != nil {
		return nil, e
	}
	if u.Transport == "ip" {
		ep, e := netip.ParseAddrPort(u.endpoint())
		if e != nil {
			return nil, errOffline
		}
		return upstream.DialIPAuthorized(ctx, u.Provider, ep, u.MetadataAccepted, target.Unmap())
	}
	if u.Transport != "tls" {
		return nil, errDenied
	}
	return upstream.Dial(ctx, upstream.Config{Provider: u.Provider, Endpoint: u.endpoint()}, upstream.Credentials{}, target.Unmap())
}

type linkCheck struct {
	OK      bool   `json:"ok"`
	Checked int64  `json:"checked"`
	Latency int64  `json:"latencyMs"`
	Result  string `json:"result"`
}
type linkStatus struct {
	mu          sync.Mutex
	active      bool
	recent      map[string]linkCheck
	generations map[string]uint64
}

func (a *App) linkViews(d *database) []map[string]any {
	out := make([]map[string]any, 0, len(a.cfg.Upstreams))
	a.uplinkStatus.mu.Lock()
	defer a.uplinkStatus.mu.Unlock()
	for _, u := range a.cfg.Upstreams {
		check := a.uplinkStatus.recent[u.ID]
		out = append(out, map[string]any{"id": u.ID, "label": u.Label, "provider": u.Provider, "transport": u.Transport, "enabled": u.enabled(d), "domains": u.Domains, "checked": check.Checked, "healthy": check.OK, "configured": u.endpoint() != "", "needsReview": d.UpstreamApprovals[u.ID] != "" && !u.enabled(d)})
	}
	return out
}
func (a *App) setUpstream(version uint64, id string, enabled bool) error {
	u, ok := a.cfg.upstream(id)
	if !ok {
		return errScope
	}
	l := &a.uplinkStatus
	l.mu.Lock()
	defer l.mu.Unlock()
	err := a.store.commit(version, func(d *database) error {
		event := "upstream.disable"
		if enabled {
			if !d.webAvailable(a.cfg) || !u.validEndpoint(a.cfg) || u.identity() == "" {
				return errUnavailableEndpoint
			}
			if d.UpstreamApprovals == nil {
				d.UpstreamApprovals = map[string]string{}
			}
			d.UpstreamApprovals[id] = u.identity()
			event = "upstream.enable"
		} else {
			delete(d.UpstreamApprovals, id)
		}
		for _, scope := range a.cfg.scopes() {
			d.audit(a.now().Unix(), event, scope, "ok")
		}
		return nil
	})
	if err == nil || errors.Is(err, errSync) {
		delete(l.recent, id)
		if l.generations == nil {
			l.generations = make(map[string]uint64)
		}
		l.generations[id]++
	}
	return err
}

var errUnavailableEndpoint = errors.New("出口地址未就绪，请核对登记文件和传输授权")

func (a *App) verifyUpstream(ctx context.Context, id string) (linkCheck, error) {
	u, ok := a.cfg.upstream(id)
	if !ok {
		return linkCheck{}, errScope
	}
	l := &a.uplinkStatus
	l.mu.Lock()
	if !u.enabled(a.store.view()) {
		l.mu.Unlock()
		return linkCheck{Result: "disabled"}, nil
	}
	generation := l.generations[id]
	if l.active {
		l.mu.Unlock()
		return linkCheck{}, errConflict
	}
	l.active = true
	l.mu.Unlock()
	defer func() { l.mu.Lock(); l.active = false; l.mu.Unlock() }()
	start := time.Now()
	limited, stop := context.WithTimeout(ctx, 13*time.Second)
	defer stop()
	var err error
	if a.checkUpstream != nil {
		err = a.checkUpstream(limited, u, a.cfg.Hosts[0])
	} else if !a.cfg.ACME || len(a.cfg.Hosts) != 1 {
		err = upstream.ErrConfig
	} else {
		err = upstream.CheckOwnService(limited, upstream.Config{Provider: u.Provider, Endpoint: u.endpoint()}, u.Transport == "ip", u.MetadataAccepted, a.cfg.Hosts[0])
	}
	r := linkCheck{Checked: a.now().Unix(), Latency: time.Since(start).Milliseconds(), Result: "offline"}
	switch {
	case !u.enabled(a.store.view()):
		r.Result = "disabled"
	case err == nil:
		r.Result = "ok"
		r.OK = true
	case errors.Is(err, upstream.ErrDenied) || errors.Is(err, upstream.ErrAuth) || errors.Is(err, upstream.ErrQuota):
		r.Result = "refused"
	case errors.Is(err, upstream.ErrTarget) || errors.Is(err, upstream.ErrConfig) || errors.Is(err, upstream.ErrTLS) || errors.Is(err, upstream.ErrProtocol):
		r.Result = "unverified"
	}
	// Observations have no effect on saved policy, authorization or routing.
	l.mu.Lock()
	defer l.mu.Unlock()
	// Manual withdrawal and re-approval invalidate any older observation,
	// even when both happen during a single in-flight health check.
	if generation != l.generations[id] {
		return linkCheck{Result: "unverified"}, nil
	}
	if l.recent == nil {
		l.recent = map[string]linkCheck{}
	}
	l.recent[id] = r
	return r, nil
}

type gatewaySnapshot struct {
	Scope    string `json:"scope"`
	State    string `json:"state"`
	Checked  int64  `json:"checked"`
	Sent     int64  `json:"sent"`
	Received int64  `json:"received"`
	Blocked  int64  `json:"blocked"`
	DNS      int64  `json:"dns"`
}

func (a *App) gatewayView() *gatewaySnapshot {
	if a.cfg.GatewayReport == "" {
		return nil
	}
	scope := "workstation"
	if a.cfg.Role == Hub {
		scope = "hub"
	}
	unknown := &gatewaySnapshot{Scope: scope, State: "unknown"}
	raw, meta, err := operatorData(a.cfg.GatewayReport, 512)
	if err != nil {
		return unknown
	}
	var item gatewaySnapshot
	var keys map[string]json.RawMessage
	now := a.now()
	if decode(raw, &item) != nil || json.Unmarshal(raw, &keys) != nil || len(keys) != 7 ||
		item.Scope != scope || !slices.Contains([]string{"ready", "held", "unknown"}, item.State) ||
		item.Checked <= 0 || item.Checked > now.Unix() || now.Unix()-item.Checked >= 15 ||
		now.Sub(meta.ModTime()) >= 15*time.Second || meta.ModTime().After(now.Add(time.Second)) {
		return unknown
	}
	for _, k := range []string{"sent", "received", "dns", "blocked", "checked", "state", "scope"} {
		if v := keys[k]; len(v) == 0 || string(v) == "null" {
			return unknown
		}
	}
	for _, n := range []int64{item.Sent, item.Received, item.Blocked, item.DNS} {
		if n < 0 || n > 1<<53-1 {
			return unknown
		}
	}
	if item.State == "unknown" {
		unknown.Checked = item.Checked
		return unknown
	}
	return &item
}
