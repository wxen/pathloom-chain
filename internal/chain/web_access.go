package chain

import (
	"errors"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
)

// HTTP CONNECT is opt-in. The operator's exact allowlist is an upper bound.
// A policy or a client grant alone cannot turn a new name into a destination.
type WebAccess struct {
	WorkloadSocket bool     `json:"workloadSocket,omitempty"`
	Domains        []string `json:"domains"`
	Clients        bool     `json:"clients"`
	Endpoint       string   `json:"endpoint"`
	Readiness      string   `json:"readiness,omitempty"`
}

var errHold = errors.New("接入状态未通过核对，受管外联已暂停")
var errUnsupported = errors.New("当前端点不支持这种客户端格式，请核对证书与客户端要求")

func (c *Config) webName(name string) bool {
	return c.Web != nil && slices.Contains(c.Web.Domains, name)
}
func (c *Config) validateWeb() error {
	if c.Web == nil {
		return nil
	}
	cfg := c.Web
	if cfg.WorkloadSocket && (!cfg.Clients || c.Role != Site) {
		return errors.New("workload socket requires a site and issued client profiles")
	}
	if len(cfg.Domains) == 0 || len(cfg.Domains) > 64 || !validPeerURL(cfg.Endpoint) {
		return errors.New("web access needs an HTTPS endpoint and 1–64 exact authorized destinations")
	}
	endpoint, _ := url.Parse(cfg.Endpoint)
	if !c.allowsHost(endpoint.Host) {
		return errors.New("web endpoint must be covered by this controller")
	}
	if cfg.Readiness != "" && (c.Role != Site || !filepath.IsAbs(cfg.Readiness) || filepath.Clean(cfg.Readiness) != cfg.Readiness) {
		return errors.New("invalid local readiness source")
	}
	for i, d := range cfg.Domains {
		name, e := policy.Name(d)
		if e != nil || name != d || slices.Contains(cfg.Domains[:i], d) || slices.Contains(c.Hosts, d) || len(d) > 200 {
			return errors.New("invalid, duplicate or self-referential web destination")
		}
		for _, blocked := range []string{"local", "localhost", "localdomain", "internal", "test", "invalid", "onion", "alt", "arpa", "example"} {
			if strings.HasSuffix(d, "."+blocked) {
				return errors.New("reserved name cannot be used as Internet destination")
			}
		}
		for _, origin := range c.Origins {
			if origin.Domain == d {
				return errors.New("web and local service names must not overlap")
			}
		}
		for _, peer := range c.Peers {
			u, _ := url.Parse(peer.BaseURL)
			if u != nil && u.Hostname() == d {
				return errors.New("peer cannot be a web destination")
			}
		}
	}
	return nil
}

type clientInfo struct {
	Pins    map[string]string `json:"pins,omitempty"`
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Target  Target            `json:"target"`
	Domains []string          `json:"domains"`
	Created int64             `json:"created"`
	Expires int64             `json:"expires"`
	Revoked int64             `json:"revoked"`
	Limit   int64             `json:"limit"`
	Used    int64             `json:"used"`
}
type webClient struct {
	clientInfo
	Digest string `json:"digest"`
}
type clientChange struct {
	MobileHandoff bool              `json:"mobileHandoff,omitempty"`
	Pins          map[string]string `json:"pins,omitempty"`
	Version       uint64            `json:"version"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Target        Target            `json:"target"`
	Days          int               `json:"days"`
	Limit         int64             `json:"limit"`
	Domains       []string          `json:"domains"`
}

func validClientID(id string) bool {
	return strings.HasPrefix(id, "client-") && canonicalToken(strings.TrimPrefix(id, "client-"), 12)
}
func (c clientInfo) active(now int64) bool {
	return c.Created <= now && c.Expires > now && c.Revoked == 0
}

// A pin is an explicit choice by the administrator, never a fallback.
// A blocked port policy always wins, and a stale pin is never silently cleared.
func (c clientInfo) validPins(config Config, db *database, original map[string]string) bool {
	if len(c.Pins) == 0 {
		return true
	}
	if config.Role != Hub || len(c.Pins) > len(c.Domains) {
		return false
	}
	for name, id := range c.Pins {
		if !slices.Contains(c.Domains, name) || id == "" {
			return false
		}
		if id == policy.Direct {
			continue
		}
		// Older records can outlive a retired upstream. A revoked digest
		// cannot be restored by editing or reusing the grant.
		if c.Revoked != 0 && idPattern.MatchString(id) && id != policy.Deny && id != "reject" {
			continue
		}
		u, ok := config.upstream(id)
		if !ok || db != nil && original[name] != id && !u.allowed(db, name) {
			return false
		}
	}
	return true
}
func (c webClient) validate(config Config) bool {
	if !c.clientInfo.validPins(config, nil, nil) {
		return false
	}
	if !validClientID(c.ID) || !config.permits(c.Target) || !validLabel(c.Name, 40) || c.Created <= 0 || c.Created >= c.Expires || c.Expires > 1<<40 || c.Used < 0 || c.Limit < 1 || c.Limit > 1<<40 || c.Used > c.Limit {
		return false
	}
	if (c.Revoked != 0 && (c.Digest != "" || c.Revoked < c.Created)) || (c.Revoked == 0 && !canonicalToken(c.Digest, 32)) {
		return false
	}
	if len(c.Domains) == 0 || len(c.Domains) > 64 {
		return false
	}
	for i, d := range c.Domains {
		n, e := policy.Name(d)
		if e != nil || n != d || slices.Contains(c.Domains[:i], d) {
			return false
		}
	}
	return true
}
func (a *App) manageClient(r clientChange, mode string) (clientInfo, string, error) {
	if a.cfg.Web == nil || !a.cfg.Web.Clients {
		return clientInfo{}, "", errScope
	}
	var out clientInfo
	var pass string
	e := a.store.commit(r.Version, func(d *database) error {
		now := a.now().Unix()
		if mode != "revoke" && !d.webAvailable(a.cfg) {
			return errHold
		}
		if d.Clients == nil {
			d.Clients = map[string]webClient{}
		}
		c, ok := d.Clients[r.ID]
		if r.ID != "" && (!ok || !a.cfg.permits(c.Target) || c.Revoked != 0 || (mode != "revoke" && now < c.Created)) {
			return errCredential
		}
		switch mode {
		case "revoke":
			if !ok {
				return errCredential
			}
			c.Revoked = max(now, c.Created)
			c.Pins = nil
			if d.Workload == c.ID {
				d.Workload = ""
			}
			c.Digest = ""
		case "rotate":
			if !ok || !c.active(now) || c.Used >= c.Limit {
				return errCredential
			}
			pass = token(32)
			c.Digest = hash(pass)
		case "save":
			if !a.cfg.permits(r.Target) {
				return errScope
			}
			if !validLabel(r.Name, 40) || r.Limit < 1 || r.Limit > 1<<40 || r.Days < 1 || r.Days > 365 || len(r.Domains) < 1 || len(r.Domains) > 64 {
				return errInvalid
			}
			for i, domain := range r.Domains {
				if !a.cfg.webName(domain) || slices.Contains(r.Domains[:i], domain) {
					return errCatalog
				}
			}
			if r.ID == "" {
				for id, old := range d.Clients {
					if old.Revoked > 0 || old.Expires <= now {
						if id == d.Workload {
							d.Workload = ""
						}
						delete(d.Clients, id)
					}
				}
				if len(d.Clients) >= maxGrants {
					return errors.New("客户端授权数量已达上限")
				}
				c.ID = "client-" + token(12)
				c.Target = r.Target
				c.Created = now
				pass = token(32)
				c.Digest = hash(pass)
			} else if c.Target != r.Target || !c.active(now) || r.Limit < c.Used {
				return errCredential
			}
			previousPins := c.Pins
			if r.Pins != nil {
				c.Pins = maps.Clone(r.Pins)
			}
			c.Name = r.Name
			c.Domains = slices.Clone(r.Domains)
			if !c.clientInfo.validPins(a.cfg, d, previousPins) {
				return errDenied
			}
			c.Limit = r.Limit
			c.Expires = now + int64(r.Days)*86400
		default:
			return errInvalid
		}
		if !c.validate(a.cfg) {
			return errInvalid
		}
		if pass != "" {
			if _, e := a.profileData(c.clientInfo, pass, "curl"); e != nil {
				return errUnsupported
			}
		}
		out = c.clientInfo
		d.Clients[c.ID] = c
		d.audit(now, "client."+mode, c.Target.key(), "ok")
		return nil
	})
	if e != nil {
		return clientInfo{}, "", e
	}
	return out, pass, nil
}
func (a *App) webView(d *database) any {
	if a.cfg.Web == nil {
		return nil
	}
	clients := []clientInfo{}
	for _, c := range d.Clients {
		clients = append(clients, c.clientInfo)
	}
	slices.SortFunc(clients, func(a, b clientInfo) int {
		if a.Created == b.Created {
			return strings.Compare(a.ID, b.ID)
		}
		if a.Created > b.Created {
			return -1
		}
		return 1
	})
	return map[string]any{"frozen": !d.webAvailable(a.cfg), "workloadSocket": a.cfg.Web.WorkloadSocket, "workload": d.Workload, "domains": a.cfg.Web.Domains, "allowClients": a.cfg.Web.Clients, "endpoint": a.cfg.Web.Endpoint, "publicCA": a.cfg.ACME, "clients": clients, "lease": a.networkLease(d), "activity": a.streams.view()}
}

// A profile and a paired site have disjoint identifiers and credentials.
// A paired credential is accepted by its hub only. It is never a portal key.
type webPrincipal struct {
	Workload bool
	ID       string
	Digest   string
	Target   Target
	Paired   bool
}

func (a *App) identifyClient(id, pass string) (webPrincipal, error) {
	if a.cfg.Web == nil || !canonicalToken(pass, 32) {
		return webPrincipal{}, errCredential
	}
	d := a.store.view()
	if !d.webAvailable(a.cfg) {
		return webPrincipal{}, errHold
	}
	if validClientID(id) && a.cfg.Web.Clients {
		c, ok := d.Clients[id]
		if !ok || !c.active(a.now().Unix()) || !a.cfg.permits(c.Target) || !equal(c.Digest, hash(pass)) {
			return webPrincipal{}, errCredential
		}
		return webPrincipal{ID: id, Digest: c.Digest, Target: c.Target}, nil
	}
	if a.cfg.Role == Hub && canonicalToken(id, 12) {
		g, ok := d.Grants[id]
		if !ok || !a.cfg.permits(g.Target) || ensureBound(g, g.Target, id+"."+pass, a.now()) != nil {
			return webPrincipal{}, errCredential
		}
		return webPrincipal{ID: id, Digest: g.TokenHash, Target: g.Target, Paired: true}, nil
	}
	return webPrincipal{}, errCredential
}
func (a *App) authorizeWeb(d *database, p webPrincipal, host string, now time.Time) (string, error) {
	if !d.webAvailable(a.cfg) {
		return "", errHold
	}
	if p.Workload && (d.Workload != p.ID || a.cfg.Web == nil || !a.cfg.Web.WorkloadSocket) {
		return "", errDenied
	}
	if !a.cfg.webName(host) || !a.cfg.permits(p.Target) {
		return "", errDenied
	}
	timestamp := now.Unix()
	if p.Paired {
		g, ok := d.Grants[p.ID]
		if a.cfg.Role != Hub || !ok || g.Target != p.Target || !equal(g.TokenHash, p.Digest) || !g.active(timestamp) {
			return "", errCredential
		}
		if g.Used >= g.Limit {
			return "", errQuota
		}
		if !slices.Contains(g.Domains, host) {
			return "", errDenied
		}
	} else {
		c, ok := d.Clients[p.ID]
		if !a.cfg.Web.Clients || !ok || c.Target != p.Target || !equal(c.Digest, p.Digest) || !c.active(timestamp) {
			return "", errCredential
		}
		if c.Used >= c.Limit {
			return "", errQuota
		}
		if !slices.Contains(c.Domains, host) {
			return "", errDenied
		}
	}
	action := d.Plans[p.Target.key()].Decide(host).Action
	if action == policy.Deny {
		return "", errDenied
	}
	if !p.Paired && a.cfg.Role == Hub {
		if pinned, chosen := d.Clients[p.ID].Pins[host]; chosen {
			action = pinned
		}
	}
	if action == policy.Direct {
		return action, nil
	}
	if a.cfg.Role == Hub {
		u, ok := a.cfg.upstream(action)
		if !ok || !u.allowed(d, host) {
			return "", errDenied
		}
		return action, nil
	}
	peer, ok := a.cfg.peer(action)
	b, bound := d.Bindings[bindKey(p.Target, action)]
	if !ok || !bound || b.Suspended || b.Target != p.Target || b.Address != peer.BaseURL {
		return "", errUnpaired
	}
	if !b.Grant.active(timestamp) || b.Grant.Used >= b.Grant.Limit || !slices.Contains(b.Grant.Domains, host) {
		return "", errDenied
	}
	return action, nil
}
func allowedDestination(addr netip.Addr) bool {
	// Fixed port, exact host and a public address are all mandatory. Resolve
	// once, validate every answer, then dial a literal to avoid a second lookup.
	ip := addr.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, prefix := range blockedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	if ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	return true
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")
var blockedNetworks = func() []netip.Prefix {
	var list []netip.Prefix
	for _, prefix := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "169.254.0.0/16", "192.0.0.0/24", "192.0.2.0/24", "192.31.196.0/24", "192.52.193.0/24", "192.88.99.0/24", "192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20", "2620:4f:8000::/48"} {
		list = append(list, netip.MustParsePrefix(prefix))
	}
	return list
}()

func webAuthority(authority string) (string, error) {
	host, port, e := net.SplitHostPort(authority)
	if e != nil || port != "443" || net.JoinHostPort(host, port) != authority || strings.ContainsAny(host, "/%?#@:[]") {
		return "", errDenied
	}
	name, e := policy.Name(host)
	if e != nil || !strings.EqualFold(host, name) {
		return "", errDenied
	}
	return name, nil
}
