package chain

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"image/png"
	"net/http"
	"sync"
	"time"
)

// One invite per hub. The short-lived capability cannot select a destination,
// read the catalog, obtain admin access or open an arbitrary connection.
const sampleSize = 128 * 1024

type measurement struct {
	Status   string `json:"status"`
	Ends     int64  `json:"ends"`
	Received int64  `json:"received,omitempty"`
	Elapsed  int64  `json:"elapsed,omitempty"`
	Bytes    int    `json:"bytes,omitempty"`
}
type measurementSlot struct {
	mu         sync.Mutex
	item       measurement
	secretHash string
	digest     string
}
type sampleInput struct {
	Code string `json:"code"`
}
type finishInput struct {
	Code    string `json:"code"`
	Digest  string `json:"digest"`
	Elapsed int64  `json:"elapsed"`
}

func (m *measurementSlot) clear(now time.Time) {
	if m.item.Ends <= now.Unix() {
		m.item = measurement{Status: "idle"}
		m.secretHash = ""
		m.digest = ""
	}
}
func (m *measurementSlot) view(now time.Time) measurement {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clear(now)
	return m.item
}
func (m *measurementSlot) issue(origin string, now time.Time) (map[string]any, error) {
	key := token(24)
	url := origin + "/measure#" + key
	img, e := qr.Encode(url, qr.M, qr.Auto)
	if e != nil {
		return nil, errInternal
	}
	pic, e := barcode.Scale(img, 320, 320)
	if e != nil {
		return nil, errInternal
	}
	var buf bytes.Buffer
	if png.Encode(&buf, pic) != nil {
		return nil, errInternal
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.item = measurement{Status: "ready", Ends: now.Unix() + 300}
	m.secretHash = hash(key)
	m.digest = ""
	return map[string]any{"url": url, "ends": m.item.Ends, "image": base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
}
func (m *measurementSlot) cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.item = measurement{Status: "idle"}
	m.secretHash = ""
	m.digest = ""
}
func (m *measurementSlot) sample(code string, now time.Time) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clear(now)
	if m.item.Status != "ready" || !equal(m.secretHash, hash(code)) {
		return nil, errCredential
	}
	raw := make([]byte, sampleSize)
	rand.Read(raw)
	digest := sha256.Sum256(raw)
	m.digest = hex.EncodeToString(digest[:])
	m.item.Status = "sent"
	return raw, nil
}
func (m *measurementSlot) finish(in finishInput, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clear(now)
	if m.item.Status != "sent" || !equal(m.secretHash, hash(in.Code)) {
		return errCredential
	}
	if in.Elapsed < 1 || in.Elapsed > 300000 || !equal(in.Digest, m.digest) {
		return errInvalid
	}
	m.secretHash = ""
	m.digest = ""
	m.item = measurement{Status: "verified", Ends: now.Unix() + 600, Received: now.Unix(), Bytes: sampleSize, Elapsed: in.Elapsed}
	return nil
}
func (a *App) measure(w http.ResponseWriter, r *http.Request) {
	if a.cfg.Role != Hub || r.Method != "POST" || r.Header.Get("Origin") != "https://"+r.Host || http.NewCrossOriginProtection().Check(r) != nil {
		fail(w, 403, errDenied)
		return
	}
	if !a.allow("test:"+peerKey(r), 20, time.Minute) {
		fail(w, 429, errors.New("请稍后重试"))
		return
	}
	switch r.URL.Path {
	case "/measure/sample":
		var in sampleInput
		if parse(r, &in) != nil || len(in.Code) != 32 {
			reject(w, errInvalid)
			return
		}
		b, e := a.measurements.sample(in.Code, a.now())
		if e != nil {
			reject(w, e)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment")
		w.WriteHeader(200)
		_, _ = w.Write(b)
	case "/measure/finish":
		var in finishInput
		if parse(r, &in) != nil {
			reject(w, errInvalid)
			return
		}
		if e := a.measurements.finish(in, a.now()); e != nil {
			reject(w, e)
			return
		}
		send(w, 200, map[string]bool{"ok": true})
	default:
		fail(w, 404, errCatalog)
	}
}
