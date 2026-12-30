// Package lanlink defines a small versioned protocol for reviewing a remote
// gateway. It does not carry arbitrary URLs, shell commands, files or credentials.
package lanlink

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Limit = 192 << 10
const WireVersion = 1

var identifier = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")
var marker = regexp.MustCompile("^[a-zA-Z0-9_-]{43}$")
var nameLabel = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func ID(s string) bool     { return identifier.MatchString(s) }
func Marker(s string) bool { return marker.MatchString(s) }
func Port(s string) bool   { return len(s) == 1 && s[0] >= '1' && s[0] <= '8' }

type Device struct {
	Exit     string   `json:"exit"`
	Services []string `json:"services"`
	Domains  []string `json:"domains"`
}
type Input struct {
	Site    string  `json:"site"`
	Version int64   `json:"version,omitempty"`
	Port    string  `json:"port,omitempty"`
	Device  *Device `json:"device,omitempty"`
	Confirm bool    `json:"confirm,omitempty"`
}
type Task struct {
	ID      string `json:"id"`
	Expires int64  `json:"expires"`
	Action  string `json:"action"`
	Input   Input  `json:"input"`
}
type Service struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Domains []string `json:"domains"`
}
type PortView struct {
	Port   string   `json:"port"`
	Active bool     `json:"active"`
	Exits  []string `json:"exits"`
	Device
}
type View struct {
	Site           string     `json:"site"`
	Version        int64      `json:"version"`
	AppliedVersion int64      `json:"appliedVersion"`
	CanPublish     bool       `json:"canPublish"`
	Previous       bool       `json:"previous"`
	TrunkConnected bool       `json:"trunkConnected"`
	Ports          []PortView `json:"ports"`
	Catalog        []Service  `json:"catalog"`
	Extensions     []Service  `json:"extensions"`
}
type Result struct {
	ID     string `json:"id"`
	Status int    `json:"status"`
	View   *View  `json:"view,omitempty"`
}
type Poll struct {
	Schema   int     `json:"schema"`
	Site     string  `json:"site"`
	CanWrite bool    `json:"canWrite"`
	Result   *Result `json:"result,omitempty"`
}
type Response struct {
	Schema int    `json:"schema"`
	Site   string `json:"site"`
	Task   *Task  `json:"task,omitempty"`
}

func hosts(list []string) bool {
	if list == nil || len(list) > 128 {
		return false
	}
	for i, d := range list {
		if len(d) > 253 || !strings.Contains(d, ".") || slices.Contains(list[:i], d) {
			return false
		}
		for _, l := range strings.Split(d, ".") {
			if !nameLabel.MatchString(l) {
				return false
			}
		}
	}
	return true
}
func validateIDs(ids []string, max int) bool {
	if ids == nil || len(ids) > max {
		return false
	}
	for i, id := range ids {
		if !ID(id) || slices.Contains(ids[:i], id) {
			return false
		}
	}
	return true
}

func (d Device) Valid() bool { return ID(d.Exit) && validateIDs(d.Services, 256) && hosts(d.Domains) }
func (i Input) Valid(action string) bool {
	if !ID(i.Site) {
		return false
	}
	switch action {
	case "state":
		return i.Version == 0 && i.Port == "" && i.Device == nil && !i.Confirm
	case "save":
		return i.Version > 0 && Port(i.Port) && i.Device != nil && i.Device.Valid() && !i.Confirm
	case "undo", "publish":
		return i.Version > 0 && i.Port == "" && i.Device == nil && i.Confirm
	}
	return false
}
func (v View) Valid(site string) bool {
	if !ID(v.Site) || v.Site != site || v.Version < 1 || v.AppliedVersion < 0 || v.AppliedVersion > v.Version ||
		len(v.Ports) < 1 || len(v.Ports) > 8 || v.Catalog == nil || v.Extensions == nil || len(v.Catalog)+len(v.Extensions) > 256 {
		return false
	}
	known := map[string]bool{}
	for _, list := range [][]Service{v.Catalog, v.Extensions} {
		for _, s := range list {
			if !ID(s.ID) || known[s.ID] || s.Name == "" || !utf8.ValidString(s.Name) || len(s.Name) > 250 ||
				strings.IndexFunc(s.Name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 ||
				len(s.Domains) < 1 || !hosts(s.Domains) {
				return false
			}
			known[s.ID] = true
		}
	}
	ports := map[string]bool{}
	for _, p := range v.Ports {
		if !Port(p.Port) || ports[p.Port] || !p.Device.Valid() || !validateIDs(p.Exits, 16) || !slices.Contains(p.Exits, p.Exit) {
			return false
		}
		ports[p.Port] = true
		for _, id := range p.Services {
			if !slices.ContainsFunc(v.Catalog, func(s Service) bool { return s.ID == id }) {
				return false
			}
		}
	}
	return true
}
