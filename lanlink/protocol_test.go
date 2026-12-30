package lanlink

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func testView() View {
	return View{
		Site: "studio", Version: 4, AppliedVersion: 3, Previous: true, CanPublish: true, TrunkConnected: true,
		Catalog:    []Service{{ID: "portal", Name: "Portal · 门户", Domains: []string{"portal.example.org"}}},
		Extensions: []Service{{ID: "meet", Name: "Conferencing", Domains: []string{"call.example.org", "media.example.org"}}},
		Ports: []PortView{
			{Port: "1", Active: true, Exits: []string{"direct", "uplink"}, Device: Device{Exit: "uplink", Services: []string{"portal"}, Domains: []string{"call.example.org"}}},
			{Port: "4", Active: false, Exits: []string{"direct"}, Device: Device{Exit: "direct", Services: []string{}, Domains: []string{}}},
		},
	}
}

func TestLANInputContract(t *testing.T) {
	d := testView().Ports[0].Device
	cases := []struct {
		action  string
		request Input
		valid   bool
	}{
		{"state", Input{Site: "studio"}, true},
		{"save", Input{Site: "studio", Port: "1", Version: 1, Device: &d}, true},
		{"publish", Input{Site: "studio", Version: 4, Confirm: true}, true},
		{"undo", Input{Site: "studio", Version: 4, Confirm: true}, true},
		{"state", Input{Site: "studio", Port: "1"}, false},
		{"save", Input{Site: "studio", Port: "1", Device: &d}, false},
		{"save", Input{Site: "studio", Version: 1, Device: &d}, false},
		{"save", Input{Site: "studio", Version: 1, Port: "1"}, false},
		{"publish", Input{Site: "studio", Version: 4}, false},
		{"undo", Input{Site: "studio", Version: 4}, false},
		{"publish", Input{Site: "studio", Port: "1", Version: 4, Confirm: true}, false},
		{"undo", Input{Site: "studio", Version: 4, Confirm: true, Device: &d}, false},
	}
	for i, tc := range cases {
		if tc.request.Valid(tc.action) != tc.valid {
			t.Fatalf("input %d %s", i, tc.action)
		}
	}
}

func TestLANViewContract(t *testing.T) {
	v := testView()
	if !v.Valid(v.Site) || v.Valid("other") {
		t.Fatal("site binding")
	}
	for name, change := range map[string]func(*View){
		"future revision":                  func(v *View) { v.AppliedVersion = v.Version + 1 },
		"duplicate port":                   func(v *View) { v.Ports[1].Port = v.Ports[0].Port },
		"unassigned exit":                  func(v *View) { v.Ports[1].Exit = "uplink" },
		"extension stored as base service": func(v *View) { v.Ports[0].Services = []string{"meet"} },
		"duplicate service ID":             func(v *View) { v.Extensions[0].ID = v.Catalog[0].ID },
		"duplicate host counted twice":     func(v *View) { v.Ports[0].Domains = []string{"call.example.org", "call.example.org"} },
		"missing domain list":              func(v *View) { v.Ports[1].Domains = nil },
		"no ports":                         func(v *View) { v.Ports = []PortView{} },
	} {
		t.Run(name, func(t *testing.T) {
			p := testView()
			change(&p)
			if p.Valid(p.Site) {
				t.Fatal("inconsistent view")
			}
		})
	}
	// An expansion adds exact hosts, never an extension ID to Services.
	v.Ports[0].Domains = []string{}
	for n := 0; n < 128; n++ {
		v.Ports[0].Domains = append(v.Ports[0].Domains, fmt.Sprintf("host%d.example.org", n))
	}
	if !v.Valid(v.Site) {
		t.Fatal("128 exact hosts should fit")
	}
	v.Ports[0].Domains = append(v.Ports[0].Domains, "extra.example.org")
	if v.Valid(v.Site) {
		t.Fatal("host limit")
	}
}

func TestLANWireRoundTrip(t *testing.T) {
	view := testView()
	marker := strings.Repeat("a", 43)
	task := Task{ID: marker, Expires: 1700000017, Action: "save", Input: Input{Site: view.Site, Version: 3, Port: "1", Device: &view.Ports[0].Device}}
	poll := Poll{Schema: WireVersion, Site: view.Site, CanWrite: true, Result: &Result{ID: task.ID, Status: 200, View: &view}}
	response := Response{Schema: WireVersion, Site: view.Site, Task: &task}
	if !Marker(marker) || !task.Input.Valid(task.Action) {
		t.Fatal("sample task invalid")
	}
	roundtrip := func(input, output any) {
		t.Helper()
		wire, err := json.Marshal(input)
		if err != nil || len(wire) > Limit || json.Unmarshal(wire, output) != nil || !reflect.DeepEqual(input, output) {
			t.Fatal("wire round trip")
		}
	}
	roundtrip(&poll, &Poll{})
	roundtrip(&response, &Response{})
	roundtrip(&Poll{Schema: WireVersion, Site: view.Site}, &Poll{})
	roundtrip(&Response{Schema: WireVersion, Site: view.Site}, &Response{})
}
