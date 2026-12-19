package chain

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHandoffBoundOnce(t *testing.T) {
	a := labApp(t, webConfigForTest(t, Hub))
	c, key := createTestClient(t, a, 4096)
	if a.offerMobile(c, key) != nil {
		t.Fatal("private cert delivery allowed")
	}
	a.cfg.ACME = true // exercise the public-cert-only gate without contacting a CA
	transfer := a.offerMobile(c, key)
	if transfer == nil {
		t.Fatal("no offer")
	}
	link := transfer["url"].(string)
	if strings.Contains(link, c.ID) || strings.Contains(link, key) {
		t.Fatal("credential in ephemeral URL")
	}
	packed, _ := json.Marshal(a.snapshot("session"))
	if bytes.Contains(packed, []byte(link)) || bytes.Contains(packed, []byte(key)) {
		t.Fatal("offer leaked into snapshot")
	}
	payload, _ := a.profileData(c, key, "shadowrocket")
	fetch := func(header string) bool {
		r := httptest.NewRequest(http.MethodGet, link, nil)
		if header != "" {
			r.Header.Set(header, "prefetch")
		}
		w := httptest.NewRecorder()
		a.redeemMobile(w, r)
		if w.Code == 200 {
			if !bytes.Equal(w.Body.Bytes(), payload) || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Disposition"), "Pathloom.conf") {
				t.Error("download contents or cache control")
			}
			return true
		}
		if w.Code != 404 || bytes.Contains(w.Body.Bytes(), []byte(key)) {
			t.Error("denial body")
		}
		return false
	}
	for _, h := range []string{"Purpose", "Range", "Origin", "Cookie", "Authorization"} {
		if fetch(h) {
			t.Fatal("unsafe handoff")
		}
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if fetch("") {
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 || fetch("") {
		t.Fatal("handoff was not single-use")
	}
}
func TestHandoffExpirationRevocationAndChange(t *testing.T) {
	for _, what := range []string{"timeout", "rollback", "revoke", "rotate", "edit", "cleanup", "other grant"} {
		t.Run(what, func(t *testing.T) {
			a := labApp(t, webConfigForTest(t, Hub))
			a.cfg.ACME = true
			now := time.Now()
			a.now = func() time.Time { return now }
			c, key := createTestClient(t, a, 1024)
			link := a.offerMobile(c, key)["url"].(string)
			switch what {
			case "timeout":
				now = now.Add(120 * time.Second)
			case "rollback":
				now = now.Add(-time.Minute)
			case "cleanup":
				a.transfers.expire(now.Unix()+120, "")
			case "other grant":
				createTestClient(t, a, 4096)
			case "edit":
				_, _, e := a.manageClient(clientChange{Version: a.store.view().Version, ID: c.ID, Days: 1, Target: managed, Domains: []string{approvedHost}, Limit: 2048, Name: "edited"}, "save")
				if e != nil {
					t.Fatal(e)
				}
			default:
				_, _, e := a.manageClient(clientChange{ID: c.ID, Version: a.store.view().Version}, what)
				if e != nil {
					t.Fatal(e)
				}
			}
			r := httptest.NewRequest(http.MethodGet, link, nil)
			w := httptest.NewRecorder()
			a.redeemMobile(w, r)
			if w.Code != 404 || strings.Contains(w.Body.String(), key) {
				t.Fatal("unavailable transfer was delivered")
			}
		})
	}
}
func TestTransferCannotCreateIneligibleGrant(t *testing.T) {
	a := labApp(t, webConfigForTest(t, Site))
	auth := syntheticAuth(a)
	payload, _ := json.Marshal(clientChange{Version: a.store.view().Version, MobileHandoff: true, Days: 1, Target: managed, Domains: []string{approvedHost}, Limit: 1024, Name: "invalid"})
	if browserRequest(a, "/api/client/save", string(payload), auth).Code != 400 || len(a.store.view().Clients) != 0 {
		t.Fatal("unexpected grant")
	}
}
