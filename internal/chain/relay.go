package chain

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
	"github.com/wxen/pathloom-chain/internal/upstream"
)

type readInput struct {
	Target Target `json:"target"`
	Domain string `json:"domain"`
}
type pairInput struct {
	Version uint64 `json:"version"`
	Target  Target `json:"target"`
	Server  string `json:"server"`
	Code    string `json:"code"`
}
type redeemInput struct {
	Target Target `json:"target"`
	Code   string `json:"code"`
}
type receipt struct {
	Info   grantInfo `json:"info"`
	Secret string    `json:"secret,omitempty"`
	Body   []byte    `json:"body,omitempty"`
}
type delivery struct {
	Match policy.Match
	Body  []byte
}

func outboundClient() *http.Client {
	t := &http.Transport{
		Proxy: nil, DialContext: (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2: true, DisableCompression: true, MaxConnsPerHost: 8,
		MaxIdleConns: 16, IdleConnTimeout: 35 * time.Second, TLSHandshakeTimeout: 5 * time.Second,
		ResponseHeaderTimeout: 7 * time.Second, MaxResponseHeaderBytes: 32 * 1024,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13},
	}
	return &http.Client{Timeout: 12 * time.Second, Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Origin URLs are immutable deployment configuration, never a value from a
// web request. Construct a new request; client headers and cookies stop here.
func (a *App) readOrigin(ctx context.Context, o Origin) ([]byte, error) {
	if o.URL == "builtin:status" {
		return json.Marshal(struct {
			Service string `json:"service"`
			Role    string `json:"role"`
			OK      bool   `json:"ok"`
		}{o.Domain, a.cfg.Role, true})
	}
	if !validOriginURL(o.URL) {
		return nil, errCatalog
	}
	r, e := http.NewRequestWithContext(ctx, http.MethodGet, o.URL, nil)
	if e != nil {
		return nil, errOffline
	}
	r.Header.Set("User-Agent", upstream.BrowserUserAgent)
	resp, e := a.client.Do(r)
	if e != nil {
		return nil, errOffline
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > MaxBody || resp.Header.Get("Content-Encoding") != "" {
		return nil, errOffline
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if e != nil || len(b) > MaxBody {
		return nil, errOffline
	}
	return b, nil
}
func (a *App) rpc(ctx context.Context, p Peer, path, secret string, input any) (receipt, error) {
	var out receipt
	if !validPeerURL(p.BaseURL) {
		return out, errOffline
	}
	b, e := json.Marshal(input)
	if e != nil {
		return out, errInvalid
	}
	r, e := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+path, bytes.NewReader(b))
	if e != nil {
		return out, errOffline
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", upstream.BrowserUserAgent)
	if secret != "" {
		r.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, e := a.client.Do(r)
	if e != nil {
		return out, errOffline
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return out, errCredential
	case http.StatusForbidden:
		return out, errDenied
	case http.StatusNotFound:
		return out, errCatalog
	case http.StatusTooManyRequests:
		return out, errQuota
	default:
		return out, errOffline
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, 2*MaxBody+1))
	if e != nil || len(raw) > 2*MaxBody || decode(raw, &out) != nil || len(out.Body) > MaxBody {
		return receipt{}, errOffline
	}
	return out, nil
}
func (a *App) pair(ctx context.Context, in pairInput) error {
	if a.cfg.Role != Site || !a.cfg.permits(in.Target) {
		return errScope
	}
	p, ok := a.cfg.peer(in.Server)
	if !ok || credentialID(in.Code) == "" {
		return errInvalid
	}
	k := bindKey(in.Target, p.ID)
	a.pairMu.Lock()
	defer a.pairMu.Unlock()
	d := a.store.view()
	if d.Version != in.Version {
		return errConflict
	}
	if _, ok := d.Bindings[k]; ok {
		return errors.New("该端口已绑定，请先撤销服务器端旧授权并解除本地绑定")
	}
	res, e := a.rpc(ctx, p, "/link/redeem", "", redeemInput{in.Target, in.Code})
	if e != nil {
		return e
	}
	if res.Info.Target != in.Target || !res.Info.active(a.now().Unix()+15) || res.Info.ID != credentialID(in.Code) || credentialID(res.Secret) != res.Info.ID || len(res.Secret) != 60 {
		return errCredential
	}
	// If the local commit fails after redemption, the remote secret is not
	// retried or exposed to the browser. Revoke that grant at the hub.
	e = a.store.commit(in.Version, func(d *database) error {
		d.Bindings[k] = binding{Target: in.Target, Server: p.ID, Address: p.BaseURL, Grant: res.Info, Secret: res.Secret}
		d.audit(a.now().Unix(), "device.pair", in.Target.key(), "ok")
		return nil
	})
	if e != nil {
		return errors.New("远端已使用配对码，本地未保存。请在服务器撤销这份授权后重试")
	}
	return nil
}
func (a *App) unpair(in pairInput) error {
	if a.cfg.Role != Site || !a.cfg.permits(in.Target) {
		return errScope
	}
	k := bindKey(in.Target, in.Server)
	return a.store.commit(in.Version, func(d *database) error {
		if _, ok := d.Bindings[k]; !ok {
			return errUnpaired
		}
		delete(d.Bindings, k)
		d.audit(a.now().Unix(), "device.unpair", in.Target.key(), "ok")
		return nil
	})
}

func (a *App) authorize(d *database, in readInput, secret string) (grant, Origin, error) {
	if a.cfg.Role != Hub || !a.cfg.permits(in.Target) {
		return grant{}, Origin{}, errCredential
	}
	g, ok := d.Grants[credentialID(secret)]
	if !ok || ensureBound(g, in.Target, secret, a.now()) != nil {
		return grant{}, Origin{}, errCredential
	}
	if g.Used >= g.Limit {
		return grant{}, Origin{}, errQuota
	}
	if !slices.Contains(g.Domains, in.Domain) {
		return grant{}, Origin{}, errDenied
	}
	action := d.Plans[g.Target.key()].Decide(in.Domain).Action
	if action == policy.Deny {
		return grant{}, Origin{}, errDenied
	}
	o, ok := a.cfg.service(action, in.Domain)
	if !ok {
		return grant{}, Origin{}, errCatalog
	}
	return g, o, nil
}
func (a *App) serveGrant(ctx context.Context, in readInput, secret string) (receipt, error) {
	d := a.store.view()
	_, o, e := a.authorize(d, in, secret)
	if e != nil {
		return receipt{}, e
	}
	body, e := a.readOrigin(ctx, o)
	if e != nil {
		return receipt{}, e
	}
	var item grantInfo
	// Recheck after the origin read. Do not release a response if the grant
	// changed or the policy, expiry, quota or revocation state no longer permits it.
	e = a.store.update(func(current *database) error {
		if ctx.Err() != nil {
			return errOffline
		}
		g, selected, e := a.authorize(current, in, secret)
		if e != nil {
			return e
		}
		if selected != o || d.Version != current.Version {
			return errDenied
		}
		if g.Limit-g.Used < int64(len(body)) {
			return errQuota
		}
		g.Used += int64(len(body))
		current.Grants[g.ID] = g
		item = g.grantInfo
		current.audit(a.now().Unix(), "service.read", in.Target.key(), "ok")
		return nil
	})
	if e != nil {
		return receipt{}, e
	}
	return receipt{Info: item, Body: body}, nil
}

func (a *App) read(ctx context.Context, in readInput) (delivery, error) {
	if a.cfg.Role != Site || !a.cfg.permits(in.Target) {
		return delivery{}, errScope
	}
	name, e := policy.Name(in.Domain)
	if e != nil {
		return delivery{}, errInvalid
	}
	in.Domain = name
	if a.cfg.webName(name) {
		return delivery{}, errCatalog
	}
	d := a.store.view()
	m := d.Plans[in.Target.key()].Decide(name)
	if m.Action == policy.Deny {
		return delivery{}, errDenied
	}
	var body []byte
	var remote receipt
	k := bindKey(in.Target, m.Action)
	if m.Action == policy.Direct {
		o, ok := a.cfg.service(policy.Direct, name)
		if !ok {
			return delivery{}, errCatalog
		}
		body, e = a.readOrigin(ctx, o)
	} else {
		if !a.networkLease(d).Ready {
			return delivery{}, errHold
		}
		b, bound := d.Bindings[k]
		p, ok := a.cfg.peer(m.Action)
		if !bound || !ok || p.BaseURL != b.Address || b.Target != in.Target {
			return delivery{}, errUnpaired
		}
		if b.Suspended || !b.Grant.active(a.now().Unix()) {
			return delivery{}, errCredential
		}
		if b.Grant.Used >= b.Grant.Limit {
			return delivery{}, errQuota
		}
		if !slices.Contains(b.Grant.Domains, name) {
			return delivery{}, errCatalog
		}
		remote, e = a.rpc(ctx, p, "/link/read", b.Secret, in)
		if errors.Is(e, errCredential) {
			if writeErr := a.suspend(k, b.Secret); writeErr != nil {
				return delivery{}, writeErr
			}
		}
		if e == nil && (remote.Info.Target != in.Target || remote.Info.ID != b.Grant.ID || remote.Secret != "" || !remote.Info.active(a.now().Unix()) || !slices.Contains(remote.Info.Domains, name) || remote.Info.Used < b.Grant.Used+int64(len(remote.Body))) {
			return delivery{}, errCredential
		}
		body = remote.Body
	}
	if e != nil {
		return delivery{}, e
	} // no retry, no alternative node, no direct path
	e = a.store.update(func(current *database) error {
		if current.Version != d.Version {
			return errDenied
		}
		if m.Action != policy.Direct {
			if !a.networkLease(current).Ready {
				return errHold
			}
			b, ok := current.Bindings[k]
			if !ok || b.Secret != d.Bindings[k].Secret {
				return errCredential
			}
			if !remote.Info.active(a.now().Unix()) {
				return errCredential
			}
			if b.Grant.Used <= remote.Info.Used {
				b.Grant = remote.Info
				current.Bindings[k] = b
			}
		}
		current.audit(a.now().Unix(), "service.read", in.Target.key(), "ok")
		return nil
	})
	if e != nil {
		return delivery{}, e
	}
	return delivery{Match: m, Body: body}, nil
}

func (a *App) suspend(k, secret string) error {
	return a.store.update(func(d *database) error {
		b, ok := d.Bindings[k]
		if !ok || b.Secret != secret || b.Suspended {
			return nil
		}
		b.Suspended = true
		d.Bindings[k] = b
		d.Version++
		return nil
	})
}

// Refresh only sends a device credential and its bound scope. It never sends
// the name of a requested service, and does not consume a service allowance.
func (a *App) refresh(ctx context.Context, in pairInput) error {
	if a.cfg.Role != Site || !a.cfg.permits(in.Target) {
		return errScope
	}
	d := a.store.view()
	if d.Version != in.Version {
		return errConflict
	}
	k := bindKey(in.Target, in.Server)
	p, ok := a.cfg.peer(in.Server)
	b, exists := d.Bindings[k]
	if !ok || !exists || b.Address != p.BaseURL {
		return errUnpaired
	}
	result, e := a.rpc(ctx, p, "/link/status", b.Secret, map[string]Target{"target": in.Target})
	if errors.Is(e, errCredential) {
		if w := a.suspend(k, b.Secret); w != nil {
			return w
		}
	}
	if e != nil {
		return e
	}
	item := result.Info
	if item.ID != b.Grant.ID || item.Target != in.Target || !item.active(a.now().Unix()) || result.Secret != "" || len(result.Body) != 0 {
		return errCredential
	}
	return a.store.commit(in.Version, func(d *database) error {
		link, ok := d.Bindings[k]
		if !ok || link.Secret != b.Secret || item.Used < link.Grant.Used {
			return errConflict
		}
		link.Suspended = false
		link.Grant = item
		d.Bindings[k] = link
		d.audit(a.now().Unix(), "device.refresh", in.Target.key(), "ok")
		return nil
	})
}
