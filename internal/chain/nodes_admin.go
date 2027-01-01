package chain

import (
	"errors"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/wxen/pathloom-chain/internal/policy"
)

func (a *App) nodeAssets(writer http.ResponseWriter, request *http.Request, path string) bool {
	if request.Method != "HEAD" && request.Method != "GET" {
		return false
	}
	var file, kind string
	switch path {
	case "/", "/nodes", "/nodes/":
		file, kind = "nodes.html", "text/html"
	case "/nodes.js":
		file, kind = "nodes.js", "text/javascript"
	case "/nodes.css":
		file, kind = "nodes.css", "text/css"
	default:
		return false
	}
	payload, err := assets.ReadFile("ui/" + file)
	if err != nil {
		fail(writer, 404, errNodeMissing)
		return true
	}
	writer.Header().Set("Content-Type", kind+"; charset=utf-8")
	if request.Method == "GET" {
		_, _ = writer.Write(payload)
	} else {
		writer.WriteHeader(200)
	}
	return true
}

type nodeExitView struct {
	exitFields
	nodeProbe
	Overridden    bool `json:"overridden"`
	Inherited     bool `json:"inherited"`
	Configured    bool `json:"configured"`
	Authenticated bool `json:"authenticated"`
}
type nodePolicyView struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Plan     policy.Plan `json:"plan"`
	Previous bool        `json:"previous"`
}
type nodeAccountView struct {
	nodeFields
	Used     int64 `json:"used"`
	LastSeen int64 `json:"lastSeen"`
	Created  int64 `json:"created"`
	Active   int   `json:"active"`
}
type subView struct {
	subFields
	Created int64 `json:"created"`
}

func (service *nodeService) snapshot(csrf string) map[string]any {
	service.mu.Lock()
	defer service.mu.Unlock()
	now := service.now().Unix()
	db := service.db
	exits := []nodeExitView{}
	for _, id := range slices.Sorted(maps.Keys(db.Upstreams)) {
		exit := db.Upstreams[id]
		original, inherited := service.sources[id]
		original.Enabled = exit.Enabled
		exits = append(exits, nodeExitView{exitFields: exit.exitFields, nodeProbe: service.probes[id], Inherited: exit.Inherited, Overridden: inherited && !exit.Inherited, Authenticated: exit.Username != "", Configured: !exit.Inherited || inherited && original == *exit})
	}
	plans := []nodePolicyView{}
	for _, entry := range db.Policies {
		plans = append(plans, nodePolicyView{entry.ID, entry.Name, entry.Plan, entry.Previous != nil})
	}
	slices.SortFunc(plans, func(left, right nodePolicyView) int { return strings.Compare(left.Name, right.Name) })
	accounts := []nodeAccountView{}
	for _, entry := range db.Credentials {
		active := 0
		if rt := service.live[entry.ID]; rt != nil {
			active = len(rt.users)
		}
		accounts = append(accounts, nodeAccountView{entry.nodeFields, entry.Used, entry.LastSeen, entry.Created, active})
	}
	slices.SortFunc(accounts, func(left, right nodeAccountView) int { return strings.Compare(left.Name, right.Name) })
	profiles := []subView{}
	for _, entry := range db.Subscriptions {
		if entry.Expires == 0 || entry.Expires > now {
			profiles = append(profiles, subView{entry.subFields, entry.Created})
		}
	}
	slices.SortFunc(profiles, func(left, right subView) int { return strings.Compare(left.Name, right.Name) })
	return map[string]any{"csrf": csrf, "version": db.Version, "now": now, "endpoint": service.endpoint, "devicePort": service.port,
		"upstreams": exits, "direct": service.probes["direct"], "policies": plans, "credentials": accounts,
		"subscriptions": profiles, "events": db.Events, "storageReady": !service.broken}
}

type nodeCommand struct {
	Version          uint64       `json:"version"`
	ID               string       `json:"id"`
	Name             string       `json:"name"`
	Label            string       `json:"label"`
	Kind             string       `json:"kind"`
	Provider         string       `json:"provider"`
	Transport        string       `json:"transport"`
	Endpoint         string       `json:"endpoint"`
	MetadataAccepted bool         `json:"metadataAccepted"`
	Username         string       `json:"username"`
	Password         string       `json:"password"`
	Enabled          bool         `json:"enabled"`
	Host             string       `json:"host"`
	Source           string       `json:"source"`
	Plan             *policy.Plan `json:"plan"`
	Policy           string       `json:"policy"`
	Expires          int64        `json:"expires"`
	Quota            int64        `json:"quota"`
	RateUp           int64        `json:"rateUp"`
	RateDown         int64        `json:"rateDown"`
	Concurrency      int          `json:"concurrency"`
	Items            []string     `json:"items"`
	Once             bool         `json:"once"`
	Format           string       `json:"format"`
}

func (input nodeCommand) normalized(db *nodeDB) (policy.Plan, error) {
	if input.Source != "" && input.Plan == nil {
		plan, err := parseNodePlan(input.Source)
		if err != nil {
			return policy.Plan{}, err
		}
		return db.normalize(plan)
	}
	if input.Plan != nil && input.Source == "" {
		return db.normalize(*input.Plan)
	}
	return policy.Plan{}, errNodeInput
}

func (a *App) nodeAPI(writer http.ResponseWriter, request *http.Request, op string) {
	var input nodeCommand
	if parse(request, &input) != nil {
		fail(writer, 400, errNodeInput)
		return
	}
	service := a.nodes
	var result map[string]any
	var err error
	switch op {
	case "parse", "preview", "export":
		service.mu.Lock()
		if input.Version != service.db.Version {
			err = errNodeConflict
		} else if op == "export" {
			result, err = service.export(input.Items, input.Format)
		} else {
			var normalized policy.Plan
			normalized, err = input.normalized(service.db)
			if err == nil {
				if op == "preview" {
					result, err = previewNode(normalized, input.Host)
				} else {
					result = map[string]any{"ok": true, "plan": normalized}
				}
			}
		}
		service.mu.Unlock()
	case "check":
		var observation nodeProbe
		observation, err = service.probe(request.Context(), input.Version, input.ID)
		result = map[string]any{"ok": true, "healthy": observation.Healthy, "checked": observation.Checked, "latencyMs": observation.Latency, "result": observation.Result}
	default:
		result, err = service.admin(op, input)
	}
	if err != nil {
		status := 400
		switch {
		case errors.Is(err, errNodeStorage):
			status = 503
		case errors.Is(err, errNodeMissing):
			status = 404
		case errors.Is(err, errNodeConflict):
			status = 409
		case errors.Is(err, errNodeAccess):
			status = 403
		}
		fail(writer, status, err)
		return
	}
	send(writer, 200, result)
}

func (service *nodeService) admin(op string, input nodeCommand) (map[string]any, error) {
	result := map[string]any{"ok": true}
	id, err := service.mutate(input.Version, op, func(db *nodeDB) (string, error) {
		now := service.now().Unix()
		identifier := input.ID
		switch op {
		case "upstream":
			provider, err := assignedProvider(input.Provider, input.Transport, input.Endpoint)
			if err != nil {
				return "", err
			}
			item := &nodeExit{exitFields: exitFields{ID: identifier, Label: input.Label, Provider: provider, Transport: input.Transport, Endpoint: input.Endpoint, MetadataAccepted: input.MetadataAccepted, Enabled: input.Enabled}, Username: input.Username, Password: input.Password}
			if err := checkNodeExit(*item); err != nil {
				return "", err
			}
			if endpoint, parseErr := url.Parse(item.Endpoint); parseErr == nil && endpoint.Hostname() == service.host {
				return "", errNodeInput
			}
			if address, parseErr := netip.ParseAddrPort(item.Endpoint); parseErr == nil && localDestination(address.Addr()) {
				return "", errNodeInput
			}
			db.Upstreams[identifier] = item
		case "toggle-upstream":
			item := db.Upstreams[identifier]
			if item == nil {
				return "", errNodeMissing
			}
			if item.Inherited && input.Enabled {
				original, found := service.sources[identifier]
				original.Enabled = item.Enabled
				if !found || original != *item {
					return "", errors.New("Deployment endpoint changed. Review the assignment first")
				}
			}
			item.Enabled = input.Enabled
		case "delete-upstream":
			item := db.Upstreams[identifier]
			if item == nil {
				return "", errNodeMissing
			}
			if original, exists := service.sources[identifier]; exists {
				if item.Inherited {
					return "", errors.New("Disable inherited exits instead")
				}
				db.Upstreams[identifier] = &original
			} else {
				for _, entry := range db.Policies {
					if mentionsExit(entry.Plan, identifier) || entry.Previous != nil && mentionsExit(*entry.Previous, identifier) {
						return "", errNodeInUse
					}
				}
				delete(db.Upstreams, identifier)
			}
		case "policy":
			plan, err := input.normalized(db)
			if err != nil {
				return "", err
			}
			entry := &nodePolicy{Name: input.Name, Plan: plan}
			if identifier == "" {
				identifier = token(12)
			} else {
				previous := db.Policies[identifier]
				if previous == nil {
					return "", errNodeMissing
				}
				entry.Previous = &previous.Plan
			}
			entry.ID = identifier
			db.Policies[identifier] = entry
		case "undo-policy":
			entry := db.Policies[identifier]
			if entry == nil || entry.Previous == nil {
				return "", errNodeMissing
			}
			previous := entry.Plan
			entry.Plan, entry.Previous = *entry.Previous, &previous
		case "delete-policy":
			if db.Policies[identifier] == nil {
				return "", errNodeMissing
			}
			for _, account := range db.Credentials {
				if account.Policy == identifier {
					return "", errNodeInUse
				}
			}
			delete(db.Policies, identifier)
		case "credential":
			account := db.Credentials[identifier]
			if identifier == "" {
				identifier = nodePrefix + token(12)
				account = &nodeAccount{Created: now, Password: token(32)}
			} else if account == nil {
				return "", errNodeMissing
			}
			if input.Expires != 0 && input.Expires <= now {
				return "", errors.New("Select a future expiry or no expiry")
			}
			if input.Quota != 0 && input.Quota < account.Used {
				return "", errors.New("Quota must cover previously metered use")
			}
			if account.Kind == "device" && input.Kind == "api" {
				db.clearSubscriptions(identifier)
			}
			account.nodeFields = nodeFields{ID: identifier, Name: input.Name, Kind: input.Kind, Policy: input.Policy, Enabled: input.Enabled,
				Expires: input.Expires, Quota: input.Quota, RateUp: input.RateUp, RateDown: input.RateDown, Concurrency: input.Concurrency}
			account.Booked = account.Used
			db.Credentials[identifier] = account
		case "toggle-credential", "rotate", "revoke":
			account := db.Credentials[identifier]
			if account == nil {
				return "", errNodeMissing
			}
			switch op {
			case "toggle-credential":
				account.Enabled = input.Enabled
			case "rotate":
				account.Password = token(32)
				db.clearSubscriptions(identifier)
			case "revoke":
				delete(db.Credentials, identifier)
				db.clearSubscriptions(identifier)
			}
		case "subscription":
			if !slices.Contains([]string{"mihomo", "shadowrocket", "nodes"}, input.Format) {
				return "", errNodeInput
			}
			if _, err := service.export(input.Items, input.Format); err != nil {
				return "", err
			}
			expires := input.Expires
			if input.Once && (expires == 0 || expires > now+120) {
				expires = now + 120
			}
			if expires != 0 && expires <= now {
				return "", errNodeInput
			}
			identifier = token(12)
			secret := token(32)
			db.Subscriptions[identifier] = &nodeSub{subFields: subFields{ID: identifier, Name: input.Name, Items: slices.Clone(input.Items),
				Format: input.Format, Expires: expires, Once: input.Once}, Digest: hash(secret), Created: now}
			result["url"] = service.endpoint + "/subscriptions/" + identifier + "/" + secret
			result["expires"] = expires
		case "unsubscribe":
			if db.Subscriptions[identifier] == nil {
				return "", errNodeMissing
			}
			delete(db.Subscriptions, identifier)
		default:
			return "", errNodeInput
		}
		return identifier, nil
	})
	if err != nil {
		return nil, err
	}
	result["id"] = id
	return result, nil
}

func (db *nodeDB) clearSubscriptions(id string) {
	for key, item := range db.Subscriptions {
		if slices.Contains(item.Items, id) {
			delete(db.Subscriptions, key)
		}
	}
}
