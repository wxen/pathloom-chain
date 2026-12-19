package chain

import (
	"net"
	"net/http"
)

// A separate Unix listener grants exactly one local application profile.
// It is never dispatched from the TCP management listener. Socket permissions
// must remain private. Do not publish this socket on an unauthenticated LAN.
func (a *App) workloadPrincipal() (webPrincipal, error) {
	if a.cfg.Role != Site || a.cfg.Web == nil || !a.cfg.Web.WorkloadSocket || !a.cfg.Web.Clients {
		return webPrincipal{}, errScope
	}
	d := a.store.view()
	if !d.webAvailable(a.cfg) {
		return webPrincipal{}, errHold
	}
	c, ok := d.Clients[d.Workload]
	if !ok || !a.cfg.permits(c.Target) || !c.active(a.now().Unix()) {
		return webPrincipal{}, errDenied
	}
	if c.Used >= c.Limit {
		return webPrincipal{}, errQuota
	}
	return webPrincipal{ID: c.ID, Target: c.Target, Digest: c.Digest, Workload: true}, nil
}
func (a *App) assignWorkload(version uint64, id string) error {
	if a.cfg.Role != Site || a.cfg.Web == nil || !a.cfg.Web.WorkloadSocket {
		return errScope
	}
	return a.store.commit(version, func(d *database) error {
		now := a.now().Unix()
		if id == "" {
			c, ok := d.Clients[d.Workload]
			if !ok {
				return errInvalid
			}
			d.Workload = ""
			d.audit(now, "client.detach", c.Target.key(), "ok")
			return nil
		}
		if !d.webAvailable(a.cfg) {
			return errHold
		}
		c, ok := d.Clients[id]
		if !ok || !c.active(now) || !a.cfg.permits(c.Target) || c.Limit <= c.Used {
			return errCredential
		}
		d.Workload = id
		d.audit(now, "client.assign", c.Target.key(), "ok")
		return nil
	})
}
func (a *App) workloadHandler(w http.ResponseWriter, r *http.Request) {
	safeHeaders(w.Header())
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || addr.Network() != "unix" || a.cfg.Web == nil || !a.cfg.Web.WorkloadSocket || a.cfg.Role != Site {
		fail(w, 403, errDenied)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/healthz" && r.URL.RawQuery == "" && !r.URL.IsAbs() {
		if _, e := a.workloadPrincipal(); e != nil || !a.leaseState().Ready {
			send(w, 503, map[string]bool{"ok": false})
			return
		}
		send(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.Method != "CONNECT" {
		fail(w, 405, errInvalid)
		return
	}
	a.connect(w, r, true)
}
