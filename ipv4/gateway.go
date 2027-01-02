package ipv4

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// Bundle contains no private keys. Apply Attach only on first installation,
// then Rules on each update, or Disable to fail closed. Peers is for review
// only. Use GatewayProfile to build a complete local wg syncconf input.
type Bundle struct {
	Summary Summary
	Peers   string
	Attach  string
	Rules   string
	Disable string
}

type Summary struct {
	Status
	Interface     string         `json:"interface"`
	Address       netip.Prefix   `json:"address"`
	PublicKey     string         `json:"publicKey"`
	Endpoint      netip.AddrPort `json:"endpoint"`
	LocalEndpoint netip.Addr     `json:"localEndpoint"`
	LocalExits    []netip.Addr   `json:"localExits"`
	WAN           string         `json:"wan"`
	HostTable     string         `json:"hostTable,omitempty"`
	GeneratedAt   int64          `json:"generatedAt"`
}

func (r *Registry) Gateway(now time.Time) Bundle {
	c := r.r.Config
	summary := Summary{Status: r.Status(now), Interface: Interface,
		Address: netip.PrefixFrom(c.Subnet.Addr().Next(), c.Subnet.Bits()), PublicKey: c.PublicKey,
		Endpoint: c.Endpoint, LocalEndpoint: c.local(c.Endpoint.Addr()), LocalExits: []netip.Addr{}, WAN: c.WAN, HostTable: c.HostTable, GeneratedAt: now.Unix()}
	var peers strings.Builder
	peers.WriteString("Public inventory only. Use gateway-profile for wg syncconf.\n")
	for _, d := range r.r.Devices {
		if d.State == Active {
			local := c.local(d.Exit)
			if !slices.Contains(summary.LocalExits, local) {
				summary.LocalExits = append(summary.LocalExits, local)
			}
			peers.WriteString(d.publicPeer())
		}
	}
	return Bundle{Summary: summary, Peers: peers.String(), Attach: c.attach(), Rules: r.firewall(now, true), Disable: r.firewall(now, false)}
}

// GatewayProfile returns a complete secret wg syncconf input. Omitting the
// interface private key can clear the running key on some WireGuard versions.
// Keep this on the gateway and clear the result after the temporary handoff.
func (r *Registry) GatewayProfile(private []byte) ([]byte, error) {
	public, err := PublicKey(private)
	if err != nil || public != r.r.Config.PublicKey {
		return nil, ErrPrivateKey
	}
	data := make([]byte, 0, 128+len(r.r.Devices)*128)
	data = append(data, "[Interface]\nPrivateKey = "...)
	data = append(data, oneLine(private)...)
	data = append(data, fmt.Sprintf("\nListenPort = %d\n", r.r.Config.Endpoint.Port())...)
	for _, d := range r.r.Devices {
		if d.State == Active {
			data = append(data, d.publicPeer()...)
		}
	}
	return data, nil
}

// The first transaction fails as a whole on name conflicts. Later updates
// only flush single owned chains. Never flush a host table or its base chains.
func (c Config) attach() string {
	var out strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }
	line("# Pathloom IPv4. One-time installation with the tunnel disabled.")
	line("create table ip %s { comment \"pathloom-ipv4-v1\"; }", Table)
	line("create chain ip %s pl4_input { type filter hook input priority -20; policy accept; }", Table)
	line("create chain ip %s pl4_forward { type filter hook forward priority -20; policy accept; }", Table)
	line("create chain ip %s pl4_dnat { type nat hook prerouting priority -105; policy accept; }", Table)
	line("create chain ip %s pl4_snat { type nat hook postrouting priority 95; policy accept; }", Table)
	if c.HostTable != "" {
		for _, chain := range []string{"input", "forward"} {
			line("create chain inet %s pl4_%s", c.HostTable, chain)
			line("insert rule inet %s %s jump pl4_%s comment \"pathloom-ipv4-%s\"", c.HostTable, chain, chain, chain)
		}
	}
	for _, family := range c.filterTables() {
		line("add rule %s pl4_input iifname %q drop", family, Interface)
		line("add rule %s pl4_forward iifname %q drop", family, Interface)
		line("add rule %s pl4_forward oifname %q drop", family, Interface)
	}
	return out.String()
}

func (c Config) filterTables() []string {
	tables := []string{"ip " + Table}
	if c.HostTable != "" {
		tables = append(tables, "inet "+c.HostTable)
	}
	return tables
}

func nftSet[T fmt.Stringer](values []T) string {
	list := make([]string, len(values))
	for i, v := range values {
		list[i] = v.String()
	}
	return "{ " + strings.Join(list, ", ") + " }"
}

func (r *Registry) firewall(now time.Time, enable bool) string {
	c := r.r.Config
	var out strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }
	tables := c.filterTables()
	line("# Pathloom IPv4. %s registry. Revision %d. Enabled %t.", c.Environment, r.r.Revision, enable)
	for _, table := range tables {
		line("flush chain %s pl4_input", table)
		line("flush chain %s pl4_forward", table)
	}
	line("flush chain ip %s pl4_dnat", Table)
	line("flush chain ip %s pl4_snat", Table)
	filter := func(chain, format string, args ...any) {
		rule := fmt.Sprintf(format, args...)
		for _, table := range tables {
			line("add rule %s pl4_%s %s", table, chain, rule)
		}
	}
	in := func(format string, args ...any) { filter("input", format, args...) }
	fwd := func(format string, args ...any) { filter("forward", format, args...) }

	in("iifname %q drop", Interface)
	var active []netip.Addr
	if enable {
		for _, d := range r.r.Devices {
			if d.State == Active {
				active = append(active, d.Tunnel)
			}
		}
	}
	if len(active) > 0 {
		in("iifname %q ip daddr %s udp dport %d ct state { new, established } accept", c.WAN, c.local(c.Endpoint.Addr()), c.Endpoint.Port())
	}
	// Do not fall through to a host's established-connection rule on disable.
	in("iifname %q ip daddr %s udp dport %d drop", c.WAN, c.local(c.Endpoint.Addr()), c.Endpoint.Port())
	// A failed source check must never fall back to a listener on the host.
	// Deny on INPUT only. Authorized packets were already DNATed in PREROUTING.
	for _, s := range r.r.Services {
		d := r.device(s.Device)
		local := c.local(d.Exit)
		in("iifname %q ip daddr %s %s dport %d drop", c.WAN, local, s.Protocol, s.Listen)
		if !enable || d.State != Active || s.status(now) != "published" {
			continue
		}
		sources := nftSet(s.Sources)
		// Evaluate absolute bounds on both directions of every packet, even
		// when an old NAT/conntrack entry outlives the approval window.
		window := fmt.Sprintf("meta time >= %d meta time < %d", s.From, s.Until)
		line("add rule ip %s pl4_dnat iifname %q ip saddr %s ip daddr %s %s dport %d %s dnat to %s:%d",
			Table, c.WAN, sources, local, s.Protocol, s.Listen, window, d.Tunnel, s.Port)
		match := fmt.Sprintf("ct status dnat ct original ip daddr %s ct original proto-dst %d %s", local, s.Listen, window)
		fwd("iifname %q oifname %q ip saddr %s ip daddr %s %s dport %d ct direction original ct state { new, established } %s accept",
			c.WAN, Interface, sources, d.Tunnel, s.Protocol, s.Port, match)
		fwd("iifname %q oifname %q ip saddr %s ip daddr %s %s sport %d ct direction reply ct state established %s accept",
			Interface, c.WAN, d.Tunnel, sources, s.Protocol, s.Port, match)
	}
	if len(active) > 0 {
		// Reject access to the gateway, other peers and special/private IPv4.
		// A demo additionally limits its own egress to the TEST-NET ranges.
		if c.Environment == "example" {
			fwd("iifname %q ip daddr != %s drop", Interface, nftSet(documentation))
		} else {
			fwd("iifname %q ip daddr %s drop", Interface, nftSet(special))
		}
		own := []netip.Addr{c.SharedIPv4}
		if c.Endpoint.Addr() != c.SharedIPv4 {
			own = append(own, c.Endpoint.Addr())
		}
		own = append(own, c.DedicatedIPv4...)
		fwd("iifname %q ip daddr %s drop", Interface, nftSet(own))
		// A conntrack reply to a DNAT publication is not a new outbound
		// connection. Never use a blanket 'established accept' here.
		for group := range slices.Chunk(active, 128) {
			peers := nftSet(group)
			fwd("iifname %q oifname %q ip saddr %s ct direction original ct state { new, established } accept", Interface, c.WAN, peers)
			fwd("iifname %q oifname %q ip daddr %s ct direction reply ct status snat ct state { established, related } accept", c.WAN, Interface, peers)
		}
		for _, d := range r.r.Devices {
			if d.State != Active {
				continue
			}
			line("add rule ip %s pl4_snat iifname %q oifname %q ip saddr %s ct direction original snat to %s",
				Table, Interface, c.WAN, d.Tunnel, c.local(d.Exit))
		}
	}
	fwd("iifname %q drop", Interface)
	fwd("oifname %q drop", Interface)
	return out.String()
}
