package chain

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wxen/pathloom-chain/lanlink"
)

// In-process fixtures only. The site worker below receives tasks and returns
// synthetic views. No external endpoint, system network or device is used.
type lanTestClient struct {
	app   *App
	owner memberAuth
	key   map[string]string
}

func prepareLAN(t *testing.T, app *App, dir string) lanTestClient {
	t.Helper()
	client := lanTestClient{app: app, owner: syntheticAuth(app), key: map[string]string{}}
	var seats []lanRegistration
	for _, id := range []string{"studio", "archive", "workshop"} {
		key := token(32)
		client.key[id] = key
		seats = append(seats, lanRegistration{ID: id, Name: "Test " + id, Digest: hash(key), Write: id != "archive"})
	}
	raw, err := json.Marshal(map[string]any{"schema": 1, "sites": seats})
	if err != nil || os.WriteFile(filepath.Join(dir, "lan.v1.json"), raw, 0600) != nil || app.initLAN(dir) != nil || !app.lanAvailable() {
		t.Fatal("LAN test registration")
	}
	return client
}

func lanTestView(site string) lanlink.View {
	return lanlink.View{
		Site: site, Version: 1, AppliedVersion: 1, CanPublish: true, TrunkConnected: true,
		Ports: []lanlink.PortView{
			{Port: "1", Active: true, Exits: []string{"direct", "assigned"}, Device: lanlink.Device{Exit: "assigned", Services: []string{"web"}, Domains: []string{}}},
			{Port: "6", Active: false, Exits: []string{"direct"}, Device: lanlink.Device{Exit: "direct", Services: []string{}, Domains: []string{"custom.example.org"}}},
		},
		Catalog:    []lanlink.Service{{ID: "web", Name: "Site", Domains: []string{"web.example.org"}}},
		Extensions: []lanlink.Service{{ID: "files", Name: "Files", Domains: []string{"files.example.org"}}},
	}
}

func (c lanTestClient) sites(t *testing.T) []lanStatus {
	t.Helper()
	var data struct {
		Sites []lanStatus `json:"sites"`
	}
	accessRequest(t, c.app, c.owner, "/api/lan/sites", nil, 200, &data)
	return data.Sites
}

func TestLANConfiguredHubStartup(t *testing.T) {
	// Exercise Open's initialization order with a complete synthetic hub.
	// LAN registration depends on nodes already being available.
	template, _ := nodeFixture(t)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "state")
	if err = Init(template.cfg, dir, filepath.Join(parent, "owner"), false); err != nil {
		t.Fatal(err)
	}
	prepareLAN(t, template, dir)
	app, err := Open(template.cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	var who sessionView
	accessRequest(t, app, syntheticAuth(app), "/api/session", nil, 200, &who)
	if !who.LANAvailable || !who.CanManageAccess || who.Role != ownerID {
		t.Fatal("configured hub missed owner capabilities")
	}
}

func TestLANRegistrationAndRoles(t *testing.T) {
	app, dir := nodeFixture(t)
	if app.initLAN(dir) != nil || app.lanAvailable() {
		t.Fatal("unregistered hub enabled")
	}
	owner := syntheticAuth(app)
	var who sessionView
	accessRequest(t, app, owner, "/api/session", nil, 200, &who)
	if who.LANAvailable {
		t.Fatal("unregistered session advertised a gateway")
	}
	accessRequest(t, app, owner, "/lan", nil, 404, nil)
	accessRequest(t, app, owner, "/api/lan/sites", nil, 403, nil)
	c := prepareLAN(t, app, dir)
	accessRequest(t, app, c.owner, "/api/session", nil, 200, &who)
	if !who.LANAvailable || who.Role != ownerID {
		t.Fatal("registered owner session")
	}
	for _, path := range []string{"/lan", "/lan.css", "/lan.js"} {
		result := browserRequest(app, path, "", c.owner)
		if result.Code != 200 || result.Body.Len() == 0 || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("owner console asset %s", path)
		}
	}
	registered := c.sites(t)
	if len(registered) != 3 {
		t.Fatal("unexpected number of sites")
	}
	for i, id := range []string{"archive", "studio", "workshop"} {
		if registered[i] != (lanStatus{ID: id, Name: "Test " + id}) {
			t.Fatal("newly registered sites should be offline")
		}
	}
	_, item, _ := issueTest(t, app.nodes, "Assigned only", "device", "MATCH,REJECT", 100)
	view := lanTestView("studio")
	for _, role := range []string{viewerRole, operatorRole} {
		account := enrollTest(t, app, c.owner, "Test "+role, role, item)
		actor := signInTest(t, app, account, role)
		res := browserRequest(app, "/lan", "", actor)
		if res.Code != 303 || res.Header().Get("Location") != "/nodes" {
			t.Fatalf("%s navigation", role)
		}
		accessRequest(t, app, actor, "/api/lan/sites", nil, 403, nil)
		accessRequest(t, app, actor, "/api/lan/state", lanlink.Input{Site: view.Site}, 403, nil)
		accessRequest(t, app, actor, "/api/lan/save", lanlink.Input{Site: view.Site, Version: 1, Port: "1", Device: &view.Ports[0].Device}, 403, nil)
		for _, action := range []string{"publish", "undo"} {
			accessRequest(t, app, actor, "/api/lan/"+action, lanlink.Input{Site: view.Site, Version: 1, Confirm: true}, 403, nil)
		}
		accessRequest(t, app, actor, "/api/nodes/summary", nil, 200, nil)
	}
}

func (c lanTestClient) exchange(p lanlink.Poll) *httptest.ResponseRecorder {
	data, err := json.Marshal(p)
	if err != nil {
		panic("fixture encoding")
	}
	req := httptest.NewRequest(http.MethodPost, "/link/lan", bytes.NewReader(data))
	req.Host = c.app.cfg.Listen
	req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key[p.Site])
	rec := httptest.NewRecorder()
	c.app.ServeHTTP(rec, req)
	return rec
}

func (c lanTestClient) poll(site string, writable bool) <-chan *httptest.ResponseRecorder {
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		result <- c.exchange(lanlink.Poll{Schema: lanlink.WireVersion, Site: site, CanWrite: writable})
	}()
	synctest.Wait()
	return result
}

func (c lanTestClient) call(action string, in lanlink.Input) <-chan *httptest.ResponseRecorder {
	data, err := json.Marshal(in)
	if err != nil {
		panic("fixture encoding")
	}
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- browserRequest(c.app, "/api/lan/"+action, string(data), c.owner) }()
	synctest.Wait()
	return result
}

func pollResponse(t *testing.T, site string, w *httptest.ResponseRecorder) *lanlink.Task {
	t.Helper()
	var result lanlink.Response
	if w.Code != 200 || decode(w.Body.Bytes(), &result) != nil || result.Site != site || result.Schema != lanlink.WireVersion {
		t.Fatalf("unexpected connector response %d", w.Code)
	}
	return result.Task
}

func (c lanTestClient) roundTrip(t *testing.T, action string, input lanlink.Input, write bool, code int, view *lanlink.View, wantStatus int) lanlink.View {
	t.Helper()
	waiting := c.poll(input.Site, write)
	owner := c.call(action, input)
	task := pollResponse(t, input.Site, <-waiting)
	if task == nil || !lanlink.Marker(task.ID) || task.Action != action || task.Expires <= c.app.now().Unix() || !reflect.DeepEqual(task.Input, input) {
		t.Fatalf("incorrect task for %s", action)
	}
	ack := c.exchange(lanlink.Poll{Schema: lanlink.WireVersion, Site: input.Site, CanWrite: write, Result: &lanlink.Result{ID: task.ID, Status: code, View: view}})
	if pollResponse(t, input.Site, ack) != nil {
		t.Fatal("reply carried another command")
	}
	synctest.Wait()
	res := <-owner
	if res.Code != wantStatus {
		t.Fatalf("%s result %d expected %d", action, res.Code, wantStatus)
	}
	var result lanlink.View
	if wantStatus == 200 && (decode(res.Body.Bytes(), &result) != nil || !result.Valid(input.Site)) {
		t.Fatalf("unexpected %s snapshot", action)
	}
	return result
}

func withLAN(t *testing.T, test func(*testing.T, lanTestClient)) {
	t.Helper()
	app, dir := nodeFixture(t)
	synctest.Test(t, func(t *testing.T) {
		c := prepareLAN(t, app, dir)
		test(t, c)
	})
}

func TestLANOwnerRoundTrips(t *testing.T) {
	withLAN(t, func(t *testing.T, c lanTestClient) {
		v := lanTestView("studio")
		original := lanTestView(v.Site)
		state := lanlink.Input{Site: v.Site}
		got := c.roundTrip(t, "state", state, true, 200, &v, 200)
		if !reflect.DeepEqual(got, v) {
			t.Fatal("state mismatch")
		}
		entries := c.sites(t)
		if !entries[1].Online || !entries[1].CanWrite || entries[0].Online || entries[2].Online {
			t.Fatal("site status mixed")
		}
		v.Ports[0].Device = lanlink.Device{Exit: "direct", Services: []string{}, Domains: []string{"files.example.org"}}
		edit := lanlink.Input{Site: v.Site, Port: "1", Version: v.Version, Device: &v.Ports[0].Device}
		v.Version++
		v.Previous = true
		got = c.roundTrip(t, "save", edit, true, 200, &v, 200)
		if got.AppliedVersion != original.AppliedVersion || !reflect.DeepEqual(got, v) || !reflect.DeepEqual(got.Ports[1], original.Ports[1]) {
			t.Fatal("save should affect only the chosen draft")
		}
		publish := lanlink.Input{Site: v.Site, Version: v.Version, Confirm: true}
		v.AppliedVersion = v.Version
		got = c.roundTrip(t, "publish", publish, true, 200, &v, 200)
		if !reflect.DeepEqual(got, v) {
			t.Fatal("publish result mismatch")
		}
		undo := lanlink.Input{Site: v.Site, Version: v.Version, Confirm: true}
		v.Version++
		v.Ports = original.Ports
		got = c.roundTrip(t, "undo", undo, true, 200, &v, 200)
		if got.Version != 3 || got.AppliedVersion != 2 || !reflect.DeepEqual(got.Ports, original.Ports) {
			t.Fatal("undo must not publish")
		}
		c.roundTrip(t, "save", edit, true, 409, nil, 409)
		c.roundTrip(t, "save", edit, true, 200, &v, 502)
		c.roundTrip(t, "publish", lanlink.Input{Site: v.Site, Version: v.Version, Confirm: true}, true, 200, &v, 502)
		last := c.roundTrip(t, "state", state, true, 200, &v, 200)
		if !reflect.DeepEqual(last, v) {
			t.Fatal("state read after conflict")
		}
	})
}

func TestLANReadOnlyPairing(t *testing.T) {
	withLAN(t, func(t *testing.T, c lanTestClient) {
		for _, pair := range []struct {
			site     string
			writable bool
		}{
			{"archive", true}, // Hub grants read access only.
			{"studio", false}, // The local end is configured read-only.
		} {
			v := lanTestView(pair.site)
			got := c.roundTrip(t, "state", lanlink.Input{Site: v.Site}, pair.writable, 200, &v, 200)
			if got.CanPublish {
				t.Fatal("read-only gateway advertised publishing")
			}
			for _, s := range c.sites(t) {
				if s.ID == v.Site && (!s.Online || s.CanWrite) {
					t.Fatal("read-only status")
				}
			}
			accessRequest(t, c.app, c.owner, "/api/lan/save", lanlink.Input{Site: v.Site, Port: "1", Version: v.Version, Device: &v.Ports[0].Device}, 403, nil)
			for _, action := range []string{"undo", "publish"} {
				accessRequest(t, c.app, c.owner, "/api/lan/"+action, lanlink.Input{Site: v.Site, Version: v.Version, Confirm: true}, 403, nil)
			}
			if task := pollResponse(t, v.Site, <-c.poll(v.Site, pair.writable)); task != nil {
				t.Fatal("unexpected deferred write")
			}
		}
	})
}

func TestLANReadOnlyBeforeDelivery(t *testing.T) {
	withLAN(t, func(t *testing.T, c lanTestClient) {
		v := lanTestView("studio")
		state := lanlink.Input{Site: v.Site}
		c.roundTrip(t, "state", state, true, 200, &v, 200)
		// The local owner changed to read-only since the last heartbeat.
		// The next poll's permission applies before any task is delivered.
		owner := c.call("publish", lanlink.Input{Site: v.Site, Version: 1, Confirm: true})
		if pollResponse(t, v.Site, <-c.poll(v.Site, false)) != nil {
			t.Fatal("write delivered to a newly read-only site")
		}
		if w := <-owner; w.Code != 403 {
			t.Fatal("read-only transition did not reach the owner")
		}
		got := c.roundTrip(t, "state", state, false, 200, &v, 200)
		if got.CanPublish || c.sites(t)[1].CanWrite {
			t.Fatal("local read-only selection lost")
		}
	})
}

func TestLANOfflineAndDeliveryTimeout(t *testing.T) {
	withLAN(t, func(t *testing.T, c lanTestClient) {
		v := lanTestView("studio")
		input := lanlink.Input{Site: v.Site, Version: 1, Confirm: true}
		accessRequest(t, c.app, c.owner, "/api/lan/publish", input, 503, nil)
		start := time.Now()
		if pollResponse(t, v.Site, <-c.poll(v.Site, true)) != nil || time.Since(start) != 13*time.Second {
			t.Fatal("unexpected task on first poll")
		}
		// The last heartbeat is still recent, but no worker is polling now.
		start = time.Now()
		if result := <-c.call("publish", input); result.Code != 503 || time.Since(start) != 3500*time.Millisecond {
			t.Fatal("missing worker should time out before delivery")
		}
		if pollResponse(t, v.Site, <-c.poll(v.Site, true)) != nil {
			t.Fatal("delivery timeout left a queued publish")
		}
		time.Sleep(12 * time.Second)
		if c.sites(t)[1].Online {
			t.Fatal("25 second old heartbeat still online")
		}
		accessRequest(t, c.app, c.owner, "/api/lan/publish", input, 503, nil)
		got := c.roundTrip(t, "state", lanlink.Input{Site: v.Site}, true, 200, &v, 200)
		if got.AppliedVersion != v.AppliedVersion {
			t.Fatal("offline update was replayed")
		}
	})
}

func TestLANExpiredBeforeDelivery(t *testing.T) {
	withLAN(t, func(t *testing.T, c lanTestClient) {
		var offset atomic.Int64
		c.app.now = func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
		v := lanTestView("studio")
		c.roundTrip(t, "state", lanlink.Input{Site: v.Site}, true, 200, &v, 200)
		owner := c.call("undo", lanlink.Input{Site: v.Site, Version: 1, Confirm: true})
		// Advance the hub clock up to the task deadline before a connector
		// becomes available. The expired command must never reach the client.
		offset.Store(int64(17 * time.Second))
		if pollResponse(t, v.Site, <-c.poll(v.Site, true)) != nil {
			t.Fatal("expired command delivered")
		}
		if w := <-owner; w.Code != 502 {
			t.Fatal("expired command reported success")
		}
	})
}

func TestLANUnconfirmedResultNotRetried(t *testing.T) {
	withLAN(t, func(t *testing.T, c lanTestClient) {
		v := lanTestView("studio")
		waiting := c.poll(v.Site, true)
		input := lanlink.Input{Site: v.Site, Version: 1, Confirm: true}
		start := time.Now()
		owner := c.call("publish", input)
		task := pollResponse(t, v.Site, <-waiting)
		if task == nil || task.Action != "publish" {
			t.Fatal("missing delivery")
		}
		// Another action on the busy site conflicts. A separate site still works.
		accessRequest(t, c.app, c.owner, "/api/lan/state", lanlink.Input{Site: v.Site}, 409, nil)
		other := lanTestView("workshop")
		c.roundTrip(t, "state", lanlink.Input{Site: other.Site}, true, 200, &other, 200)
		if w := <-owner; w.Code != 502 || time.Since(start) != 19*time.Second {
			t.Fatal("unconfirmed write outcome")
		}
		// A delivered request may have run. A late reply cannot serve a newer
		// operation and the hub does not enqueue a second publication.
		late := c.exchange(lanlink.Poll{Schema: lanlink.WireVersion, Site: v.Site, CanWrite: true, Result: &lanlink.Result{ID: task.ID, Status: 200, View: &v}})
		if late.Code != 409 {
			t.Fatal("late acknowledgment should be stale")
		}
		if pollResponse(t, v.Site, <-c.poll(v.Site, true)) != nil {
			t.Fatal("unconfirmed command was retried")
		}
	})
}
