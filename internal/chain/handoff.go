package chain

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// Only a newly issued credential can be offered. A ticket is a short-lived
// bearer capability, never a persistent subscription. There is no stored URL.
type handoffRecord struct {
	id      string
	key     string
	digest  string
	created int64
	expires int64
	version uint64
}
type handoffSlot struct {
	mu      sync.Mutex
	records map[string]handoffRecord
}

func (s *handoffSlot) expire(now int64, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.records {
		if v.id == id || now < v.created || v.expires <= now {
			delete(s.records, k)
		}
	}
}
func (a *App) offerMobile(c clientInfo, pass string) map[string]any {
	if a.cfg.Role != Hub || !a.cfg.ACME || a.cfg.Web == nil || !a.cfg.Web.Clients || !canonicalToken(pass, 32) {
		return nil
	}
	now := a.now().Unix()
	db := a.store.view()
	stored, ok := db.Clients[c.ID]
	if !ok || !db.webAvailable(a.cfg) || !stored.active(now) || stored.Used >= stored.Limit || !equal(stored.Digest, hash(pass)) {
		return nil
	}
	k := token(32)
	end := min(c.Expires, now+120)
	s := &a.transfers
	s.expire(now, c.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.records) >= 16 {
		return nil
	}
	if s.records == nil {
		s.records = make(map[string]handoffRecord)
	}
	s.records[hash(k)] = handoffRecord{id: c.ID, key: pass, digest: stored.Digest, created: now, expires: end, version: db.Version}
	return map[string]any{"url": a.cfg.Web.Endpoint + "/handoff/" + k + "/Pathloom.conf", "expires": end}
}

func (a *App) redeemMobile(w http.ResponseWriter, r *http.Request) {
	safeHeaders(w.Header())
	unavailable := func() { fail(w, 404, errCatalog) }
	if a.cfg.Role != Hub || !a.cfg.ACME || r.Method != "GET" || r.TLS == nil || r.ContentLength != 0 ||
		!a.allow("mobile:"+peerKey(r), 20, time.Minute) {
		unavailable()
		return
	}
	for _, name := range []string{"Authorization", "Proxy-Authorization", "Cookie", "Origin", "Range", "Sec-Purpose", "Purpose", "If-None-Match", "If-Modified-Since"} {
		if len(r.Header.Values(name)) > 0 {
			unavailable()
			return
		}
	}
	seg := strings.Split(r.URL.Path, "/")
	if len(seg) != 4 || seg[1] != "handoff" || seg[3] != "Pathloom.conf" || !canonicalToken(seg[2], 32) {
		unavailable()
		return
	}
	s := &a.transfers
	key := hash(seg[2])
	s.mu.Lock()
	item, ok := s.records[key]
	if ok {
		delete(s.records, key)
	}
	s.mu.Unlock()
	now := a.now().Unix()
	if !ok || item.created > now || item.expires <= now {
		unavailable()
		return
	}
	d := a.store.view()
	c, ok := d.Clients[item.id]
	if !ok || d.Version != item.version || !d.webAvailable(a.cfg) || !equal(c.Digest, item.digest) || !equal(c.Digest, hash(item.key)) {
		unavailable()
		return
	}
	raw, e := a.profileData(c.clientInfo, item.key, "shadowrocket")
	if e != nil {
		unavailable()
		return
	}
	defer clear(raw)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\"Pathloom.conf\"")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
