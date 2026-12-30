package chain

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// CheckCopy opens an existing, private rehearsal copy with the service's
// normal readers. It never opens a listener or returns credential material.
// Operators must use a copy because opening a store can reconcile counters.
func CheckCopy(c Config, dir string, out io.Writer) error {
	invalid := errors.New("cannot validate the private rehearsal copy")
	if c.Role != Hub || c.Nodes == nil || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return invalid
	}
	if target, e := filepath.EvalSymlinks(dir); e != nil || target != dir {
		return invalid
	}
	if info, e := os.Lstat(dir); e != nil || !info.IsDir() || !privateOwner(info, 0700) {
		return invalid
	}
	for _, name := range []string{"rehearsal.flag", "state.json", "auth.json", "nodes.v1.enc"} {
		info, e := os.Lstat(filepath.Join(dir, name))
		if e != nil || !info.Mode().IsRegular() || !privateOwner(info, 0600) {
			return invalid
		}
	}
	if b, e := readLimited(filepath.Join(dir, "rehearsal.flag"), 64); e != nil || string(b) != "offline-copy-v1\n" {
		return invalid
	}
	a, e := Open(c, dir)
	if e != nil {
		return invalid
	}
	defer a.Close()
	if _, e := os.Lstat(filepath.Join(dir, "lan.v1.json")); !errors.Is(e, os.ErrNotExist) && !a.lanAvailable() {
		return invalid
	}
	n := a.nodes
	if !n.access.valid() {
		return invalid
	}
	seats := 0
	if a.lanAvailable() {
		seats = len(a.lan.sites)
	}
	enabled := 0
	for _, grant := range n.db.Credentials {
		if grant.Enabled {
			enabled++
		}
	}
	return json.NewEncoder(out).Encode(map[string]any{"valid": true, "rehearsal": true, "nodes": len(n.db.Credentials), "enabled": enabled,
		"policies": len(n.db.Policies), "subscriptions": len(n.db.Subscriptions), "members": len(n.access.Members),
		"gateways": seats, "otp": c.RequireOTP, "version": n.db.Version})
}
