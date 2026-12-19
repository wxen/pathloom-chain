package chain

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Optional short-lived permission from a local, operator-selected service.
// The control plane is deliberately independent of this lease.
type readiness struct {
	Schema  int    `json:"schema"`
	Ready   bool   `json:"ready"`
	Checked int64  `json:"checked"`
	Reason  string `json:"reason"`
}

func (a *App) leaseState() readiness {
	if a.cfg.Web == nil || a.cfg.Web.Readiness == "" {
		return readiness{Schema: 1, Ready: true, Reason: "not-configured"}
	}
	hold := readiness{Schema: 1, Reason: "unknown"}
	path := a.cfg.Web.Readiness
	directory := filepath.Dir(path)
	resolved, e := filepath.EvalSymlinks(directory)
	if e != nil || filepath.Clean(resolved) != directory {
		return hold
	}
	dir, e := os.Lstat(directory)
	if e != nil || !dir.IsDir() || !privateOwner(dir, 0700) {
		return hold
	}
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if e != nil {
		return hold
	}
	f := os.NewFile(uintptr(fd), "lease")
	defer f.Close()
	fi, e := f.Stat()
	if e != nil || !fi.Mode().IsRegular() || !privateOwner(fi, 0600) || fi.Size() > 512 {
		return hold
	}
	node, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || node.Nlink != 1 {
		return hold
	}
	b, e := io.ReadAll(io.LimitReader(f, 513))
	var l readiness
	if e != nil || len(b) > 512 || decode(b, &l) != nil || l.Schema != 1 || l.Checked < 1 {
		return hold
	}
	now := a.now()
	if l.Checked > now.Unix() || now.Unix()-l.Checked >= 10 || now.Sub(fi.ModTime()) > 10*time.Second || fi.ModTime().After(now.Add(time.Second)) {
		hold.Reason = "stale"
		return hold
	}
	if l.Ready && l.Reason == "ok" {
		return l
	}
	switch l.Reason {
	case "link", "address", "route", "wireless", "changed", "filter", "unknown":
		if !l.Ready {
			return l
		}
	}
	return hold
}
func privateOwner(fi os.FileInfo, perm os.FileMode) bool {
	node, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(node.Uid) == os.Geteuid() && fi.Mode().Perm() == perm
}

// A changed scope never amounts to removing an existing readiness requirement.
// Local management and fixed loopback reads remain available for remediation.
func (a *App) networkLease(d *database) readiness {
	if d.WebScope != webIdentity(a.cfg) {
		return readiness{Schema: 1, Reason: "scope"}
	}
	return a.leaseState()
}
