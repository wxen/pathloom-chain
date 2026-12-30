package chain

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

type sessionView struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Role            string `json:"role"`
	CSRF            string `json:"csrf"`
	CanManageAccess bool   `json:"canManageAccess"`
	LANAvailable    bool   `json:"lanAvailable"`
}

type memberEdit struct {
	Version uint64   `json:"version"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Items   []string `json:"items"`
}
type memberResponse struct {
	OK      bool   `json:"ok"`
	ID      string `json:"id"`
	Version uint64 `json:"version"`
	enrollment
}

// An explicit allowlist for the delegated view. Do not embed nodeFields or
// return a full node snapshot with some properties removed in the browser.
type memberCredential struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Enabled bool   `json:"enabled"`
	Expires int64  `json:"expires"`
	Quota   int64  `json:"quota"`
	Used    int64  `json:"used"`
	Active  int    `json:"active"`
}

func (service *nodeService) listAccess(w http.ResponseWriter) {
	service.mu.Lock()
	version := service.access.Version
	members := make([]memberView, 0, len(service.access.Members))
	for _, m := range service.access.Members {
		members = append(members, m.memberView)
	}
	service.mu.Unlock()
	if version == 0 {
		fail(w, http.StatusServiceUnavailable, errAccessStorage)
		return
	}
	slices.SortFunc(members, func(a, b memberView) int { return strings.Compare(a.Name, b.Name) })
	send(w, http.StatusOK, map[string]any{"version": version, "members": members})
}

// Called with service.mu held. The same lock serializes credential deletion.
func (service *nodeService) validateEdit(op string, in memberEdit) error {
	if service.access.Members == nil || service.broken {
		return errAccessStorage
	}
	if in.Version != service.access.Version {
		return errConflict
	}
	_, existing := service.access.Members[in.ID]
	switch op {
	case "create":
		if existing || len(service.access.Members) >= maxMembers {
			return errInvalid
		}
	case "update", "revoke":
		if !existing {
			return errCatalog
		}
		if op == "revoke" {
			return nil
		}
	default:
		return errInvalid
	}
	m := memberView{ID: in.ID, Name: in.Name, Role: in.Role, Items: in.Items, Created: service.now().Unix()}
	if !m.valid() {
		return errInvalid
	}
	for _, id := range in.Items {
		if service.db.Credentials[id] == nil {
			return errInvalid
		}
	}
	for id, other := range service.access.Members {
		if in.ID != id && strings.EqualFold(in.Name, other.Name) {
			return errInvalid
		}
	}
	return nil
}

func (a *App) editAccess(ctx context.Context, op string, in memberEdit) (memberResponse, error) {
	ns := a.nodes
	var login credentials
	var delivery enrollment
	if op == "create" {
		if in.ID != "" {
			return memberResponse{}, errInvalid
		}
		in.ID = memberPrefix + token(12)
		// Perform the expensive enrollment only for a valid assignment, then
		// repeat validation under lock after returning from the password KDF.
		ns.mu.Lock()
		err := ns.validateEdit(op, in)
		ns.mu.Unlock()
		if err != nil {
			return memberResponse{}, err
		}
		login, delivery, err = a.enroll(in.ID)
		if err != nil {
			return memberResponse{}, err
		}
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	if ctx.Err() != nil {
		return memberResponse{}, errHold
	}
	if err := ns.validateEdit(op, in); err != nil {
		return memberResponse{}, err
	}
	next := ns.access
	next.Version++
	next.Members = maps.Clone(next.Members)
	if op == "revoke" {
		delete(next.Members, in.ID)
	} else {
		m := next.Members[in.ID]
		if op == "create" {
			m.ID = in.ID
			m.Created = ns.now().Unix()
			m.Login = login
		}
		m.Name, m.Role, m.Items, m.Revision = in.Name, in.Role, slices.Clone(in.Items), next.Version
		next.Members[in.ID] = m
	}
	if err := ns.saveAccess(next); err != nil {
		return memberResponse{}, err
	}
	return memberResponse{OK: true, ID: in.ID, Version: next.Version, enrollment: delivery}, nil
}

func (a *App) accessAPI(w http.ResponseWriter, r *http.Request, op string) {
	var in memberEdit
	switch op {
	case "create", "update":
		if parse(r, &in) != nil {
			reject(w, errInvalid)
			return
		}
	case "revoke":
		var revoke struct {
			Version uint64 `json:"version"`
			ID      string `json:"id"`
		}
		if parse(r, &revoke) != nil {
			reject(w, errInvalid)
			return
		}
		in.Version, in.ID = revoke.Version, revoke.ID
	default:
		reject(w, errCatalog)
		return
	}
	result, err := a.editAccess(r.Context(), op, in)
	if errors.Is(err, errAccessStorage) {
		fail(w, 503, errAccessStorage)
		return
	}
	if err != nil {
		reject(w, err)
		return
	}
	if op != "create" {
		a.auth.mu.Lock()
		for id, s := range a.auth.sessions {
			if s.Subject == result.ID && s.Revision < result.Version {
				delete(a.auth.sessions, id)
			}
		}
		a.auth.mu.Unlock()
	}
	send(w, 200, result)
}

// With service.mu held, bind every action to the current assignment generation.
func (service *nodeService) member(s session) (memberView, bool) {
	m, exists := service.access.Members[s.Subject]
	return m.memberView, exists && s.Revision == m.Revision
}

func (service *nodeService) memberRead(s session, summary bool) (any, bool) {
	service.mu.Lock()
	defer service.mu.Unlock()
	m, valid := service.member(s)
	if !valid {
		return nil, false
	}
	if !summary {
		return sessionView{ID: m.ID, Name: m.Name, Role: m.Role, CSRF: s.CSRF}, true
	}
	items := make([]memberCredential, 0, len(m.Items))
	for _, id := range m.Items {
		item := service.db.Credentials[id]
		if item == nil {
			continue
		}
		active := 0
		if rt := service.live[id]; rt != nil {
			active = len(rt.users)
		}
		items = append(items, memberCredential{
			ID: id, Name: item.Name, Kind: item.Kind, Enabled: item.Enabled,
			Expires: item.Expires, Quota: item.Quota, Used: item.Used, Active: active,
		})
	}
	return map[string]any{"csrf": s.CSRF, "role": m.Role, "version": service.db.Version, "now": service.now().Unix(), "credentials": items}, true
}

type memberToggle struct {
	Version uint64 `json:"version"`
	ID      string `json:"id"`
	Enabled *bool  `json:"enabled"`
}

func (service *nodeService) toggleAssigned(s session, in memberToggle) (string, error) {
	if in.Enabled == nil {
		return "", errInvalid
	}
	return service.mutate(in.Version, "toggle-credential · "+s.Subject, func(db *nodeDB) (string, error) {
		m, valid := service.member(s)
		if !valid {
			return "", errCredential
		}
		if m.Role != operatorRole || !slices.Contains(m.Items, in.ID) {
			return "", errDenied
		}
		item := db.Credentials[in.ID]
		if item == nil {
			return "", errDenied
		}
		item.Enabled = *in.Enabled
		return item.ID, nil
	})
}

func (a *App) delegatedAPI(w http.ResponseWriter, r *http.Request, s session) {
	ns := a.nodes
	if ns == nil {
		reject(w, errCredential)
		return
	}
	path := r.URL.Path
	if r.Method == "GET" && (path == "/api/session" || path == "/api/nodes/summary") {
		view, ok := ns.memberRead(s, path == "/api/nodes/summary")
		if !ok {
			reject(w, errCredential)
			return
		}
		send(w, 200, view)
		return
	}
	if r.Method == "POST" && path == "/api/logout" {
		a.signOut(w, r)
		send(w, 200, map[string]bool{"ok": true})
		return
	}
	ns.mu.Lock()
	m, valid := ns.member(s)
	ns.mu.Unlock()
	if !valid {
		reject(w, errCredential)
		return
	}
	if r.Method != "POST" || path != "/api/nodes/toggle-credential" || m.Role != operatorRole {
		reject(w, errDenied)
		return
	}
	if !a.allow("write:"+peerKey(r), 120, time.Minute) {
		fail(w, 429, errors.New("操作频繁，请稍后重试"))
		return
	}
	var in memberToggle
	if parse(r, &in) != nil || in.Enabled == nil {
		reject(w, errInvalid)
		return
	}
	if !slices.Contains(m.Items, in.ID) {
		reject(w, errDenied)
		return
	}
	id, err := ns.toggleAssigned(s, in)
	if errors.Is(err, errNodeConflict) {
		reject(w, errConflict)
		return
	}
	if errors.Is(err, errNodeStorage) {
		fail(w, 503, errNodeStorage)
		return
	}
	if err != nil {
		reject(w, err)
		return
	}
	send(w, 200, map[string]any{"ok": true, "id": id})
}
