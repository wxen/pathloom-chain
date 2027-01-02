package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/wxen/pathloom-chain/ipv4"
)

func testKey(t *testing.T) ([]byte, string) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	assertOK(t, err)
	return []byte(base64.StdEncoding.EncodeToString(key.Bytes())), base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

func assertOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS != "windows" {
		assertOK(t, os.Chmod(dir, 0700))
	}
	return dir
}

func invoke(t *testing.T, success bool, args ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out, func() time.Time { return time.Unix(1800000000, 0) })
	if success && err != nil {
		t.Fatal(args[0], err)
	}
	if !success && (err == nil || out.Len() != 0) {
		t.Fatal("expected a silent failure")
	}
	if err != nil && strings.Contains(err.Error(), "SENSITIVE") {
		t.Fatal("sensitive error")
	}
	return out.Bytes()
}

func TestCLI(t *testing.T) {
	dir := testDir(t)
	path := func(file string) string { return filepath.Join(dir, file) }
	gatewayPrivate, gw := testKey(t)
	private, pub := testKey(t)
	_, other := testKey(t)
	config := ipv4.Config{Schema: ipv4.Schema, Environment: "example", PublicKey: gw,
		Endpoint: netip.MustParseAddrPort("192.0.2.10:51820"), SharedIPv4: netip.MustParseAddr("192.0.2.10"),
		Subnet: netip.MustParsePrefix("10.71.0.0/24"), Capacity: 8, WAN: "eth0", HostTable: "pathloom_host",
		DedicatedIPv4: []netip.Addr{netip.MustParseAddr("192.0.2.11")}, ReservedTCP: []uint16{22, 80, 443, 8443}}
	data, err := json.Marshal(config)
	assertOK(t, err)
	for file, b := range map[string][]byte{"config.json": data, "device.pub": []byte(pub + "\n"), "device.key": private, "gateway.key": gatewayPrivate, "other.pub": []byte(other)} {
		assertOK(t, os.WriteFile(path(file), b, 0600))
	}
	state := path("state")
	reg := filepath.Join(state, stateName)
	do := func(ok bool, command string, args ...string) []byte {
		t.Helper()
		result := invoke(t, ok, append([]string{command, "-state", state}, args...)...)
		if bytes.Contains(result, private) || bytes.Contains(result, []byte(pub)) {
			t.Fatal("key in command output")
		}
		return result
	}
	do(true, "init", "-config", path("config.json"))
	do(false, "init", "-config", path("config.json"))
	do(true, "issue", "-id", "laptop", "-public", path("device.pub"), "-mode", "shared")
	do(true, "issue", "-id", "phone", "-public", path("other.pub"), "-mode", "dedicated", "-ip", "192.0.2.11")
	do(true, "approve", "-id", "laptop", "-name", "web", "-listen", "18443", "-port", "443", "-proto", "tcp", "-source", "198.51.100.7/32,198.51.100.8/32")
	do(true, "publish", "-name", "web", "-ttl", "3m")
	do(false, "publish", "-name", "web", "-ttl", "3m")
	do(true, "export", "-id", "laptop", "-out", path("grant.json"))
	do(false, "export", "-id", "laptop", "-out", path("grant.json"))
	profile := []string{"profile", "-grant", path("grant.json"), "-key", path("device.key"), "-out", path("phone.conf")}
	invoke(t, false, profile...)
	profile = append(profile, "-allow-default-ipv4", "-keepalive")
	if len(invoke(t, true, profile...)) != 0 {
		t.Fatal("profile emitted to terminal")
	}
	invoke(t, false, profile...)
	b, err := os.ReadFile(path("phone.conf"))
	assertOK(t, err)
	if !bytes.Contains(b, private) || bytes.Contains(b, []byte(other)) {
		t.Fatal("invalid local profile")
	}
	do(true, "gateway", "-out", path("bundle"))
	do(false, "gateway", "-out", path("bundle"))
	do(false, "gateway-profile", "-bundle", path("bundle"), "-key", path("device.key"), "-out", path("plwg0.conf"))
	do(true, "gateway-profile", "-bundle", path("bundle"), "-key", path("gateway.key"), "-out", path("plwg0.conf"))
	gatewayData, err := os.ReadFile(path("plwg0.conf"))
	assertOK(t, err)
	if !bytes.Contains(gatewayData, gatewayPrivate) || bytes.Contains(gatewayData, private) || !bytes.Contains(gatewayData, []byte(pub)) {
		t.Fatal("incorrect gateway key or missing peer")
	}
	assertOK(t, os.Remove(path("plwg0.conf")))
	assertOK(t, os.WriteFile(path("bundle/peers.txt"), []byte("modified"), 0600))
	do(false, "gateway-profile", "-bundle", path("bundle"), "-key", path("gateway.key"), "-out", path("plwg0.conf"))
	do(true, "gateway", "-out", path("original"))
	for _, file := range []string{reg, path("grant.json"), path("bundle/summary.json"), path("bundle/peers.txt"), path("bundle/attach.nft"), path("bundle/rules.nft"), path("bundle/disable.nft")} {
		info, err := os.Stat(file)
		assertOK(t, err)
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatal("unprotected output")
		}
		b, err := os.ReadFile(file)
		assertOK(t, err)
		if bytes.Contains(b, private) {
			t.Fatal("device secret escaped private profile")
		}
	}
	do(true, "unpublish", "-name", "web")
	do(false, "gateway-profile", "-bundle", path("original"), "-key", path("gateway.key"), "-out", path("plwg0.conf"))
	do(true, "forget", "-name", "web")
	do(true, "pause", "-id", "laptop")
	do(false, "export", "-id", "laptop", "-out", path("paused.grant.json"))
	do(true, "resume", "-id", "laptop")
	do(true, "revoke", "-id", "laptop")
	do(false, "resume", "-id", "laptop")
	b = do(true, "status")
	var s ipv4.Status
	assertOK(t, json.Unmarshal(b, &s))
	if s.Capacity.Revoked != 1 || s.Capacity.Active != 1 || s.Gateway != "not-checked" {
		t.Fatal("bad final status")
	}
	assertOK(t, os.Mkdir(filepath.Join(state, ".lock"), 0700))
	do(false, "revoke", "-id", "phone")
	assertOK(t, os.Remove(filepath.Join(state, ".lock")))
	assertOK(t, os.WriteFile(filepath.Join(state, ".pending"), []byte("stale"), 0600))
	do(false, "revoke", "-id", "phone")
	if !bytes.Equal(b, do(true, "status")) {
		t.Fatal("failed mutation changed state")
	}
}

func TestDemoAndUsage(t *testing.T) {
	dir := testDir(t)
	bundle := filepath.Join(dir, "lab")
	if !bytes.Contains(invoke(t, true, "demo", "-out", bundle, "-ttl", "1h"), []byte("example")) {
		t.Fatal("demo environment missing")
	}
	invoke(t, false, "demo", "-out", bundle)
	invoke(t, false, "demo", "-ttl", "25h")
	for _, cmd := range [][]string{nil, {"help"}, {"version"}} {
		if len(invoke(t, true, cmd...)) == 0 {
			t.Fatal("missing help or version")
		}
	}
	for _, cmd := range [][]string{{"SENSITIVE"}, {"profile", "-key", "SENSITIVE"}, {"init", "-state", "SENSITIVE"}, {"issue", "-SENSITIVE"},
		{"version", "-x"}, {"status", "-state", dir, "SENSITIVE"}, {"approve", "-port", "-1"}, {"publish", "-ttl", "SENSITIVE"}} {
		invoke(t, false, cmd...)
	}
}

func TestProtectedFiles(t *testing.T) {
	dir := testDir(t)
	path := func(file string) string { return filepath.Join(dir, file) }
	write := func(file string, mode os.FileMode) { assertOK(t, os.WriteFile(path(file), []byte("sensitive"), mode)) }
	write("device.key", 0600)
	if _, err := input(path("device.key"), 8, true); err == nil {
		t.Fatal("oversized input accepted")
	}
	if err := output(path("device.key"), []byte("replacement")); err == nil {
		t.Fatal("overwrite permitted")
	}
	if runtime.GOOS == "windows" {
		return
	}
	assertOK(t, os.Symlink(path("device.key"), path("link.key")))
	assertOK(t, os.Link(path("device.key"), path("hard.key")))
	for _, name := range []string{"link.key", "hard.key", "device.key"} {
		if _, err := input(path(name), 64, true); err == nil {
			t.Fatal("link accepted")
		}
	}
	write("other.key", 0600)
	assertOK(t, os.Chmod(path("other.key"), 0644))
	if _, err := input(path("other.key"), 64, true); err == nil {
		t.Fatal("readable private key accepted")
	}
	assertOK(t, os.Chmod(dir, 0755))
	if err := output(path("public.conf"), []byte("secret")); err == nil {
		t.Fatal("public directory accepted")
	}
}

func TestRejectedPorts(t *testing.T) {
	for _, o := range []options{{listen: 0, port: 80}, {listen: 65536, port: 80}, {listen: 8888, port: 65537}, {listen: 8888, port: 443, source: "bad"}} {
		if change(nil, "approve", o, time.Now()) == nil {
			t.Fatal("invalid port or source accepted")
		}
	}
}
