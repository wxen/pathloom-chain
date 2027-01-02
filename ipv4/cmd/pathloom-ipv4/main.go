// Command pathloom-ipv4 manages private local enrollment files. It never
// invokes a shell or activates WireGuard, IP forwarding or packet filters.
package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/wxen/pathloom-chain/ipv4"
)

const usage = `pathloom-ipv4 • offline management for an owner-operated WireGuard gateway

  version
  demo        [-out NEW_DIR] [-ttl 1h]
  init        -state DIR -config gateway.json
  issue       -state DIR -id NAME -public device.pub -mode shared|dedicated [-ip IPv4]
  status      -state DIR
  pause       -state DIR -id NAME
  resume      -state DIR -id NAME
  revoke      -state DIR -id NAME
  approve     -state DIR -id NAME -name SERVICE -proto tcp|udp -listen PORT -port PORT -source IPv4/CIDR[,IPv4/CIDR]
  publish     -state DIR -name SERVICE -ttl DURATION
  unpublish   -state DIR -name SERVICE
  forget      -state DIR -name SERVICE
  export      -state DIR -id NAME -out DEVICE.grant.json
  gateway     -state DIR -out NEW_DIR
  gateway-profile -state DIR -bundle REV_DIR -key GATEWAY.key -out TEMP/plwg0.conf
  profile     -grant DEVICE.grant.json -key DEVICE.key -out NAME.conf -allow-default-ipv4 [-keepalive]

Ports are never opened by the CLI. Review the generated files before applying
them on a dedicated interface. Create each profile only on its owning host.
`

var (
	errStale  = errors.New("bundle does not match this registry revision or its files changed")
	errArgs   = errors.New("invalid arguments, see pathloom-ipv4 help")
	errState  = errors.New("state is locked or unavailable, check the private directory")
	errStore  = errors.New("cannot commit state, check the private directory and revision")
	errBundle = errors.New("cannot create complete bundle, discard any partial directory and choose a new path")
	confName  = regexp.MustCompile("^[a-zA-Z0-9_-]{1,15}[.]conf$")
)

const stateName = "ipv4.registry.json"

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now); err != nil {
		fmt.Fprintln(os.Stderr, "pathloom-ipv4:", err)
		os.Exit(1)
	}
}

type options struct {
	state, config, bundle, id, key, public, mode, ip, out, grant, name, proto, source string
	listen, port                                                                      uint
	ttl                                                                               time.Duration
	route, keepalive                                                                  bool
}

func parse(command string, args []string) (options, error) {
	var opt options
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	required := []*string{}
	field := func(p *string, name string) { f.StringVar(p, name, "", ""); required = append(required, p) }
	switch command {
	case "demo":
		f.StringVar(&opt.out, "out", "", "")
		f.DurationVar(&opt.ttl, "ttl", time.Hour, "")
	case "profile":
		field(&opt.grant, "grant")
		field(&opt.key, "key")
		field(&opt.out, "out")
		f.BoolVar(&opt.route, "allow-default-ipv4", false, "")
		f.BoolVar(&opt.keepalive, "keepalive", false, "")
	default:
		field(&opt.state, "state")
		switch command {
		case "init":
			field(&opt.config, "config")
		case "status":
		case "issue":
			field(&opt.id, "id")
			field(&opt.public, "public")
			field(&opt.mode, "mode")
			f.StringVar(&opt.ip, "ip", "", "")
		case "pause", "resume", "revoke":
			field(&opt.id, "id")
		case "export":
			field(&opt.id, "id")
			field(&opt.out, "out")
		case "gateway":
			field(&opt.out, "out")
		case "gateway-profile":
			field(&opt.bundle, "bundle")
			field(&opt.key, "key")
			field(&opt.out, "out")
		case "approve":
			field(&opt.id, "id")
			field(&opt.name, "name")
			field(&opt.proto, "proto")
			field(&opt.source, "source")
			f.UintVar(&opt.listen, "listen", 0, "")
			f.UintVar(&opt.port, "port", 0, "")
		case "publish":
			field(&opt.name, "name")
			f.DurationVar(&opt.ttl, "ttl", 0, "")
		case "unpublish", "forget":
			field(&opt.name, "name")
		default:
			return options{}, errArgs
		}
	}
	if f.Parse(args) != nil || f.NArg() != 0 {
		return options{}, errArgs
	}
	for _, p := range required {
		if *p == "" {
			return options{}, errArgs
		}
	}
	return opt, nil
}

func run(args []string, w io.Writer, clock func() time.Time) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, err := io.WriteString(w, usage)
		return err
	}
	if len(args) == 1 && args[0] == "version" {
		_, err := fmt.Fprintln(w, ipv4.Version)
		return err
	}
	command := args[0]
	o, err := parse(command, args[1:])
	if err != nil {
		return err
	}
	switch command {
	case "profile":
		return profile(o)
	case "demo":
		return demo(o, w, clock())
	case "init":
		b, err := input(o.config, ipv4.MaxJSON, false)
		if err != nil {
			return err
		}
		cfg, err := ipv4.ParseConfig(b)
		if err != nil {
			return err
		}
		reg, err := ipv4.New(cfg)
		if err != nil {
			return err
		}
		encoded, err := reg.Encode()
		if err != nil {
			return err
		}
		if err = os.Mkdir(o.state, 0700); err != nil && !os.IsExist(err) {
			return errDir
		}
		root, err := privateDir(o.state)
		if err != nil {
			return err
		}
		defer root.Close()
		if err = exclusive(root, stateName, encoded); err != nil {
			return err
		}
		return writeStatus(w, reg, clock())
	}
	root, err := privateDir(o.state)
	if err != nil {
		return err
	}
	defer root.Close()
	if root.Mkdir(".lock", 0700) != nil {
		return errState
	}
	defer root.Remove(".lock")
	b, err := readFile(root, stateName, ipv4.MaxJSON, true)
	if err != nil {
		return err
	}
	reg, err := ipv4.Open(b)
	if err != nil {
		return err
	}
	now := clock()
	switch command {
	case "status":
		return writeStatus(w, reg, now)
	case "gateway":
		return saveBundle(o.out, reg.Gateway(now))
	case "gateway-profile":
		return gatewayProfile(o, reg, now)
	case "export":
		g, err := reg.Grant(o.id)
		if err != nil {
			return err
		}
		data, err := json.MarshalIndent(g, "", "  ")
		if err != nil {
			return err
		}
		return output(o.out, append(data, '\n'))
	}
	if err = change(reg, command, o, now); err != nil {
		return err
	}
	encoded, err := reg.Encode()
	if err != nil {
		return err
	}
	if err = exclusive(root, ".pending", encoded); err != nil {
		return errStore
	}
	if err = root.Rename(".pending", stateName); err != nil {
		root.Remove(".pending")
		return errStore
	}
	return writeStatus(w, reg, now)
}

func change(reg *ipv4.Registry, command string, o options, now time.Time) error {
	switch command {
	case "issue":
		b, err := input(o.public, 64, false)
		if err != nil {
			return err
		}
		key, err := ipv4.KeyFile(b)
		if err != nil {
			return err
		}
		var ip netip.Addr
		if o.ip != "" {
			ip, err = netip.ParseAddr(o.ip)
			if err != nil {
				return errArgs
			}
		}
		return reg.Issue(o.id, key, o.mode, ip)
	case "pause", "resume", "revoke":
		return reg.SetState(o.id, map[string]string{"pause": ipv4.Paused, "resume": ipv4.Active, "revoke": ipv4.Revoked}[command])
	case "approve":
		if o.listen == 0 || o.listen > 65535 || o.port == 0 || o.port > 65535 {
			return errArgs
		}
		s := ipv4.Service{Device: o.id, Name: o.name, Protocol: o.proto, Listen: uint16(o.listen), Port: uint16(o.port)}
		for _, raw := range strings.Split(o.source, ",") {
			p, err := netip.ParsePrefix(raw)
			if err != nil {
				return errArgs
			}
			s.Sources = append(s.Sources, p)
		}
		return reg.Approve(s)
	case "publish":
		return reg.Publish(o.name, o.ttl, now)
	case "unpublish":
		return reg.Unpublish(o.name)
	case "forget":
		return reg.Forget(o.name)
	default:
		return errArgs
	}
}

func writeStatus(w io.Writer, reg *ipv4.Registry, now time.Time) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(reg.Status(now))
}

func profile(o options) error {
	if !o.route || !confName.MatchString(filepath.Base(o.out)) {
		return errArgs
	}
	b, err := input(o.grant, ipv4.MaxJSON, false)
	if err != nil {
		return err
	}
	g, err := ipv4.ParseGrant(b)
	if err != nil {
		return err
	}
	key, err := input(o.key, 64, true)
	if err != nil {
		return err
	}
	defer clear(key)
	secret, err := g.Profile(key, o.route, o.keepalive)
	if err != nil {
		return err
	}
	defer clear(secret)
	return output(o.out, secret)
}

type bundleFile struct{ name, data string }

func bundleFiles(b ipv4.Bundle) ([]bundleFile, error) {
	summary, err := json.MarshalIndent(b.Summary, "", "  ")
	if err != nil {
		return nil, errBundle
	}
	return []bundleFile{
		{"attach.nft", b.Attach}, {"disable.nft", b.Disable}, {"rules.nft", b.Rules}, {"peers.txt", b.Peers},
		{"summary.json", string(summary) + "\n"},
	}, nil
}

func saveBundle(path string, b ipv4.Bundle) error {
	files, err := bundleFiles(b)
	if err != nil || os.Mkdir(path, 0700) != nil {
		return errBundle
	}
	dir, err := privateDir(path)
	if err != nil {
		return errBundle
	}
	defer dir.Close()
	for _, item := range files {
		if exclusive(dir, item.name, []byte(item.data)) != nil {
			return errBundle
		}
	}
	return nil
}

func gatewayProfile(o options, reg *ipv4.Registry, now time.Time) error {
	if filepath.Base(o.out) != ipv4.Interface+".conf" {
		return errArgs
	}
	dir, err := privateDir(o.bundle)
	if err != nil {
		return errStale
	}
	defer dir.Close()
	b, err := readFile(dir, "summary.json", ipv4.MaxJSON, true)
	var stamp struct {
		GeneratedAt int64 `json:"generatedAt"`
	}
	if err != nil || json.Unmarshal(b, &stamp) != nil || stamp.GeneratedAt < 1 || stamp.GeneratedAt > now.Unix() {
		return errStale
	}
	files, err := bundleFiles(reg.Gateway(time.Unix(stamp.GeneratedAt, 0)))
	if err != nil {
		return errStale
	}
	for _, item := range files {
		got, err := readFile(dir, item.name, ipv4.MaxJSON, true)
		if err != nil || !bytes.Equal(got, []byte(item.data)) {
			return errStale
		}
	}
	key, err := input(o.key, 64, true)
	if err != nil {
		return err
	}
	defer clear(key)
	profile, err := reg.GatewayProfile(key)
	if err != nil {
		return err
	}
	defer clear(profile)
	return output(o.out, profile)
}

func demo(o options, w io.Writer, now time.Time) error {
	key := func() (string, error) {
		k, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()), nil
	}
	gateway, err := key()
	if err != nil {
		return err
	}
	r, err := ipv4.New(ipv4.Config{Schema: ipv4.Schema, Environment: "example", PublicKey: gateway,
		Endpoint: netip.MustParseAddrPort("192.0.2.10:51820"), Subnet: netip.MustParsePrefix("10.71.0.0/24"),
		WAN: "eth0", Capacity: 8, HostTable: "pathloom_host", ReservedTCP: []uint16{22, 80, 443, 8443},
		SharedIPv4: netip.MustParseAddr("192.0.2.10"), DedicatedIPv4: []netip.Addr{netip.MustParseAddr("192.0.2.11")}})
	if err != nil {
		return err
	}
	for i, mode := range []string{ipv4.Shared, ipv4.Dedicated} {
		pub, err := key()
		if err != nil {
			return err
		}
		var addr netip.Addr
		if i == 1 {
			addr = netip.MustParseAddr("192.0.2.11")
		}
		if err = r.Issue([]string{"laptop", "phone"}[i], pub, mode, addr); err != nil {
			return err
		}
	}
	if err = r.Approve(ipv4.Service{Name: "web", Device: "laptop", Protocol: "tcp", Listen: 18443, Port: 443,
		Sources: []netip.Prefix{netip.MustParsePrefix("198.51.100.7/32")}}); err != nil {
		return err
	}
	if err = r.Publish("web", o.ttl, now); err != nil {
		return err
	}
	if o.out != "" {
		if err = saveBundle(o.out, r.Gateway(now)); err != nil {
			return err
		}
	}
	return writeStatus(w, r, now)
}
