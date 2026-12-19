package chain

import (
	"net/http"
	"strings"
	"time"

	"github.com/wxen/pathloom-chain/internal/clientprofile"
)

func (a *App) profileData(c clientInfo, pass, format string) ([]byte, error) {
	if a.cfg.Web == nil || !a.cfg.Web.Clients || !a.cfg.permits(c.Target) || !c.active(a.now().Unix()) || c.Used >= c.Limit {
		return nil, errCredential
	}
	for _, n := range c.Domains {
		if !a.cfg.webName(n) {
			return nil, errDenied
		}
	}
	return clientprofile.Render(clientprofile.Spec{Endpoint: a.cfg.Web.Endpoint, Username: c.ID, Password: pass, Domains: c.Domains, PublicCA: a.cfg.ACME}, format)
}
func (a *App) profileResponse(c clientInfo, pass string) map[string]any {
	result := map[string]any{"client": c}
	if pass == "" {
		return result
	}
	exports := map[string]string{}
	for _, format := range []string{"curl", "mihomo", "shadowrocket"} {
		raw, e := a.profileData(c, pass, format)
		if e == nil {
			exports[format] = string(raw)
			clear(raw)
		}
	}
	result["profiles"] = exports
	return result
}
func (a *App) subscription(w http.ResponseWriter, r *http.Request) {
	// Addresses do not contain bearer credentials. The caller authenticates the
	// update using its own Basic header on a certificate-verified HTTPS request.
	if r.Method != "GET" || a.cfg.Web == nil || !a.cfg.Web.Clients || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" || !a.allow("feed:"+peerKey(r), 30, time.Minute) {
		fail(w, 403, errDenied)
		return
	}
	fields := strings.Split(strings.TrimPrefix(r.URL.Path, "/profiles/"), "/")
	username, password, ok := r.BasicAuth()
	if len(fields) != 2 || !validClientID(fields[0]) || !ok || username != fields[0] || len(r.Header.Values("Authorization")) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="Pathloom client"`)
		fail(w, 401, errCredential)
		return
	}
	p, e := a.identifyClient(username, password)
	if e != nil || p.Paired {
		w.Header().Set("WWW-Authenticate", `Basic realm="Pathloom client"`)
		fail(w, 401, errCredential)
		return
	}
	c, ok := a.store.view().Clients[username]
	if !ok || !equal(c.Digest, p.Digest) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Pathloom client"`)
		fail(w, 401, errCredential)
		return
	}
	format := ""
	switch fields[1] {
	case "curl.conf":
		format = "curl"
	case "mihomo.yaml":
		format = "mihomo"
	case "shadowrocket.conf":
		format = "shadowrocket"
	default:
		fail(w, 404, errCatalog)
		return
	}
	raw, e := a.profileData(c.clientInfo, password, format)
	if e != nil {
		fail(w, 403, errUnsupported)
		return
	}
	defer clear(raw)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="pathloom-`+fields[1]+`"`)
	w.WriteHeader(200)
	_, _ = w.Write(raw)
}
