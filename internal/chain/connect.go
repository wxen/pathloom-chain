package chain

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
	"github.com/wxen/pathloom-chain/internal/upstream"
)

type streamStats struct {
	active   atomic.Int32
	accepted atomic.Int64
	denied   atomic.Int64
	stopped  atomic.Int64
	counted  atomic.Int64
}

func (s *streamStats) view() map[string]int64 {
	return map[string]int64{"active": int64(s.active.Load()), "accepted": s.accepted.Load(), "denied": s.denied.Load(), "stopped": s.stopped.Load(), "counted": s.counted.Load()}
}

type routeTicket struct {
	who     webPrincipal
	domain  string
	action  string
	grantID string
}

func (a *App) ticket(d *database, p webPrincipal, name string) (routeTicket, error) {
	if !a.networkLease(d).Ready {
		return routeTicket{}, errHold
	}
	action, e := a.authorizeWeb(d, p, name, a.now())
	if e != nil {
		return routeTicket{}, e
	}
	t := routeTicket{who: p, domain: name, action: action}
	if action != policy.Direct && a.cfg.Role == Site {
		t.grantID = d.Bindings[bindKey(p.Target, action)].Grant.ID
	}
	return t, nil
}
func (a *App) ticketValid(d *database, t routeTicket) error {
	current, e := a.ticket(d, t.who, t.domain)
	if e != nil {
		return e
	}
	if current != t {
		return errDenied
	}
	return nil
}

// Count encrypted bytes in either direction before releasing a chunk.
// A short write may overcount data, but concurrent readers never overdraw.
func (a *App) charge(t routeTicket, n int) error {
	if n <= 0 || n > 32768 {
		return errInvalid
	}
	cost := int64(n)
	e := a.store.update(func(d *database) error {
		if e := a.ticketValid(d, t); e != nil {
			return e
		}
		if t.who.Paired {
			g := d.Grants[t.who.ID]
			if cost > g.Limit-g.Used {
				return errQuota
			}
			g.Used += cost
			d.Grants[t.who.ID] = g
		} else {
			c := d.Clients[t.who.ID]
			if cost > c.Limit-c.Used {
				return errQuota
			}
			c.Used += cost
			d.Clients[t.who.ID] = c
		}
		return nil
	})
	if e == nil {
		a.streams.counted.Add(cost)
	}
	return e
}

type upstreamSocket struct {
	net.Conn
	src io.Reader
}

func (s *upstreamSocket) Read(p []byte) (int, error) { return s.src.Read(p) }

type dialPublicFunc func(context.Context, string) (net.Conn, error)

func publicSocket(ctx context.Context, name string) (net.Conn, error) {
	if d, e := policy.Name(name); e != nil || d != name {
		return nil, errDenied
	}
	resolved, e := net.DefaultResolver.LookupNetIP(ctx, "ip", name+".")
	if e != nil || len(resolved) == 0 || len(resolved) > 64 {
		return nil, errOffline
	}
	addr, e := selectPublic(resolved)
	if e != nil {
		return nil, e
	}
	c, e := (&net.Dialer{Timeout: 7 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), "443"))
	if e != nil {
		return nil, errOffline
	}
	return c, nil
}
func selectPublic(addresses []netip.Addr) (netip.Addr, error) {
	if len(addresses) == 0 {
		return netip.Addr{}, errOffline
	}
	for _, ip := range addresses {
		if !allowedDestination(ip) {
			return netip.Addr{}, errDenied
		}
	}
	// Prefer an A record when present. A failed connection never changes the
	// selected policy or attempts another peer.
	for _, ip := range addresses {
		if ip.Is4() {
			return ip, nil
		}
	}
	return addresses[0], nil
}

func (a *App) openWeb(ctx context.Context, d *database, t routeTicket) (net.Conn, error) {
	if err := a.ticketValid(d, t); err != nil {
		return nil, err
	}
	if t.action == policy.Direct {
		dial := a.dialWeb
		if dial == nil {
			dial = publicSocket
		}
		return dial(ctx, t.domain)
	}
	if a.cfg.Role == Hub {
		u, ok := a.cfg.upstream(t.action)
		if !ok || !u.allowed(d, t.domain) {
			return nil, errDenied
		}
		dial := a.dialUpstream
		if dial == nil {
			dial = publicUpstream
		}
		conn, err := dial(ctx, u, t.domain)
		if err != nil {
			return nil, errOffline
		}
		return conn, nil
	}
	peer, ok := a.cfg.peer(t.action)
	if !ok {
		return nil, errUnpaired
	}
	record := d.Bindings[bindKey(t.who.Target, t.action)]
	id, pass, ok := strings.Cut(record.Secret, ".")
	if !ok || id != t.grantID || !canonicalToken(pass, 32) {
		return nil, errCredential
	}
	u, e := url.Parse(peer.BaseURL)
	if e != nil || !validPeerURL(peer.BaseURL) {
		return nil, errOffline
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	tc := &tls.Config{MinVersion: tls.VersionTLS13, ServerName: u.Hostname(), NextProtos: []string{"http/1.1"}}
	if transport, ok := a.client.Transport.(*http.Transport); ok && transport.TLSClientConfig != nil {
		tc.RootCAs = transport.TLSClientConfig.RootCAs
	}
	conn, e := (&tls.Dialer{NetDialer: &net.Dialer{Timeout: 7 * time.Second}, Config: tc}).DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if e != nil {
		return nil, errOffline
	}
	ok = false
	defer func() {
		if !ok {
			conn.Close()
		}
	}()
	if e = conn.SetDeadline(time.Now().Add(10 * time.Second)); e != nil {
		return nil, errOffline
	}
	authority := net.JoinHostPort(t.domain, "443")
	// Build a new CONNECT request. Never forward end-user cookies, headers or
	// device credentials received from the local client to the upstream.
	req := &http.Request{Method: "CONNECT", Host: authority, URL: &url.URL{Opaque: authority}, Header: make(http.Header)}
	req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(id+":"+pass)))
	req.Header.Set("User-Agent", upstream.BrowserUserAgent)
	if e = req.Write(conn); e != nil {
		return nil, errOffline
	}
	// Limit the upstream response headers without losing any data that was
	// already buffered immediately after a successful CONNECT.
	limited := &io.LimitedReader{R: conn, N: 16384}
	reader := bufio.NewReaderSize(limited, 8192)
	resp, e := http.ReadResponse(reader, req)
	if e != nil || resp.Proto != "HTTP/1.1" || limited.N == 0 {
		return nil, errOffline
	}
	limited.N = 1 << 62
	switch resp.StatusCode {
	case 200:
	case 401, 407:
		if e := a.suspend(bindKey(t.who.Target, t.action), record.Secret); e != nil {
			return nil, e
		}
		return nil, errUnpaired
	case 403:
		return nil, errDenied
	case 429:
		return nil, errQuota
	default:
		return nil, errOffline
	}
	if len(resp.TransferEncoding) != 0 || resp.Header.Get("Content-Length") != "" || resp.Header.Get("Upgrade") != "" || strings.EqualFold(resp.Header.Get("Connection"), "close") {
		return nil, errOffline
	}
	if conn.SetDeadline(time.Time{}) != nil {
		return nil, errOffline
	}
	ok = true
	return &upstreamSocket{conn, reader}, nil
}
func proxyAuth(r *http.Request) (string, string, bool) {
	fields := r.Header.Values("Proxy-Authorization")
	if len(fields) != 1 || len(fields[0]) > 200 {
		return "", "", false
	}
	fake := &http.Request{Header: make(http.Header)}
	fake.Header.Set("Authorization", fields[0])
	return fake.BasicAuth()
}
func (a *App) proxyFail(w http.ResponseWriter, e error) {
	a.streams.denied.Add(1)
	switch {
	case errors.Is(e, errCredential):
		w.Header().Set("Proxy-Authenticate", `Basic realm="Pathloom"`)
		fail(w, 407, errors.New("需要有效的客户端专用授权"))
	case errors.Is(e, errHold):
		fail(w, 503, errHold)
	case errors.Is(e, errDenied), errors.Is(e, errScope), errors.Is(e, errUnpaired), errors.Is(e, errCatalog):
		fail(w, 403, errDenied)
	default:
		reject(w, e)
	}
}
func localSource(r *http.Request) bool {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	local, e := netip.ParseAddrPort(addr.String())
	return e == nil && remoteIP(r) == local.Addr().Unmap()
}
func (a *App) connect(w http.ResponseWriter, r *http.Request, workload bool) {
	if a.cfg.Web == nil || (!workload && (r.TLS == nil || !a.cfg.allowsIP(remoteIP(r)) || (a.cfg.Role == Site && !localSource(r)))) {
		a.proxyFail(w, errDenied)
		return
	}
	// Accept the standard HTTP/1.1 authority form only. A generic forward proxy
	// request, alternate port, upgrade, request body or origin-form is refused.
	if r.ProtoMajor != 1 || r.ProtoMinor != 1 || r.Host != r.RequestURI || r.URL.Host != r.Host || r.URL.Path != "" || r.URL.Scheme != "" || r.URL.User != nil ||
		r.ContentLength != 0 || len(r.TransferEncoding) > 0 || r.Header.Get("Upgrade") != "" ||
		r.Header.Get("Authorization") != "" || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
		a.proxyFail(w, errDenied)
		return
	}
	if !a.allow("web:"+peerKey(r), 360, time.Minute) {
		a.proxyFail(w, errOffline)
		return
	}
	var p webPrincipal
	var e error
	if workload {
		if len(r.Header.Values("Proxy-Authorization")) != 0 {
			a.proxyFail(w, errDenied)
			return
		}
		p, e = a.workloadPrincipal()
		if e != nil {
			a.proxyFail(w, e)
			return
		}
	} else {
		id, pass, has := proxyAuth(r)
		if !has {
			a.proxyFail(w, errCredential)
			return
		}
		p, e = a.identifyClient(id, pass)
		if e != nil {
			a.proxyFail(w, e)
			return
		}
	}
	name, e := webAuthority(r.Host)
	if e != nil {
		a.proxyFail(w, errDenied)
		return
	}
	if a.streams.active.Add(1) > 32 {
		a.streams.active.Add(-1)
		a.proxyFail(w, errOffline)
		return
	}
	defer a.streams.active.Add(-1)
	d := a.store.view()
	ticket, e := a.ticket(d, p, name)
	if e != nil {
		a.proxyFail(w, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 14*time.Second)
	up, e := a.openWeb(ctx, d, ticket)
	cancel()
	if e != nil {
		a.proxyFail(w, e)
		return
	}
	defer up.Close()
	if e = a.store.update(func(current *database) error {
		if err := a.ticketValid(current, ticket); err != nil {
			return err
		}
		current.audit(a.now().Unix(), "web.connect", p.Target.key(), "ok")
		return nil
	}); e != nil {
		a.proxyFail(w, e)
		return
	}
	cl, buffer, e := http.NewResponseController(w).Hijack()
	if e != nil {
		return
	}
	defer cl.Close()
	if cl.SetDeadline(time.Now().Add(10*time.Second)) != nil {
		return
	}
	if _, e = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); e != nil || buffer.Flush() != nil {
		return
	}
	if cl.SetDeadline(time.Time{}) != nil {
		return
	}
	// Plain HTTP input must never be sent into an operator uplink. End-to-end
	// certificate verification remains the responsibility of the original client.
	if a.cfg.Role == Hub && ticket.action != policy.Direct {
		if cl.SetReadDeadline(time.Now().Add(10*time.Second)) != nil {
			return
		}
		head, err := buffer.Reader.Peek(6)
		if err != nil || !startsTLS(head) {
			a.streams.denied.Add(1)
			return
		}
		if cl.SetReadDeadline(time.Time{}) != nil {
			return
		}
	}
	a.streams.accepted.Add(1)
	a.copyWeb(r.Context(), ticket, cl, buffer.Reader, up)
}

func (a *App) copyWeb(ctx context.Context, t routeTicket, cl net.Conn, buffered io.Reader, up net.Conn) {
	var workers sync.WaitGroup
	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	stopped := make(chan struct{}, 2)
	pipe := func(dst net.Conn, src net.Conn, reader io.Reader) {
		defer func() { stopped <- struct{}{} }()
		b := make([]byte, 32<<10)
		for {
			if src.SetReadDeadline(time.Now().Add(90*time.Second)) != nil {
				return
			}
			n, e := reader.Read(b)
			if n > 0 {
				lastActivity.Store(time.Now().UnixNano())
				if dst.SetWriteDeadline(time.Now().Add(20*time.Second)) != nil {
					return
				}
				if ctx.Err() != nil || a.charge(t, n) != nil {
					return
				}
				used, err := dst.Write(b[:n])
				if err != nil || used != n {
					return
				}
			}
			if e != nil {
				return
			}
		}
	}
	workers.Go(func() { pipe(up, cl, buffered) })
	workers.Go(func() { pipe(cl, up, up) })
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
loop:
	for {
		select {
		case <-stopped:
			break loop
		case <-ctx.Done():
			break loop
		case <-ticker.C:
			if e := a.ticketValid(a.store.view(), t); (e != nil && !errors.Is(e, errQuota)) || time.Since(time.Unix(0, lastActivity.Load())) > 90*time.Second {
				a.streams.stopped.Add(1)
				break loop
			}
		}
	}
	// Hijacked connections are not closed by http.Server.Shutdown.
	_ = cl.SetDeadline(time.Now())
	_ = up.SetDeadline(time.Now())
	cl.Close()
	up.Close()
	workers.Wait()
}

func (a *App) previewWeb(name, action string, target Target, d *database) bool {
	if !d.webAvailable(a.cfg) || !a.cfg.webName(name) || action == policy.Deny {
		return false
	}
	if action == policy.Direct {
		return true
	}
	if a.cfg.Role == Hub {
		u, ok := a.cfg.upstream(action)
		return ok && u.allowed(d, name)
	}
	link, ok := d.Bindings[bindKey(target, action)]
	return ok && !link.Suspended && link.Grant.active(a.now().Unix()) && link.Grant.Used < link.Grant.Limit && slices.Contains(link.Grant.Domains, name)
}
