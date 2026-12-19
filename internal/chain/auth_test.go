package chain

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base32"
	"encoding/json"
	"encoding/pem"
	"errors"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func fixtureAuthRead(t *testing.T, dir, name string) []byte {
	t.Helper()
	filename := filepath.Join(dir, name)
	info, err := os.Lstat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatalf("%s should be a private regular file", name)
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fixtureAuthMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected entry: %s", filepath.Base(path))
	}
}

func fixtureAuthCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, at)
	if err != nil {
		t.Fatal("could not generate a synthetic authenticator code")
	}
	return code
}

func fixtureAuthClock() time.Time {
	return time.Unix(1_800_000_000, 0).UTC()
}

func TestInitDirectoryBoundaries(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	dir := filepath.Join(root, "data")
	c := fixtureAuthConfig(Site)
	if err := privateDir("relative"); err == nil {
		t.Fatal("relative directory accepted")
	}
	if err := privateDir(dir); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{alias, alias + "/", dir + "/", dir + "/.", dir + "/../data"} {
		if err := privateDir(path); err == nil {
			t.Fatal("service directory symlink or non-canonical path accepted")
		}
	}
	// A parent alias (including system temp directory aliases) is legitimate.
	if err := privateDir(filepath.Join(alias, "child")); err != nil {
		t.Fatal("legitimate ancestor symlink rejected")
	}
	if err := os.Remove(filepath.Join(dir, "child")); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{"relative", dir, filepath.Join(dir, "handover"), filepath.Join(alias, "handover"), root + "/new/", root} {
		if err := Init(c, dir, dest, false); err == nil {
			t.Error("non-separate, relative or preexisting handover directory accepted")
		}
	}
	fixtureAuthMissing(t, filepath.Join(dir, "handover"))
	fixtureAuthMissing(t, filepath.Join(dir, "auth.json"))
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := privateDir(dir); err == nil {
		t.Fatal("directory with non-owner permissions accepted")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "retained")
	fixtureAuthWrite(t, marker, []byte("preserve"))
	bundle := filepath.Join(root, "delivery")
	if err := Init(c, dir, bundle, false); err == nil {
		t.Fatal("non-empty service directory overwritten")
	}
	if err := Init(c, dir, bundle, true); err == nil {
		t.Fatal("missing state silently replaced during recovery")
	}
	fixtureAuthMissing(t, bundle)
	if string(fixtureAuthRead(t, dir, "retained")) != "preserve" {
		t.Fatal("existing data changed")
	}
}

func TestInitWriteNewNeverReplacesAndCleansOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "handover")
	sentinel := errors.New("synthetic write failure")
	err := writeNew(path, func(w io.Writer) error { _, _ = io.WriteString(w, "partial"); return sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatal("partial write failure not propagated")
	}
	fixtureAuthMissing(t, path)
	if err := writeNew(path, func(w io.Writer) error { _, err := io.WriteString(w, "first"); return err }); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{path, alias} {
		if err := writeNew(dest, func(io.Writer) error { t.Fatal("write callback invoked for existing path"); return nil }); err == nil {
			t.Fatal("existing destination accepted")
		}
	}
	if string(fixtureAuthRead(t, dir, "handover")) != "first" {
		t.Fatal("existing handover changed")
	}
}

func TestInitSiteHandoverAndCertificate(t *testing.T) {
	root := t.TempDir()
	dir, bundle := filepath.Join(root, "data"), filepath.Join(root, "handover")
	cfg := fixtureAuthConfig(Site)
	cfg.Hosts = append(cfg.Hosts, "127.0.0.1")
	if err := Init(cfg, dir, bundle, false); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, bundle} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
			t.Fatal("initialization did not create private directories")
		}
	}
	key := strings.TrimSpace(string(fixtureAuthRead(t, bundle, "admin.txt")))
	if !canonicalToken(key, 32) {
		t.Fatal("unexpected administrative credential format")
	}
	fixtureAuthMissing(t, filepath.Join(dir, "admin.txt"))
	fixtureAuthMissing(t, filepath.Join(bundle, "authenticator.png"))
	fixtureAuthMissing(t, filepath.Join(bundle, "tls.pem"))
	for _, name := range []string{"state.json", "auth.json"} {
		if bytes.Contains(fixtureAuthRead(t, dir, name), []byte(key)) {
			t.Fatal("plaintext administrative credential in service data")
		}
	}
	live := fixtureAuthRead(t, dir, "tls.pem")
	exported := fixtureAuthRead(t, bundle, "local.pem")
	certOnly, rest := pem.Decode(exported)
	if certOnly == nil || certOnly.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 ||
		bytes.Contains(exported, []byte("PRIVATE KEY")) {
		t.Fatal("handover should contain only the public TLS certificate")
	}
	pair, err := tls.X509KeyPair(live, live)
	if err != nil || len(pair.Certificate) != 1 || !bytes.Equal(certOnly.Bytes, pair.Certificate[0]) {
		t.Fatal("service keypair does not match exported certificate")
	}
	leaf, err := x509.ParseCertificate(certOnly.Bytes)
	if err != nil || leaf.IsCA || leaf.VerifyHostname("not-listed.example.test") == nil {
		t.Fatal("invalid certificate scope")
	}
	for _, h := range cfg.Hosts {
		if leaf.VerifyHostname(h) != nil {
			t.Fatal("declared host missing from certificate")
		}
	}
	app, err := Open(cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if app.cred.OTP != "" || !app.checkLogin(t.Context(), key, "") {
		t.Fatal("new site credentials unusable")
	}
	second := filepath.Join(root, "second")
	if err := Init(cfg, dir, second, true); err == nil {
		t.Fatal("reset accepted while the service held the state lock")
	}
	fixtureAuthMissing(t, second)
}

func TestInitHubRecoverySeparatesOTPGenerations(t *testing.T) {
	root := t.TempDir()
	dir, first, second := filepath.Join(root, "data"), filepath.Join(root, "first"), filepath.Join(root, "second")
	cfg := fixtureAuthConfig(Hub)
	// Provision ACME-mode data only. No server or ACME client is started.
	cfg.Listen = ":443"
	cfg.ACME = true
	if err := Init(cfg, dir, first, false); err != nil {
		t.Fatal(err)
	}
	fixtureAuthMissing(t, filepath.Join(dir, "tls.pem"))
	fixtureAuthMissing(t, filepath.Join(first, "local.pem"))
	oldKey := strings.TrimSpace(string(fixtureAuthRead(t, first, "admin.txt")))
	old, err := readCredentials(dir, cfg)
	if err != nil || old.OTP == "" {
		t.Fatal("initial credentials unavailable")
	}
	func() {
		app, err := Open(cfg, dir)
		if err != nil {
			t.Fatal(err)
		}
		defer app.Close()
		app.now = func() time.Time { return fixtureAuthClock().Add(5 * time.Minute) }
		if !app.checkLogin(t.Context(), oldKey, fixtureAuthCode(t, old.OTP, app.now())) {
			t.Fatal("initial OTP rejected")
		}
	}()
	before := fixtureAuthRead(t, dir, "state.json")
	if bytes.Contains(before, []byte(old.OTP)) || bytes.Contains(before, []byte(oldKey)) {
		t.Fatal("login secret in operational state")
	}
	if err := Init(cfg, dir, second, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, fixtureAuthRead(t, dir, "state.json")) {
		t.Fatal("recovery unexpectedly rewrote operational state")
	}
	for _, dir := range []string{first, second} {
		image, err := png.DecodeConfig(bytes.NewReader(fixtureAuthRead(t, dir, "authenticator.png")))
		if err != nil || image.Width <= 0 || image.Height <= 0 {
			t.Fatal("invalid authenticator handover")
		}
	}
	newKey := strings.TrimSpace(string(fixtureAuthRead(t, second, "admin.txt")))
	app, err := Open(cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if equal(oldKey, newKey) || bytes.Equal(app.cred.Salt, old.Salt) || equal(app.cred.OTP, old.OTP) {
		t.Fatal("reset reused login material")
	}
	// Earlier clock step than the previous credential generation.
	app.now = fixtureAuthClock
	code := fixtureAuthCode(t, app.cred.OTP, app.now())
	if app.checkLogin(t.Context(), oldKey, code) || !app.checkLogin(t.Context(), newKey, code) || app.checkLogin(t.Context(), newKey, code) {
		t.Fatal("recovery failed to isolate the old credential and its replay counter")
	}
}

func TestAuthReadCredentialsRejectsMalformedOrExposedFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "auth.json")
	cfg := fixtureAuthConfig(Hub)
	valid := credentials{Schema: 1, Salt: make([]byte, 16), Digest: make([]byte, 32), OTP: base32.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 20))}
	fixtureAuthEncode := func(v credentials) []byte {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if _, err := readCredentials(dir, cfg); err == nil {
		t.Fatal("missing file accepted")
	}
	fixtureAuthWrite(t, file, fixtureAuthEncode(valid))
	if _, err := readCredentials(dir, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := readCredentials(dir, fixtureAuthConfig(Site)); err == nil {
		t.Fatal("OTP requirement mismatch accepted")
	}
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readCredentials(dir, cfg); err == nil {
		t.Fatal("non-private file accepted")
	}
	if err := os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*credentials){
		"wrong version":    func(v *credentials) { v.Schema = 2 },
		"empty OTP":        func(v *credentials) { v.OTP = "" },
		"invalid OTP":      func(v *credentials) { v.OTP = "not-encoded" },
		"short OTP":        func(v *credentials) { v.OTP = base32.StdEncoding.EncodeToString(make([]byte, 19)) },
		"long OTP":         func(v *credentials) { v.OTP = base32.StdEncoding.EncodeToString(make([]byte, 21)) },
		"noncanonical OTP": func(v *credentials) { v.OTP += "\n" },
		"short digest":     func(v *credentials) { v.Digest = v.Digest[:31] },
		"short salt":       func(v *credentials) { v.Salt = v.Salt[:15] },
	} {
		t.Run(name, func(t *testing.T) {
			v := valid
			change(&v)
			fixtureAuthWrite(t, file, fixtureAuthEncode(v))
			if _, err := readCredentials(dir, cfg); err == nil {
				t.Error("invalid credentials accepted")
			}
		})
	}
	fixtureAuthWrite(t, file, append(fixtureAuthEncode(valid), bytes.Repeat([]byte(" "), 4096)...))
	if _, err := readCredentials(dir, cfg); err == nil {
		t.Fatal("oversized credentials accepted")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target")
	fixtureAuthWrite(t, target, fixtureAuthEncode(valid))
	if err := os.Symlink(target, file); err != nil {
		t.Fatal(err)
	}
	if _, err := readCredentials(dir, cfg); err == nil {
		t.Fatal("credentials symlink accepted")
	}
}

func TestAuthOTPWindowFailureAndReplayAfterRestart(t *testing.T) {
	cfg := fixtureAuthConfig(Hub)
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "data")
	if err := privateDir(dir); err != nil {
		t.Fatal(err)
	}
	key := token(32)
	salt := bytes.Repeat([]byte{3}, 16)
	secret := base32.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 20))
	raw, err := json.Marshal(credentials{Schema: 1, Salt: salt, Digest: derive(key, salt), OTP: secret})
	if err != nil {
		t.Fatal(err)
	}
	state, err := encode(initial(cfg))
	if err != nil {
		t.Fatal(err)
	}
	fixtureAuthWrite(t, filepath.Join(dir, "state.json"), state)
	// Opening an invalid credential file must release any state lock so that a
	// subsequent open following a local correction succeeds.
	authFile := filepath.Join(dir, "auth.json")
	fixtureAuthWrite(t, authFile, []byte("{}"))
	if bad, err := Open(cfg, dir); err == nil {
		bad.Close()
		t.Fatal("invalid credentials accepted on open")
	}
	fixtureAuthWrite(t, authFile, raw)
	now := fixtureAuthClock().Add(29 * time.Second)
	fixtureAuthAt := func(offset int) string {
		return fixtureAuthCode(t, secret, now.Add(time.Duration(offset)*30*time.Second))
	}
	func() {
		app, err := Open(cfg, dir)
		if err != nil {
			t.Fatal(err)
		}
		defer app.Close()
		app.now = func() time.Time { return now }
		cancelled, cancel := context.WithCancel(t.Context())
		cancel()
		if app.checkLogin(cancelled, key, fixtureAuthAt(0)) {
			t.Fatal("cancelled request accepted")
		}
		for _, bad := range []string{"", "12345", fixtureAuthAt(-2), fixtureAuthAt(2)} {
			if app.checkLogin(t.Context(), key, bad) {
				t.Fatal("missing, malformed or out-of-window OTP accepted")
			}
		}
		if app.checkLogin(t.Context(), "invalid", fixtureAuthAt(0)) {
			t.Fatal("incorrect key accepted")
		}
		if !bytes.Equal(state, fixtureAuthRead(t, dir, "state.json")) {
			t.Fatal("failed login consumed an OTP")
		}
		if !app.checkLogin(t.Context(), key, fixtureAuthAt(-1)) || app.checkLogin(t.Context(), key, fixtureAuthAt(-1)) {
			t.Fatal("previous step must be accepted exactly once")
		}
		saved := app.store.path
		app.store.path = filepath.Join(dir, "missing", "state.json")
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		if app.signIn(w, r, key, fixtureAuthAt(0)) || w.Header().Get("Set-Cookie") != "" || len(app.auth.sessions) != 0 {
			t.Fatal("OTP authentication succeeded without durable replay protection")
		}
		app.store.path = saved
		if !app.checkLogin(t.Context(), key, fixtureAuthAt(0)) || !app.checkLogin(t.Context(), key, fixtureAuthAt(1)) {
			t.Fatal("current and next steps should be accepted in order")
		}
	}()
	app, err := Open(cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	now = now.Add(time.Second)
	app.now = func() time.Time { return now }
	if app.checkLogin(t.Context(), key, fixtureAuthAt(0)) || app.checkLogin(t.Context(), key, fixtureAuthAt(-1)) {
		t.Fatal("used or older step accepted after restart")
	}
	if !app.checkLogin(t.Context(), key, fixtureAuthAt(1)) {
		t.Fatal("new step rejected after restart")
	}
}

func TestAuthCapacityAndInputBounds(t *testing.T) {
	app := &App{auth: access(), now: fixtureAuthClock}
	ctx := t.Context()
	app.cred.Salt = bytes.Repeat([]byte{5}, 16)
	for _, pair := range [][2]string{{"", ""}, {strings.Repeat("k", 257), ""}, {"key", strings.Repeat("0", 13)}} {
		// The digest would match, so only the input limits should refuse it.
		app.cred.Digest = derive(pair[0], app.cred.Salt)
		if app.checkLogin(ctx, pair[0], pair[1]) {
			t.Fatal("invalid login accepted")
		}
	}
	if cap(app.auth.working) != 2 {
		t.Fatal("unexpected bound on concurrent derivations")
	}
	for range cap(app.auth.working) {
		app.auth.working <- struct{}{}
	}
	if app.checkLogin(ctx, "key", "") || len(app.auth.working) != cap(app.auth.working) {
		t.Fatal("saturated limiter did not refuse work")
	}
}

func TestLimitWindowsCapacityAndAddressScope(t *testing.T) {
	now := fixtureAuthClock()
	app := &App{auth: access(), now: func() time.Time { return now }}
	if !app.allow("first", 2, time.Minute) || !app.allow("first", 2, time.Minute) || app.allow("first", 2, time.Minute) {
		t.Fatal("wrong exact attempt bound")
	}
	if _, raw := app.auth.rates["first"]; raw {
		t.Fatal("raw peer key retained")
	}
	if !app.allow("second", 1, time.Minute) {
		t.Fatal("independent rate key blocked")
	}
	now = now.Add(time.Minute - time.Nanosecond)
	if app.allow("first", 2, time.Minute) {
		t.Fatal("window reset early")
	}
	now = now.Add(time.Nanosecond)
	if !app.allow("first", 2, time.Minute) {
		t.Fatal("window did not expire")
	}
	app.auth = access()
	for i := range 4096 {
		if !app.allow(strconv.Itoa(i), 1, time.Minute) {
			t.Fatal("rate table exhausted before capacity")
		}
	}
	if app.allow("new", 1, time.Minute) || app.allow("0", 1, time.Minute) || len(app.auth.rates) != 4096 {
		t.Fatal("active rate keys evicted at capacity")
	}
	now = now.Add(15 * time.Minute)
	if !app.allow("new", 1, time.Minute) || len(app.auth.rates) != 1 {
		t.Fatal("stale rate entries not reclaimed")
	}
	r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	r.Header.Set("X-Forwarded-For", "198.51.100.77")
	r.Header.Set("X-Real-IP", "198.51.100.77")
	for addr, want := range map[string]string{
		"192.0.2.22:8888": "192.0.2.22", "[::ffff:192.0.2.22]:9000": "192.0.2.22",
		"[2001:db8:1:2::3]:9000": "2001:db8:1:2::/64", "[2001:db8:1:2:9::1]:8000": "2001:db8:1:2::/64",
	} {
		r.RemoteAddr = addr
		if peerKey(r) != want {
			t.Error("rate key differs from the socket peer scope")
		}
	}
	r.RemoteAddr = "invalid"
	if remoteIP(r).IsValid() {
		t.Fatal("invalid socket address substituted by header data")
	}
}

func TestSessionCookieRotationAndCSRF(t *testing.T) {
	key := token(32)
	salt := bytes.Repeat([]byte{3}, 16)
	now := fixtureAuthClock()
	app := &App{auth: access(), now: func() time.Time { return now }, cred: credentials{Salt: salt, Digest: derive(key, salt)}}
	fixtureAuthLogin := func(prior *http.Cookie) *http.Cookie {
		r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		if prior != nil {
			r.AddCookie(prior)
		}
		w := httptest.NewRecorder()
		if !app.signIn(w, r, key, "") {
			t.Fatal("site sign-in failed")
		}
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatal("unexpected session cookie count")
		}
		c := cookies[0]
		if c.Name != "__Host-pathloom" || c.Domain != "" || c.Path != "/" || !c.Secure || !c.HttpOnly ||
			c.SameSite != http.SameSiteStrictMode || c.MaxAge != int(lifetime/time.Second) || !canonicalToken(c.Value, 32) {
			t.Fatal("unexpected session cookie flags, age or format")
		}
		return c
	}
	old := fixtureAuthLogin(nil)
	if _, raw := app.auth.sessions[old.Value]; raw {
		t.Fatal("raw session token retained")
	}
	r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	if _, ok := app.authenticate(r); ok {
		t.Fatal("anonymous session accepted")
	}
	r.AddCookie(old)
	s, ok := app.authenticate(r)
	if !ok || !canonicalToken(s.CSRF, 24) {
		t.Fatal("missing session or CSRF token")
	}
	r.Method = http.MethodPost
	now = now.Add(time.Minute)
	for _, token := range []string{"", "incorrect"} {
		r.Header.Set("X-CSRF-Token", token)
		if _, ok := app.authenticate(r); ok {
			t.Error("missing or invalid CSRF token accepted")
		}
	}
	if app.auth.sessions[hash(old.Value)].Seen != s.Seen {
		t.Fatal("denied write extended session")
	}
	r.Header.Set("X-CSRF-Token", s.CSRF)
	if active, ok := app.authenticate(r); !ok || active.Seen != now {
		t.Fatal("valid write did not refresh idle timer")
	}
	next := fixtureAuthLogin(old)
	if equal(old.Value, next.Value) || len(app.auth.sessions) != 1 {
		t.Fatal("old session was not replaced")
	}
	if _, ok := app.authenticate(r); ok {
		t.Fatal("replaced session remains valid")
	}
	r.Header.Del("Cookie")
	r.AddCookie(next)
	if _, ok := app.authenticate(r); ok {
		t.Fatal("old CSRF token accepted with new session")
	}
	r.Method = http.MethodGet
	if _, ok := app.authenticate(r); !ok {
		t.Fatal("new session unusable")
	}
	w := httptest.NewRecorder()
	app.signOut(w, r)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != cookieName || cookies[0].MaxAge >= 0 || cookies[0].Value != "" {
		t.Fatal("logout did not expire browser cookie")
	}
	if _, ok := app.authenticate(r); ok || len(app.auth.sessions) != 0 {
		t.Fatal("logged-out session accepted")
	}
}

func TestSessionDeadlinesAndCapacity(t *testing.T) {
	now := fixtureAuthClock()
	for _, tc := range []struct {
		name          string
		age, inactive time.Duration
		valid         bool
	}{
		{"just active", idle - time.Nanosecond, idle - time.Nanosecond, true},
		{"idle boundary", idle, idle, false},
		{"just under total", lifetime - time.Nanosecond, time.Second, true},
		{"total boundary", lifetime, time.Second, false},
		{"clock rollback", time.Minute, -time.Second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{auth: access(), now: fixtureAuthClock}
			id := token(32)
			app.auth.sessions[hash(id)] = session{Created: now.Add(-tc.age), Seen: now.Add(-tc.inactive), CSRF: token(24)}
			r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
			r.AddCookie(sessionCookie(id, 60))
			if _, ok := app.authenticate(r); ok != tc.valid {
				t.Fatal("incorrect boundary decision")
			}
			if _, present := app.auth.sessions[hash(id)]; present != tc.valid {
				t.Fatal("expired session was not discarded")
			}
		})
	}
	key := token(32)
	salt := bytes.Repeat([]byte{4}, 16)
	app := &App{auth: access(), now: fixtureAuthClock, cred: credentials{Salt: salt, Digest: derive(key, salt)}}
	for i := range 64 {
		app.auth.sessions[strconv.Itoa(i)] = session{Created: now, Seen: now}
	}
	r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	w := httptest.NewRecorder()
	if app.signIn(w, r, key, "") || w.Header().Get("Set-Cookie") != "" || len(app.auth.sessions) != 64 {
		t.Fatal("active sessions evicted at capacity")
	}
	app.auth.sessions["0"] = session{Created: now.Add(-idle), Seen: now.Add(-idle)}
	if !app.signIn(w, r, key, "") || len(app.auth.sessions) != 64 {
		t.Fatal("expired slot was not reclaimed")
	}
}
