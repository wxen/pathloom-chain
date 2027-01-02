package ipv4

import (
	"errors"
	"net/netip"
	"regexp"
	"slices"
)

const (
	Version     = "0.1.0"
	Schema      = 1
	Interface   = "plwg0"
	Table       = "pathloom_ipv4"
	MaxDevices  = 1024
	MaxServices = 128
	maxIssued   = 8192
)

var (
	ErrConfig    = errors.New("invalid gateway, check assigned IPv4 addresses, keys, subnet, WAN and capacity")
	idPattern    = regexp.MustCompile("^[a-z][a-z0-9-]{0,39}$")
	tablePattern = regexp.MustCompile("^[a-z][a-z0-9_]{0,30}$")
	wanPattern   = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,14}$")
)

// Mapping identifies the actual local address of a provider's one-to-one NAT.
// Omit it for addresses directly assigned to the WAN interface.
type Mapping struct {
	PublicIPv4 netip.Addr `json:"publicIPv4"`
	LocalIPv4  netip.Addr `json:"localIPv4"`
}

// Config is an operator assertion of resources already assigned by a provider.
// An example registry accepts only TEST-NET addresses for external resources.
type Config struct {
	Schema        int            `json:"schema"`
	Environment   string         `json:"environment"`
	Endpoint      netip.AddrPort `json:"endpoint"`
	PublicKey     string         `json:"publicKey"`
	Subnet        netip.Prefix   `json:"subnet"`
	Capacity      int            `json:"capacity"`
	WAN           string         `json:"wan"`
	HostTable     string         `json:"hostTable,omitempty"`
	ReservedTCP   []uint16       `json:"reservedTCP,omitempty"`
	ReservedUDP   []uint16       `json:"reservedUDP,omitempty"`
	SharedIPv4    netip.Addr     `json:"sharedIPv4"`
	DedicatedIPv4 []netip.Addr   `json:"dedicatedIPv4,omitempty"`
	Mapping       []Mapping      `json:"mapping,omitempty"`
}

// Conservative exclusions for public service sources, assigned addresses and
// peer egress. Check the IANA IPv4 Special-Purpose Address Registry on updates.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.31.196.0/24"), netip.MustParsePrefix("192.52.193.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("192.175.48.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("240.0.0.0/4"),
}

var documentation = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
}

func (c Config) external(ip netip.Addr) bool {
	if !ip.Is4() {
		return false
	}
	if c.Environment == "example" {
		return slices.ContainsFunc(documentation, func(p netip.Prefix) bool { return p.Contains(ip) })
	}
	return c.Environment == "assigned" && !slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func (c Config) local(public netip.Addr) netip.Addr {
	for _, m := range c.Mapping {
		if m.PublicIPv4 == public {
			return m.LocalIPv4
		}
	}
	return public
}

func (c Config) validate() error {
	if c.Schema != Schema || !c.external(c.Endpoint.Addr()) || c.Endpoint.Port() == 0 ||
		!validPublicKey(c.PublicKey) || !wanPattern.MatchString(c.WAN) || c.WAN == "lo" || c.WAN == Interface ||
		!c.Subnet.Addr().Is4() || !c.Subnet.Addr().IsPrivate() || c.Subnet != c.Subnet.Masked() ||
		c.Subnet.Bits() < 16 || c.Subnet.Bits() > 30 || c.Capacity < 1 || c.Capacity > MaxDevices ||
		c.Capacity > (1<<(32-c.Subnet.Bits()))-3 || !c.external(c.SharedIPv4) ||
		len(c.DedicatedIPv4) > MaxDevices || len(c.Mapping) > len(c.DedicatedIPv4)+1 {
		return ErrConfig
	}
	if c.HostTable != "" && !tablePattern.MatchString(c.HostTable) {
		return ErrConfig
	}
	for _, list := range [][]uint16{c.ReservedTCP, c.ReservedUDP} {
		if len(list) > 512 {
			return ErrConfig
		}
		for i, port := range list {
			if port == 0 || slices.Contains(list[:i], port) {
				return ErrConfig
			}
		}
	}
	if slices.Contains(c.ReservedUDP, c.Endpoint.Port()) {
		return ErrConfig
	}
	public := map[netip.Addr]bool{c.SharedIPv4: true}
	for _, a := range c.DedicatedIPv4 {
		if !c.external(a) || public[a] || a == c.Endpoint.Addr() {
			return ErrConfig
		}
		public[a] = true
	}
	locals := map[netip.Addr]bool{}
	for _, m := range c.Mapping {
		if !public[m.PublicIPv4] || !m.LocalIPv4.Is4() || !m.LocalIPv4.IsPrivate() ||
			c.Subnet.Contains(m.LocalIPv4) || locals[m.LocalIPv4] {
			return ErrConfig
		}
		locals[m.LocalIPv4] = true
		delete(public, m.PublicIPv4)
	}
	return nil
}

// ParseConfig accepts a single, bounded, secret-free JSON object.
func ParseConfig(b []byte) (Config, error) {
	c, err := decode[Config](b)
	if err != nil {
		return Config{}, err
	}
	if err = c.validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}
