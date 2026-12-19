package chain

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func labObserver(t *testing.T) (*App, string) {
	t.Helper()
	d := t.TempDir()
	if err := os.Chmod(d, 0700); err != nil {
		t.Fatal(err)
	}
	c := labConfig(Site)
	c.Report = filepath.Join(d, "report.json")
	c.OptionalChecks = []choice{{"alpha", "Alpha"}, {"beta", "Beta"}}
	if err := os.WriteFile(c.Report, []byte(`{"schema":1,"checks":[{"id":"alpha","status":"review","summary":"example"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	return labApp(t, c), filepath.Join(d, "check-options.json")
}
func TestObservationAuthorization(t *testing.T) {
	a, path := labObserver(t)
	expected := a.store.view()
	auth := syntheticAuth(a)
	body := `{"revision":0,"disabled":["alpha"]}`
	if w := browserRequest(a, "/api/observations", body); w.Code != 401 {
		t.Fatal("anonymous write")
	}
	hub := labApp(t, labConfig(Hub))
	if w := browserRequest(hub, "/api/observations", body, syntheticAuth(hub)); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if a.observationView(0, true).Applied != true {
		t.Fatal("initial state")
	}
	for _, invalid := range []string{
		`{"revision":0,"disabled":["unlisted"]}`, `{"revision":0,"disabled":["beta","beta"]}`,
		`{"revision":0}`, `{"disabled":[]}`, `{"revision":0,"disabled":[null]}`, `{"revision":0,"disabled":[],"file":"other"}`,
	} {
		if w := browserRequest(a, "/api/observations", invalid, auth); w.Code != 400 {
			t.Fatal(w.Code, invalid)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unexpected file")
	}
	if w := browserRequest(a, "/api/observations", body, auth); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	state := a.observationView(0, true)
	if !state.Ready || state.Applied || state.Settings.Revision != 1 {
		t.Fatal("wrong observed revision")
	}
	if w := browserRequest(a, "/api/observations", body, auth); w.Code != 409 {
		t.Fatal("stale revision accepted")
	}
	if info, e := os.Lstat(path); e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("non-private settings")
	}
	if err := os.WriteFile(a.cfg.Report, []byte(`{"schema":1,"revision":1,"checks":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := a.snapshot("test")
	if !s["observations"].(*observationView).Applied {
		t.Fatal("acknowledgement missing")
	}
	if err := a.selectChecks(1, []string{}); err != nil {
		t.Fatal(err)
	}
	b, e := os.ReadFile(path)
	if e != nil || !bytes.Contains(b, []byte(`"disabled":[]`)) {
		t.Fatal("empty selection encoding")
	}
	if a.store.view() != expected {
		t.Fatal("a preference write changed network state")
	}
}
func TestObservationCannotRedirectWrites(t *testing.T) {
	a, options := labObserver(t)
	victim := filepath.Join(filepath.Dir(options), "other")
	if e := os.WriteFile(victim, []byte("preserve"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(victim, options); e != nil {
		t.Fatal(e)
	}
	if e := a.selectChecks(0, []string{"alpha"}); e != errInternal {
		t.Fatal("followed symlink")
	}
	if a.observationView(1, true).Ready {
		t.Fatal("untrusted preferences marked ready")
	}
	b, e := os.ReadFile(victim)
	if e != nil || string(b) != "preserve" {
		t.Fatal("unexpected write")
	}
}
func TestObservationConfigAndConcurrency(t *testing.T) {
	a, path := labObserver(t)
	bad := a.cfg
	bad.Role = Hub
	bad.RequireOTP = true
	if bad.validate() == nil {
		t.Fatal("hub accepted observation control")
	}
	bad = a.cfg
	bad.OptionalChecks = []choice{{"alpha", "One"}, {"alpha", "Two"}}
	if bad.validate() == nil {
		t.Fatal("duplicate id")
	}
	var writes atomic.Int32
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if a.selectChecks(0, []string{"beta"}) == nil {
				writes.Add(1)
			}
		})
	}
	group.Wait()
	if writes.Load() != 1 {
		t.Fatal("lost updates")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result observationSettings
	if json.Unmarshal(raw, &result) != nil || result.Revision != 1 {
		t.Fatal("invalid atomic write")
	}
}
