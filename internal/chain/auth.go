package chain

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)

const (
	cookieName = "__Host-pathloom"
	lifetime   = 8 * time.Hour
	idle       = 20 * time.Minute
)

type credentials struct {
	Schema int    `json:"schema"`
	Salt   []byte `json:"salt"`
	Digest []byte `json:"digest"`
	OTP    string `json:"otp,omitempty"`
}

func derive(key string, salt []byte) []byte {
	return argon2.IDKey([]byte(key), salt, 3, 64*1024, 1, 32)
}
func equal(a, b string) bool {
	return a != "" && b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

type session struct {
	CSRF     string
	Created  time.Time
	Seen     time.Time
	Subject  string
	Revision uint64
}
type bucket struct {
	Start time.Time
	Count int
}
type controls struct {
	mu       sync.Mutex
	sessions map[string]session
	rates    map[string]bucket
	working  chan struct{}
}

func access() *controls {
	return &controls{sessions: map[string]session{}, rates: map[string]bucket{}, working: make(chan struct{}, 2)}
}

// Limiting uses the actual peer address. No proxy headers are trusted. Map
// entries expire, and new keys are refused at capacity instead of evicting
// existing limits.
func (a *App) allow(key string, n int, d time.Duration) bool {
	ctrl := a.auth
	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	now := a.now()
	key = hash(key)
	b, ok := ctrl.rates[key]
	if !ok && len(ctrl.rates) >= 4096 {
		for k, s := range ctrl.rates {
			if now.Sub(s.Start) >= 15*time.Minute {
				delete(ctrl.rates, k)
			}
		}
		if len(ctrl.rates) >= 4096 {
			return false
		}
	}
	if !ok || now.Before(b.Start) || now.Sub(b.Start) >= d {
		b = bucket{Start: now}
	}
	if b.Count >= n {
		return false
	}
	b.Count++
	ctrl.rates[key] = b
	return true
}
func remoteIP(r *http.Request) netip.Addr {
	a, e := netip.ParseAddrPort(r.RemoteAddr)
	if e != nil {
		return netip.Addr{}
	}
	return a.Addr().Unmap()
}
func peerKey(r *http.Request) string {
	ip := remoteIP(r)
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}
func (a *App) checkLogin(ctx context.Context, key, code string) bool {
	return a.verifyLogin(ctx, key, code, a.cred, a.cfg.RequireOTP, func(tick int64) bool {
		return a.store.update(func(d *database) error {
			if ctx.Err() != nil || (d.OTPTag == hash(string(a.cred.Salt)) && tick <= d.LastOTP) {
				return errCredential
			}
			d.LastOTP = tick
			d.OTPTag = hash(string(a.cred.Salt))
			return nil
		}) == nil
	})
}

// All console identities share the same work limits and verification policy.
// The caller commits a successful time step to that identity's own history.
func (a *App) verifyLogin(ctx context.Context, key, code string, cred credentials, requireOTP bool, record func(int64) bool) bool {
	if ctx.Err() != nil || len(key) < 1 || len(key) > 256 || len(code) > 12 {
		return false
	}
	select {
	case a.auth.working <- struct{}{}:
		defer func() { <-a.auth.working }()
	case <-ctx.Done():
		return false
	default:
		return false
	}
	if subtle.ConstantTimeCompare(derive(key, cred.Salt), cred.Digest) != 1 || ctx.Err() != nil {
		return false
	}
	if !requireOTP {
		return true
	}
	if len(code) != 6 {
		return false
	}
	// Accept one time step of clock skew. A step can be used only once, even
	// across a restart, and is recorded before a session is granted.
	now := a.now()
	step := now.Unix() / 30
	for _, offset := range []int64{0, -1, 1} {
		tick := step + offset
		expected, e := totp.GenerateCode(cred.OTP, time.Unix(tick*30, 0))
		if e != nil || !equal(code, expected) {
			continue
		}
		return record(tick)
	}
	return false
}
func expired(s session, now time.Time) bool {
	return now.Before(s.Seen) || now.Sub(s.Seen) >= idle || now.Sub(s.Created) >= lifetime
}
func sessionCookie(id string, age int) *http.Cookie {
	return &http.Cookie{
		Name: cookieName, Value: id, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: age,
	}
}
func (a *App) signIn(w http.ResponseWriter, r *http.Request, key, otp string) bool {
	subject, revision, ok := a.loginSubject(r.Context(), key, otp)
	if !ok {
		return false
	}
	c := a.auth
	c.mu.Lock()
	defer c.mu.Unlock()
	now := a.now()
	for id, s := range c.sessions {
		if expired(s, now) {
			delete(c.sessions, id)
		}
	}
	if len(c.sessions) >= 64 {
		return false
	}
	if old, e := r.Cookie(cookieName); e == nil {
		delete(c.sessions, hash(old.Value))
	}
	id := token(32)
	c.sessions[hash(id)] = session{CSRF: token(24), Created: now, Seen: now, Subject: subject, Revision: revision}
	http.SetCookie(w, sessionCookie(id, int(lifetime/time.Second)))
	return true
}
func (a *App) authenticate(r *http.Request) (session, bool) {
	c, e := r.Cookie(cookieName)
	if e != nil || len(c.Value) != 43 {
		return session{}, false
	}
	k := hash(c.Value)
	a.auth.mu.Lock()
	defer a.auth.mu.Unlock()
	s, ok := a.auth.sessions[k]
	if !ok {
		return session{}, false
	}
	now := a.now()
	if expired(s, now) {
		delete(a.auth.sessions, k)
		return session{}, false
	}
	if r.Method != "GET" && !equal(s.CSRF, r.Header.Get("X-CSRF-Token")) {
		return session{}, false
	}
	// A status-only poll must not keep an idle console unlocked.
	if r.Method != "GET" || (r.URL.Path != "/api/live" && r.URL.Path != "/api/nodes/summary" && r.URL.Path != "/api/session") {
		s.Seen = now
		a.auth.sessions[k] = s
	}
	return s, true
}
func (a *App) signOut(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie(cookieName); e == nil {
		a.auth.mu.Lock()
		delete(a.auth.sessions, hash(c.Value))
		a.auth.mu.Unlock()
	}
	http.SetCookie(w, sessionCookie("", -1))
}
func readCredentials(dir string, c Config) (credentials, error) {
	var v credentials
	path := filepath.Join(dir, "auth.json")
	info, e := os.Lstat(path)
	if e != nil || info.Mode().Perm()&0077 != 0 {
		return v, errors.New("missing or non-private credentials")
	}
	b, e := readLimited(path, 4096)
	if e != nil || decode(b, &v) != nil {
		return v, errors.New("authentication settings inconsistent")
	}
	return v, v.validate(c.RequireOTP)
}

func (v credentials) validate(requireOTP bool) error {
	if v.Schema != 1 || len(v.Digest) != 32 || len(v.Salt) != 16 || requireOTP != (v.OTP != "") {
		return errors.New("authentication settings inconsistent")
	}
	if requireOTP {
		decoded, decodeErr := base32.StdEncoding.DecodeString(v.OTP)
		if decodeErr != nil || len(decoded) != 20 || base32.StdEncoding.EncodeToString(decoded) != v.OTP {
			return errors.New("invalid second factor length")
		}
		if _, e := totp.GenerateCode(v.OTP, time.Now()); e != nil {
			return errors.New("invalid second factor")
		}
	}
	return nil
}
func writeNew(path string, write func(io.Writer) error) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	err := write(f)
	if err == nil {
		err = f.Sync()
	}
	if e = f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// Init creates an owner-only handover bundle outside the service directory.
// For recovery the server must be stopped; existing device grants are retained.
func Init(c Config, dir, bundle string, reset bool) error {
	if e := c.validate(); e != nil {
		return e
	}
	if e := privateDir(dir); e != nil {
		return e
	}
	if e := checkBundle(dir, bundle); e != nil {
		return e
	}
	var v *vault
	if reset {
		var e error
		v, e = openVault(dir, c)
		if e != nil {
			return e
		}
		defer v.lock.Close()
	} else {
		entries, e := os.ReadDir(dir)
		if e != nil || len(entries) != 0 {
			return errors.New("refusing to overwrite a nonempty directory")
		}
	}
	if e := os.Mkdir(bundle, 0700); e != nil {
		return fmt.Errorf("use a new bundle directory: %w", e)
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	key := token(32)
	cr := credentials{Schema: 1, Digest: derive(key, salt), Salt: salt}
	if c.RequireOTP {
		secret, e := totp.Generate(totp.GenerateOpts{Issuer: "Pathloom", AccountName: c.Hosts[0], SecretSize: 20})
		if e != nil {
			return e
		}
		cr.OTP = secret.Secret()
		im, e := secret.Image(400, 400)
		if e != nil {
			return e
		}
		if e = writeNew(filepath.Join(bundle, "authenticator.png"), func(w io.Writer) error { return png.Encode(w, im) }); e != nil {
			return e
		}
	}
	if e := writeNew(filepath.Join(bundle, "admin.txt"), func(w io.Writer) error { _, e := fmt.Fprintln(w, key); return e }); e != nil {
		return e
	}
	if !reset {
		if !c.ACME {
			if e := issueLocalCert(dir, bundle, c.Hosts); e != nil {
				return e
			}
		}
		b, e := encode(initial(c))
		if e != nil {
			return e
		}
		if e = atomicFile(filepath.Join(dir, "state.json"), b); e != nil {
			return e
		}
	}
	b, e := json.Marshal(cr)
	if e != nil {
		return e
	}
	if e = atomicFile(filepath.Join(dir, "auth.json"), b); e != nil {
		return e
	}
	// The OTP counter is scoped by the salt. Replacing the credential file is
	// the sole commit point of a reset; no second database write is necessary.
	return nil
}

func checkBundle(dir, bundle string) error {
	if !filepath.IsAbs(bundle) || filepath.Clean(bundle) != bundle {
		return errors.New("use a separate new absolute handover directory")
	}
	realDir, e := filepath.EvalSymlinks(dir)
	if e != nil {
		return e
	}
	parent, e := filepath.EvalSymlinks(filepath.Dir(bundle))
	if e != nil {
		return e
	}
	destination := filepath.Join(parent, filepath.Base(bundle))
	if rel, e := filepath.Rel(realDir, destination); e != nil || filepath.IsLocal(rel) {
		return errors.New("handover cannot be stored in the service directory")
	}
	return nil
}
