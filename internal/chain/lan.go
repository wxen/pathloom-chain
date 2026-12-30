package chain

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wxen/pathloom-chain/lanlink"
)

// Registrations and their digests are the only persistent hub-side data.
// A gateway holds its own bearer credential and initiates outbound HTTPS.
// The rendezvous is deliberately unbuffered. There is no deferred execution.
type lanRegistration struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Write  bool   `json:"write"`
}
type lanBridge struct{ sites map[string]*lanSeat }
type lanSeat struct {
	lanRegistration
	mu       sync.Mutex
	seen     time.Time
	writable bool
	waiting  bool
	active   *lanOperation
	ready    chan *lanOperation
}
type lanOperation struct {
	task      lanlink.Task
	ctx       context.Context
	delivered bool
	replied   bool
	answer    chan lanlink.Result
}
type lanStatus struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Online   bool   `json:"online"`
	CanWrite bool   `json:"canWrite"`
}

func (a *App) initLAN(dir string) error {
	name := filepath.Join(dir, "lan.v1.json")
	info, e := os.Lstat(name)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil || !info.Mode().IsRegular() || !privateOwner(info, 0600) || a.cfg.Role != Hub || a.nodes == nil || !a.cfg.RequireOTP {
		return errInvalid
	}
	b, e := readLimited(name, 8192)
	var c struct {
		Schema int               `json:"schema"`
		Sites  []lanRegistration `json:"sites"`
	}
	if e != nil || decode(b, &c) != nil || c.Schema != 1 || len(c.Sites) == 0 || len(c.Sites) > 16 {
		return errInvalid
	}
	m := map[string]*lanSeat{}
	seen := map[string]bool{}
	for _, s := range c.Sites {
		if !lanlink.ID(s.ID) || m[s.ID] != nil || !validLabel(s.Name, 60) || !lanlink.Marker(s.Digest) || seen[s.Digest] {
			return errInvalid
		}
		m[s.ID] = &lanSeat{lanRegistration: s, ready: make(chan *lanOperation)}
		seen[s.Digest] = true
	}
	a.lan = &lanBridge{sites: m}
	return nil
}
func (a *App) lanAvailable() bool {
	return a.lan != nil && a.cfg.Role == Hub && a.nodes != nil && a.cfg.RequireOTP
}
func (h *lanSeat) status(now time.Time) lanStatus {
	h.mu.Lock()
	defer h.mu.Unlock()
	online := !h.seen.IsZero() && !h.seen.After(now) && now.Sub(h.seen) < 25*time.Second
	return lanStatus{h.ID, h.Name, online, online && h.Write && h.writable}
}
func (a *App) lanPage(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	if path != "/lan" && path != "/lan.js" && path != "/lan.css" {
		return false
	}
	if !a.lanAvailable() {
		fail(w, 404, errCatalog)
		return true
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		fail(w, 405, errInvalid)
		return true
	}
	if path == "/lan" {
		s, ok := a.authenticate(r)
		if !ok || s.Subject != ownerID {
			http.Redirect(w, r, "/nodes", http.StatusSeeOther)
			return true
		}
	}
	name := map[string]string{"/lan": "lan.html", "/lan.js": "lan.js", "/lan.css": "lan.css"}[path]
	data, e := assets.ReadFile("ui/" + name)
	if e != nil {
		fail(w, 404, errCatalog)
		return true
	}
	w.Header().Set("Content-Type", map[string]string{"/lan": "text/html; charset=utf-8", "/lan.js": "text/javascript; charset=utf-8", "/lan.css": "text/css; charset=utf-8"}[path])
	w.WriteHeader(http.StatusOK)
	if r.Method == "GET" {
		_, _ = w.Write(data)
	}
	return true
}

func (a *App) lanAPI(w http.ResponseWriter, r *http.Request, s session) {
	if !a.lanAvailable() || s.Subject != ownerID {
		fail(w, 403, errDenied)
		return
	}
	if r.URL.Path == "/api/lan/sites" && r.Method == "GET" {
		sites := []lanStatus{}
		for _, seat := range a.lan.sites {
			sites = append(sites, seat.status(a.now()))
		}
		slices.SortFunc(sites, func(x, y lanStatus) int { return strings.Compare(x.ID, y.ID) })
		send(w, 200, map[string]any{"sites": sites})
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/lan/")
	var input lanlink.Input
	if parse(r, &input) != nil || !input.Valid(action) {
		fail(w, 400, errInvalid)
		return
	}
	h := a.lan.sites[input.Site]
	if h == nil {
		fail(w, 404, errCatalog)
		return
	}
	status := h.status(a.now())
	if !status.Online {
		fail(w, 503, errOffline)
		return
	}
	if action != "state" && !status.CanWrite {
		fail(w, 403, errDenied)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 19*time.Second)
	defer cancel()
	task := lanlink.Task{ID: token(32), Expires: a.now().Add(17 * time.Second).Unix(), Action: action, Input: input}
	op := &lanOperation{task: task, ctx: ctx, answer: make(chan lanlink.Result, 1)}
	h.mu.Lock()
	if h.active != nil {
		h.mu.Unlock()
		fail(w, 409, errConflict)
		return
	}
	h.active = op
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.active = nil; h.mu.Unlock() }()
	select {
	case h.ready <- op:
	case <-time.After(3500 * time.Millisecond):
		fail(w, 503, errOffline)
		return
	case <-ctx.Done():
		fail(w, 503, errOffline)
		return
	}
	select {
	case <-ctx.Done():
		fail(w, 502, errOffline)
	case result := <-op.answer:
		switch result.Status {
		case 200:
			if result.View == nil || !result.View.Valid(input.Site) {
				fail(w, 502, errOffline)
				return
			}
			v := result.View
			if (action == "save" || action == "undo") && v.Version != input.Version+1 ||
				action == "publish" && (v.Version != input.Version || v.AppliedVersion != input.Version) {
				fail(w, 502, errOffline)
				return
			}
			v.CanPublish = v.CanPublish && status.CanWrite
			send(w, 200, v)
		case 400:
			fail(w, 400, errInvalid)
		case 403:
			fail(w, 403, errDenied)
		case 409:
			fail(w, 409, errConflict)
		default:
			fail(w, 502, errOffline)
		}
	}
}

// The connector has no browser session. Inspect the independently provisioned
// service identity before accepting a response or making a poll available.
func (a *App) lanExchange(w http.ResponseWriter, r *http.Request) {
	if !a.lanAvailable() || r.TLS == nil || r.TLS.Version < tls.VersionTLS13 ||
		r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" ||
		r.Header.Get("Content-Encoding") != "" || len(r.Header.Values("Authorization")) != 1 ||
		r.ContentLength <= 0 || r.ContentLength > lanlink.Limit {
		fail(w, 403, errDenied)
		return
	}
	key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !lanlink.Marker(key) {
		fail(w, 403, errDenied)
		return
	}
	var h *lanSeat
	for _, seat := range a.lan.sites {
		if equal(hash(key), seat.Digest) {
			h = seat
		}
	}
	if h == nil {
		fail(w, 403, errDenied)
		return
	}
	if !a.allow("lan:"+h.ID, 180, time.Minute) {
		fail(w, 429, errDenied)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, lanlink.Limit))
	var p lanlink.Poll
	if e != nil || decode(raw, &p) != nil || p.Site != h.ID || p.Schema != lanlink.WireVersion {
		fail(w, 400, errInvalid)
		return
	}
	resp := lanlink.Response{Schema: lanlink.WireVersion, Site: h.ID}
	h.mu.Lock()
	if p.Result != nil {
		req := h.active
		if req == nil || !req.delivered || req.replied || req.ctx.Err() != nil || !equal(req.task.ID, p.Result.ID) {
			h.mu.Unlock()
			fail(w, 409, errConflict)
			return
		}
		req.replied = true
		req.answer <- *p.Result
		h.seen = a.now()
		h.mu.Unlock()
		send(w, 200, resp)
		return
	}
	if h.waiting {
		h.mu.Unlock()
		fail(w, 409, errConflict)
		return
	}
	h.waiting = true
	h.seen = a.now()
	h.writable = p.CanWrite
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.waiting = false; h.mu.Unlock() }()
	select {
	case <-r.Context().Done():
		return
	case <-time.After(13 * time.Second):
	case op := <-h.ready:
		h.mu.Lock()
		if h.active == op && op.ctx.Err() == nil && op.task.Expires > a.now().Unix() && r.Context().Err() == nil {
			if op.task.Action == "state" || h.Write && p.CanWrite {
				op.delivered = true
				resp.Task = &op.task
			} else {
				op.answer <- lanlink.Result{ID: op.task.ID, Status: 403}
			}
		}
		h.mu.Unlock()
	}
	send(w, 200, resp)
}
