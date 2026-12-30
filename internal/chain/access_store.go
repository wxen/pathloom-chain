package chain

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pquerna/otp/totp"
)

const (
	ownerID        = "owner"
	viewerRole     = "viewer"
	operatorRole   = "operator"
	memberPrefix   = "pa-"
	maxMembers     = 64
	maxAccessBytes = 1 << 20
)

var errAccessStorage = errors.New("Console access storage unavailable")

// Only this projection is returned in the owner's member directory.
type memberView struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Items   []string `json:"items"`
	Created int64    `json:"created"`
}

type memberRecord struct {
	memberView
	Login    credentials `json:"login"`
	Revision uint64      `json:"revision"`
	LastOTP  int64       `json:"lastOTP"`
}

type accessStore struct {
	Schema  int                     `json:"schema"`
	Version uint64                  `json:"version"`
	Members map[string]memberRecord `json:"members"`
}

func memberID(id string) bool {
	return strings.HasPrefix(id, memberPrefix) && canonicalToken(strings.TrimPrefix(id, memberPrefix), 12)
}

func (m memberView) valid() bool {
	if !memberID(m.ID) || !validLabel(m.Name, 64) || strings.EqualFold(m.Name, ownerID) ||
		(m.Role != viewerRole && m.Role != operatorRole) || m.Created <= 0 || m.Created > 1<<40 || len(m.Items) < 1 || len(m.Items) > 32 {
		return false
	}
	for i, id := range m.Items {
		if !strings.HasPrefix(id, nodePrefix) || !canonicalToken(strings.TrimPrefix(id, nodePrefix), 12) || slices.Contains(m.Items[:i], id) {
			return false
		}
	}
	return true
}

func (store accessStore) valid() bool {
	if store.Schema != 1 || store.Version < 1 || store.Version > 1<<53-1 || store.Members == nil || len(store.Members) > maxMembers {
		return false
	}
	for id, m := range store.Members {
		// References may outlive deleted credentials. They never match by name.
		if m.ID != id || !m.valid() || m.Revision < 2 || m.Revision > store.Version || m.LastOTP < 0 || m.Login.validate(true) != nil {
			return false
		}
		for otherID, other := range store.Members {
			if id != otherID && strings.EqualFold(m.Name, other.Name) {
				return false
			}
		}
	}
	return true
}

// The existing node AEAD and atomic writer protect a separate, versioned
// record. An older binary can continue reading its original node database.
func (service *nodeService) accessPath() string {
	return filepath.Join(filepath.Dir(service.path), "access.v1.enc")
}
func (service *nodeService) accessAAD() []byte {
	return append([]byte("pathloom-access-1\x00"), service.aad()...)
}

func (service *nodeService) loadAccess() error {
	path := service.accessPath()
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		service.access = accessStore{Schema: 1, Version: 1, Members: map[string]memberRecord{}}
		return nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return errAccessStorage
	}
	raw, err := readLimited(path, maxAccessBytes)
	if err != nil || len(raw) < service.aead.Overhead() {
		return errAccessStorage
	}
	cleartext, err := service.aead.Open(nil, nil, raw, service.accessAAD())
	var next accessStore
	if err != nil || decode(cleartext, &next) != nil || !next.valid() {
		return errAccessStorage
	}
	service.access = next
	return nil
}

// All access updates, including consumption of an OTP step, share service.mu.
// A nil map is a disabled store, distinct from a valid empty membership list.
func (service *nodeService) saveAccess(next accessStore) error {
	if service.access.Members == nil || service.broken || !next.valid() {
		return errAccessStorage
	}
	raw, err := json.Marshal(next)
	if err != nil || len(raw) > maxAccessBytes-service.aead.Overhead() {
		return errAccessStorage
	}
	encrypted := service.aead.Seal(nil, nil, raw, service.accessAAD())
	if err = atomicFile(service.accessPath(), encrypted); err != nil {
		// A rename followed by an uncertain directory sync must not leave
		// the old in-memory memberships authorized.
		if errors.Is(err, errSync) {
			service.access = accessStore{}
		}
		return errAccessStorage
	}
	service.access = next
	return nil
}

// verifyLogin runs the expensive password check outside the node lock.
// A membership change during that check invalidates the attempt.
func (a *App) loginSubject(ctx context.Context, key, code string) (string, uint64, bool) {
	id, _, delegated := strings.Cut(key, ".")
	if !delegated || !memberID(id) {
		return ownerID, 0, a.checkLogin(ctx, key, code)
	}
	ns := a.nodes
	if ns == nil || len(key) > 256 {
		return "", 0, false
	}
	ns.mu.Lock()
	m, ok := ns.access.Members[id]
	ns.mu.Unlock()
	if !ok {
		return "", 0, false
	}
	ok = a.verifyLogin(ctx, key, code, m.Login, true, func(tick int64) bool {
		ns.mu.Lock()
		defer ns.mu.Unlock()
		current, exists := ns.access.Members[id]
		if !exists || current.Revision != m.Revision || tick <= current.LastOTP || ctx.Err() != nil {
			return false
		}
		current.LastOTP = tick
		next := ns.access
		next.Members = maps.Clone(next.Members)
		next.Members[id] = current
		return ns.saveAccess(next) == nil
	})
	return id, m.Revision, ok
}

// Only a successful creation response carries these enrollment values.
type enrollment struct {
	Key string `json:"key,omitempty"`
	OTP string `json:"otp,omitempty"`
	QR  string `json:"qr,omitempty"`
}

func (a *App) enroll(id string) (credentials, enrollment, error) {
	select {
	case a.auth.working <- struct{}{}:
		defer func() { <-a.auth.working }()
	default:
		return credentials{}, enrollment{}, errHold
	}
	secret, err := totp.Generate(totp.GenerateOpts{Issuer: "Pathloom", AccountName: a.nodes.host + " (" + id + ")", SecretSize: 20})
	if err != nil {
		return credentials{}, enrollment{}, errInternal
	}
	im, err := secret.Image(400, 400)
	if err != nil {
		return credentials{}, enrollment{}, errInternal
	}
	var image bytes.Buffer
	if png.Encode(&image, im) != nil {
		return credentials{}, enrollment{}, errInternal
	}
	key := id + "." + token(32)
	salt := make([]byte, 16)
	rand.Read(salt)
	login := credentials{Schema: 1, Salt: salt, Digest: derive(key, salt), OTP: secret.Secret()}
	return login, enrollment{Key: key, OTP: login.OTP, QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(image.Bytes())}, nil
}
