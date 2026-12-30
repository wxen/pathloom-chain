package chain

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
)

//go:embed ui/*
var assets embed.FS

type App struct {
	lan           *lanBridge
	nodes         *nodeService
	transfers     handoffSlot
	uplinkStatus  linkStatus
	dialUpstream  func(context.Context, Upstream, string) (net.Conn, error)
	checkUpstream func(context.Context, Upstream, string) error
	streams       streamStats
	dialWeb       dialPublicFunc
	observationMu sync.Mutex
	measurements  measurementSlot
	cfg           Config
	cred          credentials
	store         *vault
	auth          *controls
	client        *http.Client
	pairMu        sync.Mutex
	now           func() time.Time
}

func Open(c Config, dir string) (*App, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	c.loadUpstreams()
	s, e := openVault(dir, c)
	if e != nil {
		return nil, e
	}
	auth, e := readCredentials(dir, c)
	if e != nil {
		_ = s.lock.Close()
		return nil, e
	}
	app := &App{cfg: c, cred: auth, store: s, auth: access(), now: time.Now, client: outboundClient()}
	if c.Nodes != nil {
		app.nodes, e = openNodes(c, dir)
		if e != nil {
			app.Close()
			return nil, e
		}
	}
	if err := app.initLAN(dir); err != nil {
		// An invalid optional registration must not bring down the hub or
		// its independent data paths. No LAN operation can proceed.
		app.lan = nil
		fmt.Fprintln(os.Stderr, "Remote LAN control disabled. Review the private registration file.")
	}
	return app, nil
}
func (a *App) Close() {
	if a.nodes != nil {
		a.nodes.stop()
	}
	a.client.CloseIdleConnections()
	_ = a.store.lock.Close()
}

type Check struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
}
type report struct {
	Revision uint64  `json:"revision,omitempty"`
	Schema   int     `json:"schema"`
	Checks   []Check `json:"checks"`
}

var checkID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)

func (a *App) reportWithRevision() (int64, []Check, uint64) {
	if a.cfg.Role != Site || a.cfg.Report == "" {
		return 0, nil, 0
	}
	info, e := os.Lstat(a.cfg.Report)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return 0, nil, 0
	}
	data, e := readLimited(a.cfg.Report, 64<<10)
	if e != nil {
		return 0, nil, 0
	}
	var r report
	if decode(data, &r) != nil || r.Schema != 1 || len(r.Checks) > 100 {
		return 0, nil, 0
	}
	ids := map[string]bool{}
	for _, q := range r.Checks {
		if !checkID.MatchString(q.ID) || ids[q.ID] || !validLabel(q.Summary, 160) || (q.Status != "pass" && q.Status != "review" && q.Status != "unknown") {
			return 0, nil, 0
		}
		ids[q.ID] = true
	}
	return info.ModTime().Unix(), r.Checks, r.Revision
}

// Never serialize Config or database directly to a web client.
type choice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}
type publicBinding struct {
	Suspended bool      `json:"suspended"`
	Target    Target    `json:"target"`
	Server    string    `json:"server"`
	Info      grantInfo `json:"info"`
}
type entry struct {
	Domain string `json:"domain"`
	Label  string `json:"label"`
	Group  string `json:"group"`
}

func (a *App) snapshot(csrf string) map[string]any {
	d := a.store.view()
	peers := []choice{}
	for _, p := range a.cfg.Peers {
		peers = append(peers, choice{p.ID, p.Label})
	}
	catalog := []entry{}
	for _, o := range a.cfg.Origins {
		catalog = append(catalog, entry{o.Domain, o.Label, o.Group})
	}
	grants := []grantInfo{}
	for _, g := range d.Grants {
		grants = append(grants, g.grantInfo)
	}
	slices.SortFunc(grants, func(a, b grantInfo) int { return strings.Compare(b.ID, a.ID) })
	slices.SortStableFunc(grants, func(a, b grantInfo) int { return int(b.Created - a.Created) })
	links := []publicBinding{}
	for _, b := range d.Bindings {
		links = append(links, publicBinding{b.Suspended, b.Target, b.Server, b.Grant})
	}
	slices.SortFunc(links, func(a, b publicBinding) int {
		return strings.Compare(bindKey(a.Target, a.Server), bindKey(b.Target, b.Server))
	})
	undo := map[string]bool{}
	for k := range d.Previous {
		undo[k] = true
	}
	checked, checks, revision := a.reportWithRevision()
	return map[string]any{
		"upstreams": a.linkViews(d), "gateway": a.gatewayView(), "web": a.webView(d), "observations": a.observationView(revision, checked > 0), "hasReport": a.cfg.Role == Site && a.cfg.Report != "", "measurement": a.measurements.view(a.now()), "role": a.cfg.Role, "title": a.cfg.Title, "peers": peers, "catalog": catalog, "sites": a.cfg.Sites,
		"plans": d.Plans, "undo": undo, "events": d.Events, "version": d.Version, "grants": grants,
		"bindings": links, "csrf": csrf, "now": a.now().Unix(), "reportAt": checked, "checks": checks,
	}
}
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, e error) {
	send(w, status, map[string]string{"error": e.Error()})
}
func reject(w http.ResponseWriter, e error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(e, errCredential):
		status = 401
	case errors.Is(e, errDenied), errors.Is(e, errScope):
		status = 403
	case errors.Is(e, errConflict), errors.Is(e, errUnpaired):
		status = 409
	case errors.Is(e, errHold):
		status = http.StatusServiceUnavailable
	case errors.Is(e, errOffline):
		status = 502
	case errors.Is(e, errQuota):
		status = 429
	case errors.Is(e, errCatalog):
		status = 404
	case errors.Is(e, errInternal), errors.Is(e, errSync):
		status = 500
	}
	fail(w, status, e)
}
func parse(r *http.Request, dst any) error {
	if r.Method != "POST" {
		return errInvalid
	}
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" || r.Header.Get("Content-Encoding") != "" {
		return errInvalid
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, (64<<10)+1))
	if e != nil || len(b) > 64<<10 || len(b) == 0 || b[0] != '{' || decode(b, dst) != nil {
		return errInvalid
	}
	return nil
}
func safeHeaders(h http.Header) {
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self' data:; script-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), display-capture=()")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
}

var staticPaths = map[string]string{"/console-han.woff2": "console-han.woff2", "/": "index.html", "/panel.css": "panel.css", "/panel.js": "panel.js", "/mark.svg": "mark.svg", "/measure": "measure.html", "/measure.js": "measure.js"}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	safeHeaders(h)
	if r.Method == http.MethodConnect {
		if a.nodes != nil {
			id, pass, ok := proxyAuth(r)
			if ok && strings.HasPrefix(id, nodePrefix) {
				a.connectNode(w, r, id, pass)
				return
			}
		}
		a.connect(w, r, false)
		return
	}
	if r.TLS == nil || !a.cfg.allowsHost(r.Host) || !a.cfg.allowsIP(remoteIP(r)) || r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" || r.URL.IsAbs() {
		fail(w, 403, errDenied)
		return
	}
	if a.cfg.ACME {
		h.Set("Strict-Transport-Security", "max-age=2592000")
	}
	if r.Method != "GET" && r.Method != "POST" && r.Method != "HEAD" {
		fail(w, 405, errInvalid)
		return
	}
	path := r.URL.Path
	if a.nodes != nil {
		if strings.HasPrefix(path, "/subscriptions/") {
			a.serveNodeProfile(w, r)
			return
		}
		if path == "/classic" {
			path = "/"
		} else if a.nodeAssets(w, r, path) {
			return
		}
	}
	if strings.HasPrefix(path, "/handoff/") {
		a.redeemMobile(w, r)
		return
	}
	if strings.HasPrefix(path, "/profiles/") {
		a.subscription(w, r)
		return
	}
	if strings.HasPrefix(path, "/measure") && a.cfg.Role != Hub {
		fail(w, 404, errCatalog)
		return
	}
	if strings.HasPrefix(path, "/measure/") {
		a.measure(w, r)
		return
	}
	if a.lanPage(w, r) {
		return
	}
	if filename, ok := staticPaths[path]; ok && (r.Method == "GET" || r.Method == "HEAD") {
		raw, e := assets.ReadFile("ui/" + filename)
		if e != nil {
			fail(w, 404, errCatalog)
			return
		}
		h.Set("Content-Type", map[string]string{"console-han.woff2": "font/woff2", "index.html": "text/html; charset=utf-8", "panel.css": "text/css; charset=utf-8", "panel.js": "text/javascript; charset=utf-8", "mark.svg": "image/svg+xml", "measure.html": "text/html; charset=utf-8", "measure.js": "text/javascript; charset=utf-8"}[filename])
		w.WriteHeader(200)
		if r.Method == "GET" {
			_, _ = w.Write(raw)
		}
		return
	}
	if path == "/healthz" && (r.Method == "GET" || r.Method == "HEAD") {
		send(w, 200, map[string]bool{"ok": true})
		return
	}
	if path == "/api/info" && r.Method == "GET" {
		send(w, 200, map[string]any{"role": a.cfg.Role, "requireOTP": a.cfg.RequireOTP})
		return
	}
	if strings.HasPrefix(path, "/link/") {
		if a.cfg.Role != Hub || r.Method != "POST" || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
			fail(w, 403, errDenied)
			return
		}
		if path == "/link/lan" {
			a.lanExchange(w, r)
			return
		}
		a.link(w, r)
		return
	}
	if !strings.HasPrefix(path, "/api/") {
		fail(w, 404, errCatalog)
		return
	}
	if r.Method == "POST" && (r.Header.Get("Origin") != "https://"+r.Host || http.NewCrossOriginProtection().Check(r) != nil) {
		fail(w, 403, errDenied)
		return
	}
	if path == "/api/login" && r.Method == "POST" {
		if !a.allow("in:"+peerKey(r), 10, 5*time.Minute) || !a.allow("all-login", 80, time.Minute) {
			fail(w, 429, errors.New("尝试次数过多，请稍后重试"))
			return
		}
		var body struct {
			Key string `json:"key"`
			OTP string `json:"otp"`
		}
		if parse(r, &body) != nil || !a.signIn(w, r, body.Key, body.OTP) {
			fail(w, 401, errors.New("登录未通过，请检查管理密钥和验证码"))
			return
		}
		send(w, 200, map[string]bool{"ok": true})
		return
	}
	s, ok := a.authenticate(r)
	if !ok {
		fail(w, 401, errors.New("请重新登录后再操作"))
		return
	}
	// Every delegated request terminates here. Classic and node administration
	// remain owner-only, including exports and read-only configuration views.
	if s.Subject != ownerID {
		a.delegatedAPI(w, r, s)
		return
	}
	if path == "/api/session" && r.Method == "GET" {
		send(w, 200, sessionView{ID: ownerID, Name: "Owner", Role: ownerID, CSRF: s.CSRF, CanManageAccess: a.nodes != nil, LANAvailable: a.lanAvailable()})
		return
	}
	if strings.HasPrefix(path, "/api/lan/") {
		if r.Method == "POST" && !a.allow("write:"+peerKey(r), 120, time.Minute) {
			fail(w, 429, errors.New("操作频繁，请稍后重试"))
			return
		}
		a.lanAPI(w, r, s)
		return
	}
	if a.nodes != nil && path == "/api/access" && r.Method == "GET" {
		a.nodes.listAccess(w)
		return
	}
	if path == "/api/live" && r.Method == "GET" {
		d := a.store.view()
		send(w, 200, map[string]any{"gateway": a.gatewayView(), "lease": a.networkLease(d), "version": d.Version, "now": a.now().Unix(), "activity": a.streams.view()})
		return
	}
	if path == "/api/state" && r.Method == "GET" {
		send(w, 200, a.snapshot(s.CSRF))
		return
	}
	if a.nodes != nil && path == "/api/nodes" && r.Method == "GET" {
		send(w, 200, a.nodes.snapshot(s.CSRF))
		return
	}
	if r.Method != "POST" {
		fail(w, 405, errInvalid)
		return
	}
	if path == "/api/logout" {
		a.signOut(w, r)
		send(w, 200, map[string]bool{"ok": true})
		return
	}
	if !a.allow("write:"+peerKey(r), 120, time.Minute) {
		fail(w, 429, errors.New("操作频繁，请稍后重试"))
		return
	}
	if a.nodes != nil && strings.HasPrefix(path, "/api/access/") {
		a.accessAPI(w, r, strings.TrimPrefix(path, "/api/access/"))
		return
	}
	if a.nodes != nil && strings.HasPrefix(path, "/api/nodes/") {
		a.nodeAPI(w, r, strings.TrimPrefix(path, "/api/nodes/"))
		return
	}
	result, e := a.api(r)
	if e != nil {
		reject(w, e)
		return
	}
	send(w, 200, result)
}
func (a *App) link(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/link/redeem":
		if !a.allow("code:"+peerKey(r), 12, 5*time.Minute) {
			fail(w, 429, errors.New("请稍后重试"))
			return
		}
		var in redeemInput
		if parse(r, &in) != nil {
			reject(w, errInvalid)
			return
		}
		info, secret, e := a.redeem(in.Target, in.Code)
		if e != nil {
			reject(w, errCredential)
			return
		}
		send(w, 200, receipt{Info: info, Secret: secret})
	case "/link/status":
		if !a.allow("status:"+peerKey(r), 60, time.Minute) {
			fail(w, 503, errOffline)
			return
		}
		secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		var in struct {
			Target Target `json:"target"`
		}
		if !ok || parse(r, &in) != nil || !a.cfg.permits(in.Target) {
			reject(w, errCredential)
			return
		}
		g, ok := a.store.view().Grants[credentialID(secret)]
		if !ok || ensureBound(g, in.Target, secret, a.now()) != nil {
			reject(w, errCredential)
			return
		}
		send(w, 200, receipt{Info: g.grantInfo})
	case "/link/read":
		if !a.allow("read:"+peerKey(r), 240, time.Minute) {
			fail(w, 503, errOffline)
			return
		}
		v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || credentialID(v) == "" {
			reject(w, errCredential)
			return
		}
		var in readInput
		if parse(r, &in) != nil {
			reject(w, errInvalid)
			return
		}
		got, e := a.serveGrant(r.Context(), in, v)
		if e != nil {
			reject(w, e)
			return
		}
		send(w, 200, got)
	default:
		fail(w, 404, errCatalog)
	}
}

type planInput struct {
	Version uint64      `json:"version"`
	Targets []Target    `json:"targets"`
	Plan    policy.Plan `json:"plan"`
}

func (a *App) api(r *http.Request) (any, error) {
	ok := map[string]bool{"ok": true}
	switch r.URL.Path {
	case "/api/upstream/enable":
		var in struct {
			ID      string `json:"id"`
			Version uint64 `json:"version"`
			Enabled *bool  `json:"enabled"`
		}
		if parse(r, &in) != nil || in.Enabled == nil {
			return nil, errInvalid
		}
		return ok, a.setUpstream(in.Version, in.ID, *in.Enabled)
	case "/api/upstream/check":
		var in struct {
			ID string `json:"id"`
		}
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		if !a.allow("upstream-check:"+peerKey(r), 12, time.Minute) {
			return nil, errQuota
		}
		return a.verifyUpstream(r.Context(), in.ID)
	case "/api/client/assign":
		var selectInput struct {
			Version uint64  `json:"version"`
			ID      *string `json:"id"`
		}
		if parse(r, &selectInput) != nil || selectInput.ID == nil {
			return nil, errInvalid
		}
		return ok, a.assignWorkload(selectInput.Version, *selectInput.ID)
	case "/api/client/save", "/api/client/rotate", "/api/client/revoke":
		var in clientChange
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		if in.MobileHandoff && (a.cfg.Role != Hub || !a.cfg.ACME || in.ID != "" || r.URL.Path != "/api/client/save") {
			return nil, errInvalid
		}
		item, credential, e := a.manageClient(in, strings.TrimPrefix(r.URL.Path, "/api/client/"))
		if e != nil {
			return nil, e
		}
		a.transfers.expire(a.now().Unix(), item.ID)
		out := a.profileResponse(item, credential)
		if in.MobileHandoff {
			out["mobile"] = a.offerMobile(item, credential)
		}
		return out, nil
	case "/api/observations":
		var input struct {
			Revision *uint64  `json:"revision"`
			Disabled []string `json:"disabled"`
		}
		if parse(r, &input) != nil || input.Revision == nil {
			return nil, errInvalid
		}
		return ok, a.selectChecks(*input.Revision, input.Disabled)
	case "/api/measurement", "/api/stop-measurement":
		if a.cfg.Role != Hub {
			return nil, errScope
		}
		var input struct{}
		if parse(r, &input) != nil {
			return nil, errInvalid
		}
		if r.URL.Path == "/api/stop-measurement" {
			a.measurements.cancel()
			return ok, nil
		}
		if !a.allow("test-create", 12, 5*time.Minute) {
			return nil, errors.New("测试过于频繁，请稍后重试")
		}
		return a.measurements.issue("https://"+r.Host, a.now())
	case "/api/plan", "/api/restore":
		var in planInput
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		return ok, a.changePlan(in.Version, in.Targets, in.Plan, r.URL.Path == "/api/restore")
	case "/api/parse":
		var in struct {
			Source string `json:"source"`
		}
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		return policy.Parse(in.Source, a.cfg.actions())
	case "/api/preview":
		var in struct {
			Target Target      `json:"target"`
			Plan   policy.Plan `json:"plan"`
			Domain string      `json:"domain"`
		}
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		if !a.cfg.permits(in.Target) {
			return nil, errScope
		}
		name, e := policy.Name(in.Domain)
		if e != nil {
			return nil, e
		}
		plan, e := in.Plan.Normalize(a.cfg.actions())
		if e != nil {
			return nil, e
		}
		match := plan.Decide(name)
		_, present := a.cfg.service(match.Action, name)
		if b, ok := a.store.view().Bindings[bindKey(in.Target, match.Action)]; ok {
			present = !b.Suspended && b.Grant.active(a.now().Unix()) && b.Grant.Used < b.Grant.Limit && slices.Contains(b.Grant.Domains, name)
		}
		isWeb := a.cfg.webName(name)
		if isWeb {
			present = a.previewWeb(name, match.Action, in.Target, a.store.view())
		}
		return map[string]any{"match": match, "name": name, "registered": present, "web": isWeb}, nil
	case "/api/issue":
		var in grantRequest
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		g, code, e := a.issue(in)
		if e != nil {
			return nil, e
		}
		return map[string]any{"grant": g, "code": code}, nil
	case "/api/revoke":
		var in struct {
			Version uint64 `json:"version"`
			ID      string `json:"id"`
		}
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		return ok, a.revoke(in.Version, in.ID)
	case "/api/pair", "/api/unpair", "/api/refresh":
		var in pairInput
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		if r.URL.Path == "/api/refresh" {
			return ok, a.refresh(r.Context(), in)
		}
		if r.URL.Path == "/api/pair" {
			return ok, a.pair(r.Context(), in)
		}
		return ok, a.unpair(in)
	case "/api/run":
		var in readInput
		if parse(r, &in) != nil {
			return nil, errInvalid
		}
		start := time.Now()
		out, e := a.read(r.Context(), in)
		if e != nil {
			return nil, e
		}
		return map[string]any{"match": out.Match, "bytes": len(out.Body), "ms": time.Since(start).Milliseconds()}, nil
	default:
		return nil, fmt.Errorf("%w · 不支持的操作", errInvalid)
	}
}
