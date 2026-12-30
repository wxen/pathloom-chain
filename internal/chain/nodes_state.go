package chain

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
	"github.com/wxen/pathloom-chain/internal/upstream"
	"golang.org/x/time/rate"
)

const nodePrefix = "pn-"
const maxNodeFile = 8 << 20

type NodeOptions struct {
	DevicePort int    `json:"devicePort"`
	KeyFile    string `json:"keyFile"`
}
type exitFields struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	Provider         string `json:"provider"`
	Endpoint         string `json:"endpoint"`
	Transport        string `json:"transport"`
	MetadataAccepted bool   `json:"metadataAccepted"`
	Enabled          bool   `json:"enabled"`
}
type nodeExit struct {
	exitFields
	Username  string `json:"username"`
	Password  string `json:"password"`
	Inherited bool   `json:"inherited"`
}
type nodePolicy struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Plan     policy.Plan  `json:"plan"`
	Previous *policy.Plan `json:"previous,omitempty"`
}
type nodeFields struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Policy      string `json:"policy"`
	Enabled     bool   `json:"enabled"`
	Expires     int64  `json:"expires"`
	Quota       int64  `json:"quota"`
	RateUp      int64  `json:"rateUp"`
	RateDown    int64  `json:"rateDown"`
	Concurrency int    `json:"concurrency"`
}
type nodeAccount struct {
	nodeFields
	Password string `json:"password"`
	Created  int64  `json:"created"`
	Used     int64  `json:"used"`
	Booked   int64  `json:"booked"`
	LastSeen int64  `json:"lastSeen"`
}
type subFields struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Items   []string `json:"items"`
	Format  string   `json:"format"`
	Expires int64    `json:"expires"`
	Once    bool     `json:"once"`
}
type nodeSub struct {
	subFields
	Created int64  `json:"created"`
	Digest  string `json:"digest"`
}
type nodeEvent struct {
	At     int64  `json:"at"`
	Target string `json:"target"`
	Action string `json:"action"`
}
type nodeDB struct {
	Version       uint64                  `json:"version"`
	Upstreams     map[string]*nodeExit    `json:"upstreams"`
	Policies      map[string]*nodePolicy  `json:"policies"`
	Credentials   map[string]*nodeAccount `json:"credentials"`
	Subscriptions map[string]*nodeSub     `json:"subscriptions"`
	Events        []nodeEvent             `json:"events"`
}

type nodeProbe struct {
	Healthy bool   `json:"healthy"`
	Checked int64  `json:"checked"`
	Latency int64  `json:"latencyMs"`
	Result  string `json:"result"`
}
type nodeRuntime struct {
	up, down *rate.Limiter
	users    map[*nodeUse]context.CancelFunc
}
type nodeUse struct {
	id   string
	ctx  context.Context
	live *nodeRuntime
}
type nodeService struct {
	mu                   sync.Mutex
	access               accessStore
	aead                 cipher.AEAD
	path, endpoint, host string
	port                 int
	db                   *nodeDB
	sources              map[string]nodeExit
	probes               map[string]nodeProbe
	checking             map[string]bool
	devices              map[string]string
	live                 map[string]*nodeRuntime
	total                int
	dirty, broken        bool
	now                  func() time.Time
	resolve              func(context.Context, string) ([]netip.Addr, error)
	dial                 func(context.Context, string, string) (net.Conn, error)
}

func checkNodeExit(exit nodeExit) error {
	if !idPattern.MatchString(exit.ID) || exit.ID == "direct" || exit.ID == "deny" || exit.ID == "reject" ||
		!validLabel(exit.Label, 64) || !slices.Contains([]string{upstream.ProxySeller, upstream.Webshare, upstream.Generic}, exit.Provider) {
		return errNodeInput
	}
	if exit.Transport == "tls" {
		details := upstream.Config{Provider: exit.Provider, Endpoint: exit.Endpoint}
		credentials := upstream.Credentials{Username: exit.Username, Password: exit.Password}
		if details.Validate() != nil || credentials.Validate() != nil || exit.MetadataAccepted {
			return errNodeInput
		}
	} else {
		address, err := netip.ParseAddrPort(exit.Endpoint)
		if err != nil || address.String() != exit.Endpoint || !address.Addr().Is4() || address.Port() == 0 || !upstream.AllowedDestination(address.Addr()) ||
			(exit.Transport != "ip" && exit.Transport != "socks5") || exit.Provider == upstream.Generic || !exit.MetadataAccepted || exit.Username != "" || exit.Password != "" {
			return errors.New("Use a public IPv4:port with source-IP authorization and acknowledge metadata exposure. Passwords require TLS")
		}
	}
	return nil
}

func (db *nodeDB) validate() error {
	if db == nil || db.Version == 0 || db.Upstreams == nil || db.Policies == nil || db.Credentials == nil || db.Subscriptions == nil ||
		len(db.Upstreams) > 32 || len(db.Policies) > 128 || len(db.Credentials) > 512 || len(db.Subscriptions) > 512 || len(db.Events) > 200 {
		return errNodeInput
	}
	for id, exit := range db.Upstreams {
		if exit == nil || id != exit.ID {
			return errNodeInput
		}
		if err := checkNodeExit(*exit); err != nil {
			return err
		}
	}
	names := map[string]bool{}
	for id, item := range db.Policies {
		if item == nil || id != item.ID || !canonicalToken(id, 12) || !validLabel(item.Name, 64) || names[item.Name] {
			return errors.New("Choose a unique policy name")
		}
		names[item.Name] = true
		normalized, err := db.normalize(item.Plan)
		if err != nil || !reflect.DeepEqual(normalized, item.Plan) {
			return errNodeInput
		}
		if item.Previous != nil {
			normalized, err = db.normalize(*item.Previous)
			if err != nil || !reflect.DeepEqual(normalized, *item.Previous) {
				return errNodeInput
			}
		}
	}
	names = map[string]bool{}
	for id, account := range db.Credentials {
		if account == nil || id != account.ID || !strings.HasPrefix(id, nodePrefix) || !canonicalToken(strings.TrimPrefix(id, nodePrefix), 12) ||
			!canonicalToken(account.Password, 32) || !validLabel(account.Name, 64) || account.Created <= 0 ||
			(account.Kind != "device" && account.Kind != "api") || account.Expires < 0 || account.Expires > 1<<40 ||
			account.RateUp < 0 || account.RateUp > 1<<30 || account.RateDown < 0 || account.RateDown > 1<<30 ||
			account.Concurrency < 1 || account.Concurrency > 256 || account.Quota < 0 || account.Quota > 1<<50 ||
			account.Used < 0 || account.Booked < 0 || account.Quota > 0 && (account.Used > account.Quota || account.Booked > account.Quota) || db.Policies[account.Policy] == nil {
			return errNodeInput
		}
		if names[account.Name] {
			return errors.New("Choose a unique credential name")
		}
		names[account.Name] = true
	}
	for id, sub := range db.Subscriptions {
		if sub == nil || id != sub.ID || !validLabel(sub.Name, 64) || !canonicalToken(id, 12) || !canonicalToken(sub.Digest, 32) || sub.Created <= 0 ||
			sub.Expires < 0 || sub.Expires > 1<<40 || sub.Once && (sub.Expires == 0 || sub.Expires > sub.Created+120) ||
			!slices.Contains([]string{"nodes", "mihomo", "shadowrocket"}, sub.Format) || len(sub.Items) < 1 || len(sub.Items) > 32 {
			return errNodeInput
		}
		for index, item := range sub.Items {
			if account := db.Credentials[item]; account == nil || account.Kind != "device" || slices.Contains(sub.Items[:index], item) {
				return errNodeInput
			}
		}
	}
	return nil
}

func openNodes(cfg Config, dir string) (*nodeService, error) {
	raw, _, err := operatorData(cfg.Nodes.KeyFile, 65)
	if err != nil {
		return nil, errNodeStorage
	}
	key, err := hex.DecodeString(strings.TrimSuffix(string(raw), "\n"))
	if err != nil || len(key) != 32 {
		return nil, errNodeStorage
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errNodeStorage
	}
	seal, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, errNodeStorage
	}
	addr, _ := url.Parse(cfg.Web.Endpoint)
	service := &nodeService{
		aead: seal, host: addr.Hostname(), endpoint: cfg.Web.Endpoint, port: cfg.Nodes.DevicePort,
		path: filepath.Join(dir, "nodes.v1.enc"), sources: make(map[string]nodeExit), now: time.Now,
		db:     &nodeDB{Version: 1, Upstreams: map[string]*nodeExit{}, Policies: map[string]*nodePolicy{}, Credentials: map[string]*nodeAccount{}, Subscriptions: map[string]*nodeSub{}, Events: []nodeEvent{}},
		probes: map[string]nodeProbe{}, checking: map[string]bool{}, live: map[string]*nodeRuntime{},
		resolve: func(ctx context.Context, name string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", name+".")
		},
		dial: (&net.Dialer{Timeout: 9 * time.Second, KeepAlive: 45 * time.Second}).DialContext,
	}
	for _, original := range cfg.Upstreams {
		src := nodeExit{exitFields: exitFields{ID: original.ID, Provider: original.Provider, Transport: original.Transport, Label: original.Label,
			Endpoint: original.endpoint(), MetadataAccepted: original.MetadataAccepted}, Inherited: true}
		if checkNodeExit(src) == nil {
			service.sources[src.ID] = src
		}
	}
	info, err := os.Lstat(service.path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return nil, errNodeStorage
		}
		data, readErr := readLimited(service.path, maxNodeFile)
		if readErr != nil || len(data) < seal.Overhead() {
			return nil, errNodeStorage
		}
		plain, openErr := seal.Open(nil, nil, data, service.aad())
		if openErr != nil || decode(plain, service.db) != nil || service.db.validate() != nil {
			return nil, errNodeStorage
		}
		for _, account := range service.db.Credentials {
			account.Used = max(account.Used, account.Booked)
			account.Booked = account.Used
		}
	} else if !os.IsNotExist(err) {
		return nil, errNodeStorage
	}
	for id, entry := range service.db.Upstreams {
		if entry.Inherited {
			original, found := service.sources[id]
			original.Enabled = entry.Enabled
			if !found || original != *entry {
				entry.Enabled = false
			}
		}
	}
	for id, src := range service.sources {
		if service.db.Upstreams[id] == nil {
			service.db.Upstreams[id] = &src
		}
	}
	if err = service.db.validate(); err != nil {
		return nil, err
	}
	if service.loadAccess() != nil {
		// A delegated directory outage must not interrupt existing data
		// connections. A disabled directory never authorizes a member.
		service.access = accessStore{}
	}
	service.reindex()
	if err = service.save(service.db); err != nil {
		return nil, err
	}
	return service, nil
}

func (service *nodeService) aad() []byte {
	return []byte("pathloom-nodes-1\x00" + service.endpoint + "\x00" + strconv.Itoa(service.port))
}
func (service *nodeService) save(db *nodeDB) error {
	if service.broken {
		return errNodeStorage
	}
	data, err := json.Marshal(db)
	if err != nil || len(data) > maxNodeFile-service.aead.Overhead() {
		return errNodeStorage
	}
	sealed := service.aead.Seal(nil, nil, data, service.aad())
	if err = atomicFile(service.path, sealed); err != nil {
		if errors.Is(err, errSync) {
			service.broken = true
			for id := range service.live {
				service.cancel(id)
			}
		}
		return errNodeStorage
	}
	service.dirty = false
	return nil
}

func deviceHash(secret string) string {
	sum := sha256.Sum224([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (service *nodeService) reindex() {
	service.devices = map[string]string{}
	for id, account := range service.db.Credentials {
		if account.Kind == "device" {
			service.devices[deviceHash(account.Password)] = id
		}
	}
}
func (service *nodeService) cancel(id string) {
	if active := service.live[id]; active != nil {
		for _, cancel := range active.users {
			cancel()
		}
		delete(service.live, id)
	}
}
func (service *nodeService) mutate(version uint64, op string, update func(*nodeDB) (string, error)) (string, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.db.Version != version {
		return "", errNodeConflict
	}
	raw, err := json.Marshal(service.db)
	if err != nil {
		return "", errNodeStorage
	}
	next := new(nodeDB)
	if json.Unmarshal(raw, next) != nil {
		return "", errNodeStorage
	}
	for id, sub := range next.Subscriptions {
		if sub.Expires != 0 && sub.Expires <= service.now().Unix() {
			delete(next.Subscriptions, id)
		}
	}
	id, err := update(next)
	if err != nil {
		return "", err
	}
	next.Version++
	next.Events = append([]nodeEvent{{At: service.now().Unix(), Target: id, Action: op}}, next.Events...)
	if len(next.Events) > 200 {
		next.Events = next.Events[:200]
	}
	if err = next.validate(); err != nil {
		return "", err
	}
	if err = service.save(next); err != nil {
		return "", err
	}
	for key, old := range service.db.Credentials {
		fresh := next.Credentials[key]
		invalid := fresh == nil || fresh.nodeFields != old.nodeFields || fresh.Password != old.Password
		if !invalid {
			prior := service.db.Policies[old.Policy].Plan
			invalid = !reflect.DeepEqual(prior, next.Policies[fresh.Policy].Plan)
			for exitID, exit := range service.db.Upstreams {
				if mentionsExit(prior, exitID) && !reflect.DeepEqual(next.Upstreams[exitID], exit) {
					invalid = true
				}
			}
		}
		if invalid {
			service.cancel(key)
		}
	}
	for key, exit := range service.db.Upstreams {
		if !reflect.DeepEqual(next.Upstreams[key], exit) {
			delete(service.probes, key)
		}
	}
	service.db = next
	service.reindex()
	return id, nil
}

func (account *nodeAccount) activeAt(now int64) bool {
	return account != nil && account.Enabled && account.Created <= now && (account.Expires == 0 || account.Expires > now)
}

func makeThrottle(limit int64) *rate.Limiter {
	if limit == 0 {
		return nil
	}
	return rate.NewLimiter(rate.Limit(limit), int(min(limit, 65536)))
}
func (service *nodeService) start(ctx context.Context, id, password, device string) (*nodeUse, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	if device != "" {
		id = service.devices[device]
	}
	account := service.db.Credentials[id]
	if account == nil || device == "" && !equal(account.Password, password) || device != "" && !equal(deviceHash(account.Password), device) || !account.activeAt(service.now().Unix()) {
		return nil, errCredential
	}
	if service.broken {
		return nil, errNodeStorage
	}
	if account.Quota > 0 && account.Used >= account.Quota {
		return nil, errQuota
	}
	runtime := service.live[id]
	if runtime == nil {
		runtime = &nodeRuntime{up: makeThrottle(account.RateUp), down: makeThrottle(account.RateDown), users: map[*nodeUse]context.CancelFunc{}}
		service.live[id] = runtime
	}
	if len(runtime.users) >= account.Concurrency || service.total >= 768 {
		return nil, errQuota
	}
	child, cancel := context.WithCancel(ctx)
	use := &nodeUse{id: id, ctx: child, live: runtime}
	runtime.users[use] = cancel
	service.total++
	account.LastSeen = service.now().Unix()
	service.dirty = true
	return use, nil
}
func (service *nodeService) finish(use *nodeUse) {
	service.mu.Lock()
	defer service.mu.Unlock()
	if cancel, ok := use.live.users[use]; ok {
		cancel()
		delete(use.live.users, use)
		service.total--
	}
}
func (service *nodeService) debit(use *nodeUse, cost int) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	now := service.now().Unix()
	account := service.db.Credentials[use.id]
	if cost <= 0 || cost > 65536 || use.ctx.Err() != nil || service.live[use.id] != use.live || !account.activeAt(now) || service.broken {
		return errNodeAccess
	}
	if account.Quota > 0 {
		if int64(cost) > account.Quota-account.Used {
			return errQuota
		}
		if account.Used+int64(cost) > account.Booked {
			previous := account.Booked
			account.Booked = min(account.Quota, account.Used+min(int64(1<<20), max(int64(cost), account.Quota/128)))
			if err := service.save(service.db); err != nil {
				account.Booked = previous
				return err
			}
		}
	}
	account.Used += int64(cost)
	account.LastSeen = now
	service.dirty = true
	return nil
}
func (service *nodeService) maintain(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	last := service.now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			service.mu.Lock()
			now := service.now()
			for id, entry := range service.live {
				account := service.db.Credentials[id]
				if !account.activeAt(now.Unix()) || account.Quota > 0 && account.Used >= account.Quota {
					service.cancel(id)
					continue
				}
				if len(entry.users) == 0 && now.Unix()-account.LastSeen > 900 {
					delete(service.live, id)
				}
			}
			if service.dirty && now.Sub(last) >= 10*time.Second {
				if service.save(service.db) == nil {
					last = now
				}
			}
			service.mu.Unlock()
		}
	}
}
func (service *nodeService) stop() {
	service.mu.Lock()
	defer service.mu.Unlock()
	for id := range service.live {
		service.cancel(id)
	}
	for _, acct := range service.db.Credentials {
		acct.Booked = acct.Used
	}
	_ = service.save(service.db)
	service.broken = true
}
