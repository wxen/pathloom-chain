package chain

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
)

const approvedHost = "docs.development.example.org"

func webConfigForTest(t *testing.T, role string) Config {
	t.Helper()
	c := labConfig(role)
	c.Web = &WebAccess{Endpoint: "https://127.0.0.1:18443", Clients: true, Domains: []string{approvedHost, "other.example.org"}}
	return c
}
func startTestWeb(t *testing.T, role string, mutate func(*Config)) (*App, *httptest.Server) {
	t.Helper()
	service := httptest.NewUnstartedServer(nil)
	c := webConfigForTest(t, role)
	c.Listen = service.Listener.Addr().String()
	c.Web.Endpoint = "https://" + c.Listen
	if mutate != nil {
		mutate(&c)
	}
	a := labApp(t, c)
	service.Config.Handler = a
	service.EnableHTTP2 = false
	service.StartTLS()
	t.Cleanup(service.Close)
	return a, service
}
func createTestClient(t *testing.T, a *App, limit int64) (clientInfo, string) {
	t.Helper()
	c, pass, e := a.manageClient(clientChange{Target: managed, Name: "Demo", Limit: limit, Days: 1, Domains: []string{approvedHost}, Version: a.store.view().Version}, "save")
	if e != nil {
		t.Fatal(e)
	}
	return c, pass
}
func testConnect(t *testing.T, s *httptest.Server, id, key, target string) (net.Conn, *bufio.Reader, int) {
	t.Helper()
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	c, e := tls.Dial("tcp", s.Listener.Addr().String(), &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, NextProtos: []string{"http/1.1"}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(4 * time.Second))
	auth := ""
	if id != "" {
		auth = "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(id+":"+key)) + "\r\n"
	}
	if _, e = fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n%s\r\n", target, target, auth); e != nil {
		t.Fatal(e)
	}
	r := bufio.NewReader(c)
	res, e := http.ReadResponse(r, &http.Request{Method: "CONNECT"})
	if e != nil {
		t.Fatal(e)
	}
	if res.StatusCode == 200 && (res.Header.Get("Content-Length") != "" || res.Header.Get("Transfer-Encoding") != "") {
		t.Error("invalid successful CONNECT framing")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		c.Close()
	}
	return c, r, res.StatusCode
}
func fakeOrigin(t *testing.T, a *App, counter *atomic.Int64) {
	t.Helper()
	a.dialWeb = func(ctx context.Context, name string) (net.Conn, error) {
		if name != approvedHost {
			return nil, errDenied
		}
		counter.Add(1)
		one, two := net.Pipe()
		go func() { defer two.Close(); _, _ = io.Copy(two, two) }()
		return one, nil
	}
}
func roundTripText(t *testing.T, c net.Conn, r io.Reader, s string) {
	t.Helper()
	if _, e := io.WriteString(c, s); e != nil {
		t.Fatal(e)
	}
	b := make([]byte, len(s))
	if _, e := io.ReadFull(r, b); e != nil || string(b) != s {
		t.Fatal("round trip failed", e)
	}
}
func testClosed(t *testing.T, c net.Conn, r io.Reader) {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, e := r.Read(make([]byte, 1))
	if e == nil {
		t.Fatal("unexpected data during shutdown")
	}
	if n, ok := e.(net.Error); ok && n.Timeout() {
		t.Fatal("connection not closed")
	}
}

func TestExactWebAccess(t *testing.T) {
	a, s := startTestWeb(t, Site, nil)
	var dials atomic.Int64
	fakeOrigin(t, a, &dials)
	c, pass := createTestClient(t, a, 100)
	for _, row := range []struct {
		id, key, target string
		want            int
	}{
		{"", "", approvedHost + ":443", 407}, {c.ID, token(32), approvedHost + ":443", 407}, {c.ID, pass, "other.example.org:443", 403}, {c.ID, pass, "127.0.0.1:443", 403}, {c.ID, pass, approvedHost + ":80", 403}, {c.ID, pass, "x." + approvedHost + ":443", 403},
	} {
		_, _, got := testConnect(t, s, row.id, row.key, row.target)
		if got != row.want {
			t.Fatalf("expected %d, got %d", row.want, got)
		}
	}
	if dials.Load() != 0 {
		t.Fatal("unauthorized target was contacted")
	}
	cl, r, got := testConnect(t, s, c.ID, pass, approvedHost+":443")
	if got != 200 {
		t.Fatal(got)
	}
	roundTripText(t, cl, r, "hello")
	if u := a.store.view().Clients[c.ID].Used; u != 10 {
		t.Fatal("bidirectional quota", u)
	}
	_, newPass, err := a.manageClient(clientChange{Version: a.store.view().Version, ID: c.ID}, "rotate")
	if err != nil {
		t.Fatal(err)
	}
	testClosed(t, cl, r)
	_, _, got = testConnect(t, s, c.ID, pass, approvedHost+":443")
	if got != 407 {
		t.Fatal("accepted retired password")
	}
	cl, r, got = testConnect(t, s, c.ID, newPass, approvedHost+":443")
	if got != 200 {
		t.Fatal(got)
	}
	if _, _, e := a.manageClient(clientChange{Version: a.store.view().Version, ID: c.ID}, "revoke"); e != nil {
		t.Fatal(e)
	}
	testClosed(t, cl, r)
	if dials.Load() != 2 {
		t.Error("wrong origin connection count")
	}
}
func TestWebPolicyRevocation(t *testing.T) {
	a, s := startTestWeb(t, Site, nil)
	var dials atomic.Int64
	fakeOrigin(t, a, &dials)
	c, pass := createTestClient(t, a, 2048)
	cl, r, got := testConnect(t, s, c.ID, pass, approvedHost+":443")
	if got != 200 {
		t.Fatal(got)
	}
	if e := a.changePlan(a.store.view().Version, []Target{managed}, policy.Plan{Default: "deny"}, false); e != nil {
		t.Fatal(e)
	}
	testClosed(t, cl, r)
	_, _, got = testConnect(t, s, c.ID, pass, approvedHost+":443")
	if got != 403 || dials.Load() != 1 {
		t.Fatal("deny was ignored")
	}
}
func TestWebQuota(t *testing.T) {
	a, s := startTestWeb(t, Site, nil)
	var dials atomic.Int64
	fakeOrigin(t, a, &dials)
	c, pass := createTestClient(t, a, 12)
	cl, r, got := testConnect(t, s, c.ID, pass, approvedHost+":443")
	if got != 200 {
		t.Fatal(got)
	}
	roundTripText(t, cl, r, "abc")
	io.WriteString(cl, "123456789")
	testClosed(t, cl, r)
	if a.store.view().Clients[c.ID].Used != 6 {
		t.Fatal("overdraw")
	}
}
func TestWebPairedTLS(t *testing.T) {
	hub, h := startTestWeb(t, Hub, nil)
	var remote, local atomic.Int64
	fakeOrigin(t, hub, &remote)
	site, s := startTestWeb(t, Site, func(c *Config) {
		c.Peers = []Peer{{ID: "central", Label: "Server", BaseURL: h.URL}}
		c.Start = policy.Plan{Default: "central"}
	})
	fakeOrigin(t, site, &local)
	user, key := createTestClient(t, site, 2048)
	if _, _, status := testConnect(t, s, user.ID, key, approvedHost+":443"); status != 403 {
		t.Fatal("unpaired path was not stopped", status)
	}
	roots := x509.NewCertPool()
	roots.AddCert(h.Certificate())
	site.client.Transport.(*http.Transport).TLSClientConfig.RootCAs = roots
	g, code, e := hub.issue(grantRequest{Version: hub.store.view().Version, Target: managed, Days: 1, Limit: 2048, Name: "Office", Domains: []string{approvedHost}})
	if e != nil {
		t.Fatal(e)
	}
	if e = site.pair(t.Context(), pairInput{site.store.view().Version, managed, "central", code}); e != nil {
		t.Fatal(e)
	}
	c, r, n := testConnect(t, s, user.ID, key, approvedHost+":443")
	if n != 200 {
		t.Fatalf("paired proxy status: %d", n)
	}
	roundTripText(t, c, r, "two hops")
	if hub.store.view().Grants[g.ID].Used != 16 || site.store.view().Clients[user.ID].Used != 16 {
		t.Fatal("mismatched meters")
	}
	if e = hub.revoke(hub.store.view().Version, g.ID); e != nil {
		t.Fatal(e)
	}
	testClosed(t, c, r)
	_, _, n = testConnect(t, s, user.ID, key, approvedHost+":443")
	if n != 403 || remote.Load() != 1 || local.Load() != 0 {
		t.Fatal("a revoked grant was rerouted", n)
	}
	if !site.store.view().Bindings[bindKey(managed, "central")].Suspended {
		t.Fatal("revocation not propagated")
	}
}
func TestWebUpstreamFailureDoesNotGoDirect(t *testing.T) {
	hub, h := startTestWeb(t, Hub, nil)
	site, s := startTestWeb(t, Site, func(c *Config) {
		c.Peers = []Peer{{ID: "approved", Label: "Server", BaseURL: h.URL}}
		c.Start = policy.Plan{Default: "approved"}
	})
	var local atomic.Int64
	fakeOrigin(t, site, &local)
	roots := x509.NewCertPool()
	roots.AddCert(h.Certificate())
	site.client.Transport.(*http.Transport).TLSClientConfig.RootCAs = roots
	_, code, e := hub.issue(grantRequest{Version: 1, Target: managed, Days: 1, Limit: 2000, Name: "Device", Domains: []string{approvedHost}})
	if e != nil {
		t.Fatal(e)
	}
	if e = site.pair(t.Context(), pairInput{1, managed, "approved", code}); e != nil {
		t.Fatal(e)
	}
	client, key := createTestClient(t, site, 2048)
	h.Close()
	_, _, status := testConnect(t, s, client.ID, key, approvedHost+":443")
	if status != 502 || local.Load() != 0 {
		t.Fatal("no implicit direct path allowed", status)
	}
}
func TestWebReadiness(t *testing.T) {
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	os.Chmod(dir, 0700)
	path := filepath.Join(dir, "lease.json")
	a, s := startTestWeb(t, Site, func(c *Config) { c.Web.Readiness = path })
	var dials atomic.Int64
	fakeOrigin(t, a, &dials)
	c, key := createTestClient(t, a, 4096)
	check := func(ok bool, age int64, reason string) {
		b, _ := json.Marshal(readiness{1, ok, time.Now().Unix() - age, reason})
		if atomicFile(path, b) != nil {
			t.Fatal("lease write")
		}
	}
	for _, setup := range []func(){
		func() {}, func() { check(true, 12, "ok") }, func() { check(true, -30, "ok") }, func() { check(true, 0, "unknown") }, func() { check(false, 0, "link") }, func() { check(true, 0, "ok"); os.Chmod(path, 0644) },
	} {
		setup()
		if _, _, n := testConnect(t, s, c.ID, key, approvedHost+":443"); n != 503 {
			t.Fatalf("invalid lease accepted: %d", n)
		}
	}
	check(true, 0, "ok")
	cl, r, n := testConnect(t, s, c.ID, key, approvedHost+":443")
	if n != 200 || dials.Load() != 1 {
		t.Fatal("ready state not respected", n)
	}
	roundTripText(t, cl, r, "verified")
	check(false, 0, "changed")
	testClosed(t, cl, r)
	if w := browserRequest(a, "/api/state", "", syntheticAuth(a), func(r *http.Request) { r.Host = a.cfg.Listen }); w.Code != 200 {
		t.Fatal("control plane blocked")
	}
	if _, e = a.read(t.Context(), readInput{managed, logicalName}); e != nil {
		t.Error("local service should continue", e)
	}
}
func TestWebDNSAndAuthority(t *testing.T) {
	for _, ip := range []string{"::", "::1", "fe80::1", "fd00::1", "192.168.2.5", "127.0.0.1", "::ffff:10.1.1.1", "169.254.169.254", "100.64.2.1", "198.18.1.1", "192.0.2.11", "224.0.0.1", "0.0.0.1", "2001:db8::1", "2002:abcd::1", "64:ff9b::1", "3fff::1"} {
		_, e := selectPublic([]netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr(ip)})
		if !errors.Is(e, errDenied) {
			t.Errorf("mixed answer %s was accepted", ip)
		}
	}
	for _, v := range []string{"a.test:0443", "localhost:443", "192.0.2.4:443", "127.1:443", "docs.example.org:8080", "docs.example.org", "[::1]:443", "https://docs.example.org:443", "x.y.:443", "user@site.com:443", "a.b:443/"} {
		if _, e := webAuthority(v); e == nil {
			t.Errorf("accepted %q", v)
		}
	}
}
func TestProfileRequiresIndependentCredentials(t *testing.T) {
	a := labApp(t, webConfigForTest(t, Site))
	c, key := createTestClient(t, a, 2048)
	path := "/profiles/" + c.ID + "/curl.conf"
	if w := browserRequest(a, path, ""); w.Code != 401 {
		t.Error(w.Code)
	}
	login := func(r *http.Request) { r.SetBasicAuth(c.ID, key) }
	w := browserRequest(a, path, "", login)
	if w.Code != 200 || !strings.Contains(w.Body.String(), key) || !strings.Contains(w.Body.String(), "proxy-ca.pem") {
		t.Error("curl feed failed")
	}
	if w := browserRequest(a, "/profiles/"+c.ID+"/mihomo.yaml", "", login); w.Code != 403 {
		t.Error("insecure client type allowed")
	}
	if w := browserRequest(a, "/api/state", "", login); w.Code != 401 {
		t.Fatal("profile entered portal")
	}
	packed, _ := json.Marshal(a.snapshot("session"))
	if bytes.Contains(packed, []byte(key)) || bytes.Contains(packed, []byte(hash(key))) {
		t.Fatal("credential leaked")
	}
	if e := a.store.view().valid(a.cfg); e != nil {
		t.Fatal(e)
	}
	if _, _, e := a.manageClient(clientChange{ID: c.ID, Version: a.store.view().Version}, "revoke"); e != nil {
		t.Fatal(e)
	}
	if w := browserRequest(a, path, "", login); w.Code != 401 {
		t.Fatal("revoked profile can update")
	}
}
