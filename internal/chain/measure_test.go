package chain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMeasurementLifecycle(t *testing.T) {
	h := labApp(t, labConfig(Hub))
	a := syntheticAuth(h)
	if w := browserRequest(h, "/api/measurement", "{}"); w.Code != 401 {
		t.Fatal("anonymous creation")
	}
	if w := browserRequest(labApp(t, labConfig(Site)), "/measure", ""); w.Code != 404 {
		t.Fatal("site offered a hub test")
	}
	w := browserRequest(h, "/api/measurement", "{}", a)
	var v struct {
		URL   string `json:"url"`
		Ends  int64  `json:"ends"`
		Image string `json:"image"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Image) < 100 || !strings.HasPrefix(v.URL, "https://127.0.0.1:18443/measure#") {
		t.Fatal("invitation failed")
	}
	_, code, _ := strings.Cut(v.URL, "#")
	body, _ := json.Marshal(sampleInput{code})
	if w := browserRequest(h, "/measure/sample", string(body), func(r *http.Request) { r.Header.Set("Origin", "https://other.example.test") }); w.Code != 403 {
		t.Fatal("foreign origin allowed")
	}
	if w := browserRequest(h, "/api/state", "", a); strings.Contains(w.Body.String(), code) {
		t.Fatal("invite retained in snapshot")
	}
	got := browserRequest(h, "/measure/sample", string(body))
	if got.Code != 200 || got.Body.Len() != sampleSize {
		t.Fatal("sample size or status")
	}
	if replay := browserRequest(h, "/measure/sample", string(body)); replay.Code != 401 {
		t.Fatal("replayed sample")
	}
	b, _ := json.Marshal(finishInput{code, "wrong", 40})
	if bad := browserRequest(h, "/measure/finish", string(b)); bad.Code != 400 {
		t.Fatal("invalid digest accepted")
	}
	digest := sha256.Sum256(got.Body.Bytes())
	b, _ = json.Marshal(finishInput{code, hex.EncodeToString(digest[:]), 40})
	if ok := browserRequest(h, "/measure/finish", string(b)); ok.Code != 200 {
		t.Fatal("valid result rejected")
	}
	if replay := browserRequest(h, "/measure/finish", string(b)); replay.Code != 401 {
		t.Fatal("replayed result")
	}
	status := h.measurements.view(h.now())
	if status.Bytes != sampleSize || status.Status != "verified" || status.Elapsed != 40 || status.Ends != status.Received+600 {
		t.Error("receipt")
	}
	if h.measurements.view(time.Unix(status.Ends, 0)).Status != "idle" {
		t.Fatal("result retained")
	}
	if len(h.store.view().Events) != 0 || h.store.view().Version != 1 || len(h.store.view().Grants) != 0 {
		t.Fatal("test touched persistent state")
	}
}
func TestMeasurementConsumption(t *testing.T) {
	var m measurementSlot
	now := time.Now()
	invite, e := m.issue("https://hub.example.test", now)
	if e != nil {
		t.Fatal(e)
	}
	_, code, _ := strings.Cut(invite["url"].(string), "#")
	if _, e = m.sample(code, now.Add(5*time.Minute)); e != errCredential {
		t.Fatal("expired invitation accepted")
	}
	next, _ := m.issue("https://hub.example.test", now)
	_, code, _ = strings.Cut(next["url"].(string), "#")
	var wg sync.WaitGroup
	var n atomic.Int32
	for range 10 {
		wg.Go(func() {
			if _, err := m.sample(code, now); err == nil {
				n.Add(1)
			}
		})
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatal("concurrent replay")
	}
	m.cancel()
	if m.view(now).Status != "idle" || m.secretHash != "" || m.digest != "" {
		t.Fatal("cancellation")
	}
}
