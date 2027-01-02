package ipv4

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
)

// Grant contains exactly one device's public enrollment details. Verify the
// gateway public key using an independent trusted channel before activating.
type Grant struct {
	Schema      int            `json:"schema"`
	Environment string         `json:"environment"`
	ID          string         `json:"id"`
	Revision    uint64         `json:"revision"`
	DeviceKey   string         `json:"devicePublicKey"`
	GatewayKey  string         `json:"gatewayPublicKey"`
	Endpoint    netip.AddrPort `json:"endpoint"`
	Tunnel      netip.Addr     `json:"tunnel"`
	Mode        string         `json:"mode"`
	Exit        netip.Addr     `json:"exit"`
	AllowedIPs  string         `json:"allowedIPs"`
}

var ErrGrant = errors.New("invalid device grant or unconfirmed IPv4 default route")

func (r *Registry) Grant(id string) (Grant, error) {
	d := r.device(id)
	if d == nil || d.State != Active {
		return Grant{}, ErrState
	}
	c := r.r.Config
	return Grant{Schema: Schema, Environment: c.Environment, ID: id, Revision: r.r.Revision,
		DeviceKey: d.PublicKey, GatewayKey: c.PublicKey, Endpoint: c.Endpoint, Tunnel: d.Tunnel,
		Mode: d.Mode, Exit: d.Exit, AllowedIPs: "0.0.0.0/0"}, nil
}

func (g Grant) validate() error {
	c := Config{Environment: g.Environment}
	if g.Schema != Schema || g.Revision == 0 || !idPattern.MatchString(g.ID) || !validPublicKey(g.DeviceKey) ||
		!validPublicKey(g.GatewayKey) || g.DeviceKey == g.GatewayKey || !c.external(g.Endpoint.Addr()) ||
		g.Endpoint.Port() == 0 || !g.Tunnel.Is4() || !g.Tunnel.IsPrivate() ||
		(g.Mode != Shared && g.Mode != Dedicated) || !c.external(g.Exit) ||
		(g.Mode == Dedicated && g.Exit == g.Endpoint.Addr()) || g.AllowedIPs != "0.0.0.0/0" {
		return ErrGrant
	}
	return nil
}

func ParseGrant(data []byte) (Grant, error) {
	g, err := decode[Grant](data)
	if err != nil {
		return Grant{}, err
	}
	if err = g.validate(); err != nil {
		return Grant{}, err
	}
	return g, nil
}

// Profile returns a secret wg-quick file in memory. Protect both byte slices
// and clear them when done. The caller must explicitly opt into IPv4 routing.
// Keepalive is useful for inbound access to idle devices behind NAT.
func (g Grant) Profile(private []byte, defaultIPv4, keepalive bool) ([]byte, error) {
	if err := g.validate(); err != nil || !defaultIPv4 {
		return nil, ErrGrant
	}
	public, err := PublicKey(private)
	if err != nil || public != g.DeviceKey {
		return nil, ErrPrivateKey
	}
	data := make([]byte, 0, 512)
	data = append(data, "[Interface]\nPrivateKey = "...)
	data = append(data, oneLine(private)...)
	data = append(data, "\nAddress = "...)
	data = append(data, g.Tunnel.String()...)
	data = append(data, "/32\n\n[Peer]\nPublicKey = "...)
	data = append(data, g.GatewayKey...)
	data = append(data, "\nEndpoint = "...)
	data = append(data, g.Endpoint.Addr().String()...)
	data = append(data, ':')
	data = strconv.AppendUint(data, uint64(g.Endpoint.Port()), 10)
	data = append(data, "\nAllowedIPs = 0.0.0.0/0\n"...)
	if keepalive {
		data = append(data, "PersistentKeepalive = 25\n"...)
	}
	return data, nil
}

// PublicPeer returns the public configuration block used on a gateway.
func (d Device) publicPeer() string {
	return fmt.Sprintf("\n[Peer]\nPublicKey = %s\nAllowedIPs = %s/32\n", d.PublicKey, d.Tunnel)
}
