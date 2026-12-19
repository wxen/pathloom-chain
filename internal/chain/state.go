package chain

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wxen/pathloom-chain/internal/policy"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxEvents = 100
	maxGrants = 200
	maxState  = 32 << 20
)

var (
	errScope      = errors.New("该站点或端口未开放，本次操作没有生效")
	errConflict   = errors.New("配置已更新，请刷新后重试")
	errDenied     = errors.New("策略拒绝了这次请求")
	errCatalog    = errors.New("目标不在已登记的服务目录内")
	errOffline    = errors.New("指定服务不可用，仍保留原出口")
	errCredential = errors.New("授权不可用、已过期或已撤销")
	errQuota      = errors.New("本次响应超过剩余配额")
	errInvalid    = errors.New("输入无效，请检查后重试")
	errSync       = errors.New("文件已替换，但持久化状态待确认，已暂停变更。请检查磁盘后重启")
	errInternal   = errors.New("无法安全保存，变更未提交")
	errUnpaired   = errors.New("当前端口尚未绑定该服务器")
)

func token(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

type record struct {
	At     int64  `json:"at"`
	Action string `json:"action"`
	Scope  string `json:"scope"`
	Result string `json:"result"`
}
type grantInfo struct {
	ID        string   `json:"id"`
	Target    Target   `json:"target"`
	Name      string   `json:"name"`
	Expires   int64    `json:"expires"`
	Limit     int64    `json:"limit"`
	Used      int64    `json:"used"`
	Domains   []string `json:"domains"`
	Created   int64    `json:"created"`
	RedeemBy  int64    `json:"redeemBy"`
	Activated int64    `json:"activated"`
	Revoked   int64    `json:"revoked"`
}

func (g grantInfo) active(now int64) bool {
	return g.valid() && g.Activated > 0 && g.Activated <= now && g.Revoked == 0 && g.Expires > now
}

func canonicalToken(raw string, n int) bool {
	b, e := base64.RawURLEncoding.Strict().DecodeString(raw)
	return e == nil && len(b) == n && base64.RawURLEncoding.EncodeToString(b) == raw
}
func (g grantInfo) valid() bool {
	if !canonicalToken(g.ID, 12) || !validLabel(g.Name, 40) || g.Created <= 0 || g.Created > 1<<40 || g.RedeemBy != g.Created+300 || g.Expires <= g.Created || g.Expires > 1<<40 || g.Used < 0 || g.Used > g.Limit || g.Limit <= 0 || g.Limit > 1<<40 || len(g.Domains) == 0 || len(g.Domains) > 128 {
		return false
	}
	if g.Activated != 0 && (g.Activated < g.Created || g.Activated >= g.RedeemBy || g.Activated >= g.Expires) {
		return false
	}
	if g.Revoked != 0 && (g.Revoked < g.Created || g.Revoked < g.Activated) {
		return false
	}
	if g.Activated == 0 && g.Used != 0 {
		return false
	}
	for i, raw := range g.Domains {
		d, e := policy.Name(raw)
		if e != nil || d != raw || slices.Contains(g.Domains[:i], raw) {
			return false
		}
	}
	return true
}

type grant struct {
	grantInfo
	CodeHash  string `json:"codeHash,omitempty"`
	TokenHash string `json:"tokenHash,omitempty"`
}
type binding struct {
	Target    Target    `json:"target"`
	Server    string    `json:"server"`
	Address   string    `json:"address"`
	Grant     grantInfo `json:"grant"`
	Suspended bool      `json:"suspended,omitempty"`
	Secret    string    `json:"secret"`
}

func bindKey(t Target, id string) string { return t.key() + "/" + id }

type database struct {
	UpstreamApprovals map[string]string      `json:"upstreamApprovals,omitempty"`
	WebScope          string                 `json:"webScope,omitempty"`
	Workload          string                 `json:"workload,omitempty"`
	Clients           map[string]webClient   `json:"clients,omitempty"`
	Schema            int                    `json:"schema"`
	Role              string                 `json:"role"`
	Version           uint64                 `json:"version"`
	Plans             map[string]policy.Plan `json:"plans"`
	Previous          map[string]policy.Plan `json:"previous"`
	Grants            map[string]grant       `json:"grants"`
	Bindings          map[string]binding     `json:"bindings"`
	Events            []record               `json:"events"`
	Catalog           string                 `json:"catalog"`
	OTPTag            string                 `json:"otpTag,omitempty"`
	LastOTP           int64                  `json:"lastOTP"`
}

func catalogIdentity(c Config) string {
	entries := make([]string, 0, len(c.Origins))
	for _, o := range c.Origins {
		entries = append(entries, o.Group+" / "+o.Domain+" / "+o.URL)
	}
	slices.Sort(entries)
	return hash(strings.Join(entries, "\n"))
}

func webIdentity(c Config) string {
	if c.Web == nil {
		return ""
	}
	copy := *c.Web
	copy.Domains = slices.Clone(copy.Domains)
	slices.Sort(copy.Domains)
	raw, _ := json.Marshal(copy)
	return hash(string(raw))
}
func (d *database) webAvailable(c Config) bool {
	return c.Web != nil && d.WebScope != "" && d.WebScope == webIdentity(c)
}
func initial(c Config) *database {
	d := &database{Schema: 1, WebScope: webIdentity(c), Catalog: catalogIdentity(c), Role: c.Role, Version: 1, Plans: map[string]policy.Plan{}, Previous: map[string]policy.Plan{}, Grants: map[string]grant{}, Bindings: map[string]binding{}, Events: []record{}}
	for _, k := range c.scopes() {
		d.Plans[k] = c.Start
	}
	return d
}
func (d *database) audit(now int64, action, scope, result string) {
	d.Events = append([]record{{now, action, scope, result}}, d.Events...)
	if len(d.Events) > maxEvents {
		d.Events = d.Events[:maxEvents]
	}
}
func (d *database) valid(c Config) error {
	if d.Schema != 1 || d.Role != c.Role || d.Version == 0 || d.Plans == nil || d.Previous == nil || d.Grants == nil || d.Bindings == nil || len(d.Events) > maxEvents || len(d.Grants) > maxGrants {
		return errors.New("invalid or incompatible state")
	}
	if d.LastOTP < 0 || d.LastOTP == 0 && d.OTPTag != "" || d.LastOTP > 0 && !canonicalToken(d.OTPTag, 32) {
		return errors.New("invalid OTP history")
	}
	if d.Catalog != catalogIdentity(c) {
		return errors.New("service definitions changed; restore matching configuration or re-provision grants in new state")
	}
	if len(d.UpstreamApprovals) > 16 || (len(d.UpstreamApprovals) > 0 && c.Role != Hub) {
		return errors.New("invalid upstream state")
	}
	for id, approval := range d.UpstreamApprovals {
		if _, ok := c.upstream(id); !ok || !idPattern.MatchString(id) || !canonicalToken(approval, 32) {
			return errors.New("invalid upstream approval")
		}
	}
	if d.WebScope != "" && !canonicalToken(d.WebScope, 32) {
		return errors.New("invalid web scope")
	}
	if d.WebScope == "" && (len(d.Clients) > 0 || d.Workload != "") {
		return errors.New("missing web scope")
	}
	if d.WebScope == "" && c.Web != nil {
		// v0.2 credentials covered only fixed services. Never implicitly import
		// deployed web credentials with missing scope metadata.
		for _, g := range d.Grants {
			for _, name := range g.Domains {
				if c.webName(name) {
					return errors.New("unbound web authorization")
				}
			}
		}
		d.WebScope = webIdentity(c)
	}
	if d.Workload != "" {
		c, ok := d.Clients[d.Workload]
		if !ok || d.Role != Site || c.Revoked != 0 {
			return errors.New("invalid assigned client")
		}
	}
	if len(d.Clients) > maxGrants {
		return errors.New("too many client credentials")
	}
	for id, profile := range d.Clients {
		if d.webAvailable(c) {
			for _, name := range profile.Domains {
				if !c.webName(name) {
					return errCatalog
				}
			}
		}
		if id != profile.ID || !profile.validate(c) {
			return errors.New("invalid client credential")
		}
	}
	active := c.scopes()
	for _, r := range d.Events {
		if !slices.Contains(active, r.Scope) {
			return errScope
		}
		if r.At <= 0 || r.Result != "ok" || !slices.Contains([]string{"policy.save", "policy.restore", "upstream.enable", "upstream.disable", "grant.issue", "grant.update", "grant.revoke", "grant.redeem", "device.pair", "device.refresh", "device.unpair", "service.read", "client.assign", "client.detach", "client.save", "client.rotate", "client.revoke", "web.connect"}, r.Action) {
			return errors.New("invalid audit fields")
		}
	}
	if len(active) != len(d.Plans) {
		return errors.New("port scope differs from provisioned state")
	}
	for _, m := range []map[string]policy.Plan{d.Plans, d.Previous} {
		for k, p := range m {
			if !slices.Contains(active, k) {
				return errScope
			}
			norm, e := p.Normalize(c.actions())
			if e != nil {
				return e
			}
			m[k] = norm
		}
	}
	for id, g := range d.Grants {
		if c.Role != Hub || !c.permits(g.Target) || g.ID != id || !g.valid() {
			return errors.New("invalid grant")
		}
		if g.Revoked != 0 && (g.TokenHash != "" || g.CodeHash != "") {
			return errors.New("revoked grant with active credentials")
		}
		if g.Revoked == 0 {
			if g.Activated > 0 && (!canonicalToken(g.TokenHash, 32) || g.CodeHash != "") || g.Activated == 0 && (!canonicalToken(g.CodeHash, 32) || g.TokenHash != "") {
				return errors.New("invalid credential state")
			}
			for _, domain := range g.Domains {
				if !c.hasDomain(domain) && d.WebScope == webIdentity(c) {
					return errCatalog
				}
			}
		}
	}
	for k, b := range d.Bindings {
		peer, ok := c.peer(b.Server)
		if c.Role != Site || !c.permits(b.Target) || b.Target != b.Grant.Target || !ok || k != bindKey(b.Target, b.Server) || peer.BaseURL != b.Address || !b.Grant.valid() || b.Grant.Activated == 0 || credentialID(b.Secret) != b.Grant.ID || !canonicalToken(strings.TrimPrefix(b.Secret, b.Grant.ID+"."), 32) {
			return errors.New("invalid binding or changed peer address")
		}
	}
	return nil
}

type vault struct {
	mu        sync.RWMutex
	path      string
	db        *database
	lock      *os.File
	uncertain bool
}

func privateDir(dir string) error {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return errors.New("use an absolute private directory")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return errors.New("directory must be private (0700), without symlinks")
	}
	return nil
}
func atomicFile(path string, raw []byte) error {
	dir := filepath.Dir(path)
	f, e := os.CreateTemp(dir, ".pending-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(raw); e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, err := os.Open(dir)
	if err != nil {
		return errSync
	}
	defer d.Close()
	if d.Sync() != nil {
		return errSync
	}
	return nil
}
func encode(d *database) ([]byte, error) {
	raw, e := json.Marshal(d)
	if e != nil || len(raw) > maxState {
		return nil, errInternal
	}
	return raw, nil
}
func openVault(dir string, c Config) (*vault, error) {
	if e := privateDir(dir); e != nil {
		return nil, e
	}
	lock, e := os.OpenFile(filepath.Join(dir, "run.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = unix.Flock(int(lock.Fd()), unix.LOCK_NB|unix.LOCK_EX); e != nil {
		lock.Close()
		return nil, errors.New("state directory already in use")
	}
	v := &vault{path: filepath.Join(dir, "state.json"), lock: lock}
	a, e := readLimited(v.path, maxState)
	if e != nil {
		lock.Close()
		return nil, e
	}
	d := new(database)
	if e = decode(a, d); e != nil {
		lock.Close()
		return nil, errors.New("cannot read state; automatic replacement refused")
	}
	if e = d.valid(c); e != nil {
		lock.Close()
		return nil, e
	}
	v.db = d
	return v, nil
}

// A published database and the slices reachable from it are immutable.
// Before rename, a failure leaves the old snapshot intact. If a post-rename
// sync fails, use the visible snapshot and stop accepting new writes.
func (v *vault) view() *database { v.mu.RLock(); defer v.mu.RUnlock(); return v.db }
func (v *vault) update(fn func(*database) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.uncertain {
		return errSync
	}
	old, e := encode(v.db)
	if e != nil {
		return errInternal
	}
	next := new(database)
	if json.Unmarshal(old, next) != nil {
		return errInternal
	}
	if e = fn(next); e != nil {
		return e
	}
	raw, e := encode(next)
	if e != nil {
		return errInternal
	}
	if bytes.Equal(old, raw) {
		return nil
	}
	if e = atomicFile(v.path, raw); e != nil {
		if errors.Is(e, errSync) {
			v.db = next
			v.uncertain = true
			return errSync
		}
		return errInternal
	}
	v.db = next
	return nil
}
func (v *vault) commit(version uint64, fn func(*database) error) error {
	return v.update(func(d *database) error {
		if version != d.Version {
			return errConflict
		}
		if err := fn(d); err != nil {
			return err
		}
		d.Version++
		return nil
	})
}
func (a *App) targetList(ts []Target) ([]string, error) {
	if len(ts) == 0 || len(ts) > 400 {
		return nil, errScope
	}
	keys := make([]string, 0, len(ts))
	for _, t := range ts {
		if !a.cfg.permits(t) || slices.Contains(keys, t.key()) {
			return nil, errScope
		}
		keys = append(keys, t.key())
	}
	return keys, nil
}
func (a *App) changePlan(version uint64, ts []Target, p policy.Plan, undo bool) error {
	keys, e := a.targetList(ts)
	if e != nil {
		return e
	}
	var next policy.Plan
	if !undo {
		next, e = p.Normalize(a.cfg.actions())
		if e != nil {
			return fmt.Errorf("%w · %s", errInvalid, e)
		}
	}
	return a.store.commit(version, func(d *database) error {
		for _, k := range keys {
			previous := d.Plans[k]
			verb := "policy.save"
			if undo {
				old, ok := d.Previous[k]
				if !ok {
					return errors.New("所选端口中有端口没有可恢复的版本")
				}
				d.Plans[k] = old
				verb = "policy.restore"
			} else {
				d.Plans[k] = next
			}
			d.Previous[k] = previous
			d.audit(a.now().Unix(), verb, k, "ok")
		}
		return nil
	})
}

type grantRequest struct {
	Version uint64   `json:"version"`
	ID      string   `json:"id"`
	Target  Target   `json:"target"`
	Name    string   `json:"name"`
	Days    int      `json:"days"`
	Limit   int64    `json:"limit"`
	Domains []string `json:"domains"`
}

func (a *App) issue(r grantRequest) (grantInfo, string, error) {
	if a.cfg.Role != Hub || !a.cfg.permits(r.Target) {
		return grantInfo{}, "", errScope
	}
	if !validLabel(r.Name, 40) || r.Days < 1 || r.Days > 365 || r.Limit < 1 || r.Limit > 1<<40 || len(r.Domains) == 0 || len(r.Domains) > 128 {
		return grantInfo{}, "", errInvalid
	}
	var domains []string
	for _, name := range r.Domains {
		if !a.cfg.hasDomain(name) || slices.Contains(domains, name) {
			return grantInfo{}, "", errCatalog
		}
		domains = append(domains, name)
	}
	now := a.now().Unix()
	out := grantInfo{}
	code := ""
	e := a.store.commit(r.Version, func(d *database) error {
		if !d.webAvailable(a.cfg) {
			for _, domain := range domains {
				if a.cfg.webName(domain) {
					return errHold
				}
			}
		}
		action := "grant.issue"
		if r.ID != "" {
			g, ok := d.Grants[r.ID]
			if !ok || g.Revoked != 0 || g.Expires <= now || now < g.Created || (g.Activated == 0 && g.RedeemBy <= now) || g.Target != r.Target || g.Used > r.Limit {
				return errCredential
			}
			g.Name = r.Name
			g.Limit = r.Limit
			g.Domains = domains
			g.Expires = now + int64(r.Days)*86400
			d.Grants[r.ID] = g
			out = g.grantInfo
			action = "grant.update"
		} else {
			// Remove expired pairing attempts and long-retired grants before enforcing
			// the cap. The audit trail remains bounded and retains no secret material.
			for id, old := range d.Grants {
				if old.Revoked != 0 || old.Expires <= now || (old.Activated == 0 && old.RedeemBy <= now) {
					delete(d.Grants, id)
				}
			}
			if len(d.Grants) >= maxGrants {
				return errors.New("已达到有效授权数量上限")
			}
			out = grantInfo{ID: token(12), Name: r.Name, Target: r.Target, Created: now, Limit: r.Limit, Expires: now + int64(r.Days)*86400, Domains: domains, RedeemBy: now + 300}
			code = out.ID + "." + token(24)
			d.Grants[out.ID] = grant{grantInfo: out, CodeHash: hash(code)}
		}
		d.audit(now, action, r.Target.key(), "ok")
		return nil
	})
	if e != nil {
		return grantInfo{}, "", e
	}
	return out, code, nil
}
func (a *App) revoke(version uint64, id string) error {
	if a.cfg.Role != Hub {
		return errScope
	}
	return a.store.commit(version, func(d *database) error {
		g, ok := d.Grants[id]
		if !ok || g.Revoked != 0 || !a.cfg.permits(g.Target) {
			return errCredential
		}
		now := a.now().Unix()
		g.Revoked = max(now, g.Created, g.Activated)
		g.CodeHash = ""
		g.TokenHash = ""
		d.Grants[id] = g
		d.audit(now, "grant.revoke", g.Target.key(), "ok")
		return nil
	})
}
func credentialID(value string) string {
	id, secret, ok := strings.Cut(value, ".")
	if !ok || len(id) != 16 || len(secret) < 32 || len(secret) > 64 {
		return ""
	}
	return id
}
func (a *App) redeem(t Target, code string) (grantInfo, string, error) {
	if a.cfg.Role != Hub || !a.cfg.permits(t) {
		return grantInfo{}, "", errCredential
	}
	id := credentialID(code)
	if id == "" {
		return grantInfo{}, "", errCredential
	}
	secret := id + "." + token(32)
	var info grantInfo
	e := a.store.update(func(d *database) error {
		g, ok := d.Grants[id]
		now := a.now().Unix()
		if !ok || !equal(g.CodeHash, hash(code)) || g.Target != t || g.Revoked != 0 || g.Activated != 0 || g.Created > now || g.RedeemBy <= now || g.Expires <= now {
			return errCredential
		}
		g.CodeHash = ""
		g.TokenHash = hash(secret)
		g.Activated = now
		d.Grants[id] = g
		info = g.grantInfo
		d.Version++
		d.audit(now, "grant.redeem", t.key(), "ok")
		return nil
	})
	if e != nil {
		return grantInfo{}, "", e
	}
	return info, secret, nil
}
func ensureBound(g grant, t Target, secret string, now time.Time) error {
	if !g.active(now.Unix()) || g.Target != t || !equal(g.TokenHash, hash(secret)) {
		return errCredential
	}
	return nil
}
