package ipv4

import (
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"time"
)

const (
	Shared    = "shared"
	Dedicated = "dedicated"
	Active    = "active"
	Paused    = "paused"
	Revoked   = "revoked"
)

var (
	ErrRegistry = errors.New("invalid IPv4 registry")
	ErrDevice   = errors.New("invalid or previously registered device ID, public key or address")
	ErrCapacity = errors.New("device or subnet capacity exhausted")
	ErrState    = errors.New("device missing or transition not permitted")
)

// Device describes the desired gateway state. Tunnel addresses and registered
// public keys are never reassigned, even if old conntrack entries survive.
type Device struct {
	ID        string     `json:"id"`
	PublicKey string     `json:"publicKey"`
	Tunnel    netip.Addr `json:"tunnel"`
	Mode      string     `json:"mode"`
	Exit      netip.Addr `json:"exit"`
	State     string     `json:"state"`
}

type record struct {
	Revision uint64    `json:"revision"`
	Config   Config    `json:"config"`
	Devices  []Device  `json:"devices"`
	Services []Service `json:"services"`
}

// Registry is a single-writer, offline inventory. Callers serialize updates
// with the backing store. Mutations alone never change a running gateway.
type Registry struct{ r record }

func New(c Config) (*Registry, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	c.DedicatedIPv4 = slices.Clone(c.DedicatedIPv4)
	c.Mapping = slices.Clone(c.Mapping)
	c.ReservedTCP = slices.Clone(c.ReservedTCP)
	c.ReservedUDP = slices.Clone(c.ReservedUDP)
	return &Registry{record{Revision: 1, Config: c, Devices: []Device{}, Services: []Service{}}}, nil
}

func (r *Registry) Encode() ([]byte, error) {
	b, err := json.MarshalIndent(r.r, "", "  ")
	if err != nil || len(b)+1 > MaxJSON {
		return nil, ErrRegistry
	}
	return append(b, '\n'), nil
}

// Open validates every relationship again before accepting a stored registry.
func Open(b []byte) (*Registry, error) {
	data, err := decode[record](b)
	if err != nil {
		return nil, err
	}
	if data.Revision == 0 || data.Revision >= 1<<63 || data.Devices == nil || data.Services == nil ||
		len(data.Devices) > maxIssued || len(data.Services) > MaxServices {
		return nil, ErrRegistry
	}
	r, err := New(data.Config)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool)
	keys := map[string]bool{data.Config.PublicKey: true}
	used := make(map[netip.Addr]bool)
	next := data.Config.Subnet.Addr().Next().Next()
	count := 0
	for _, d := range data.Devices {
		if !idPattern.MatchString(d.ID) || ids[d.ID] || !validPublicKey(d.PublicKey) || keys[d.PublicKey] ||
			d.Tunnel != next || !data.Config.Subnet.Contains(next.Next()) || !r.exitOK(d.Mode, d.Exit) ||
			(d.State != Active && d.State != Paused && d.State != Revoked) {
			return nil, ErrRegistry
		}
		next = next.Next()
		ids[d.ID], keys[d.PublicKey] = true, true
		if d.State != Revoked {
			count++
			if d.Mode == Dedicated && used[d.Exit] {
				return nil, ErrRegistry
			}
			used[d.Exit] = true
		}
	}
	if count > data.Config.Capacity {
		return nil, ErrRegistry
	}
	r.r.Devices = data.Devices
	for _, s := range data.Services {
		if err := r.checkService(s); err != nil {
			return nil, err
		}
		r.r.Services = append(r.r.Services, s)
	}
	r.r.Revision = data.Revision
	return r, nil
}

func (r *Registry) device(id string) *Device {
	for i := range r.r.Devices {
		if r.r.Devices[i].ID == id {
			return &r.r.Devices[i]
		}
	}
	return nil
}

func (r *Registry) exitOK(mode string, exit netip.Addr) bool {
	return mode == Shared && exit == r.r.Config.SharedIPv4 || mode == Dedicated && slices.Contains(r.r.Config.DedicatedIPv4, exit)
}

// Issue requires a provider-assigned exit for a dedicated device. Use a zero
// netip.Addr for shared mode. No private key is accepted by this API.
func (r *Registry) Issue(id, publicKey, mode string, dedicated netip.Addr) error {
	c := r.r.Config
	exit := dedicated
	if mode == Shared && !dedicated.IsValid() {
		exit = c.SharedIPv4
	} else if mode != Dedicated {
		return ErrDevice
	}
	if !idPattern.MatchString(id) || !validPublicKey(publicKey) || publicKey == c.PublicKey || !r.exitOK(mode, exit) {
		return ErrDevice
	}
	count := 0
	next := c.Subnet.Addr().Next().Next()
	for _, d := range r.r.Devices {
		if d.ID == id || d.PublicKey == publicKey {
			return ErrDevice
		}
		if d.State != Revoked {
			count++
			if mode == Dedicated && d.Exit == exit {
				return ErrDevice
			}
		}
		next = d.Tunnel.Next()
	}
	if count >= c.Capacity || len(r.r.Devices) >= maxIssued || !c.Subnet.Contains(next.Next()) {
		return ErrCapacity
	}
	r.r.Devices = append(r.r.Devices, Device{ID: id, PublicKey: publicKey, Tunnel: next, Mode: mode, Exit: exit, State: Active})
	r.r.Revision++
	return nil
}

// SetState closes publications on pause. Resuming a device never reopens a
// service. Revocation is terminal and deletes all approvals for that device.
func (r *Registry) SetState(id, state string) error {
	d := r.device(id)
	if d == nil || d.State == Revoked || d.State == state ||
		(state != Paused && state != Active && state != Revoked) {
		return ErrState
	}
	d.State = state
	if state == Revoked {
		r.r.Services = slices.DeleteFunc(r.r.Services, func(s Service) bool { return s.Device == id })
	} else if state == Paused {
		for i := range r.r.Services {
			if r.r.Services[i].Device == id {
				r.r.Services[i].From = 0
				r.r.Services[i].Until = 0
			}
		}
	}
	r.r.Revision++
	return nil
}

type Capacity struct {
	Limit              int `json:"limit"`
	Active             int `json:"active"`
	Paused             int `json:"paused"`
	Revoked            int `json:"revoked"`
	Available          int `json:"available"`
	DedicatedFree      int `json:"dedicatedFree"`
	AddressesRemaining int `json:"addressesRemaining"`
}

type DeviceView struct {
	ID     string     `json:"id"`
	State  string     `json:"state"`
	Tunnel netip.Addr `json:"tunnel"`
	Mode   string     `json:"mode"`
	Exit   netip.Addr `json:"exit"`
}

type ServiceView struct {
	Service
	Status string `json:"status"`
}

type Status struct {
	Schema      int           `json:"schema"`
	Environment string        `json:"environment"`
	Revision    uint64        `json:"revision"`
	Gateway     string        `json:"gateway"`
	Capacity    Capacity      `json:"capacity"`
	Devices     []DeviceView  `json:"devices"`
	Services    []ServiceView `json:"services"`
}

// Status returns the desired state only. No status implies live connectivity.
func (r *Registry) Status(now time.Time) Status {
	c := r.r.Config
	out := Status{Schema: Schema, Environment: c.Environment, Revision: r.r.Revision, Gateway: "not-checked",
		Devices: []DeviceView{}, Services: []ServiceView{}}
	stats := &out.Capacity
	stats.Limit = c.Capacity
	stats.DedicatedFree = len(c.DedicatedIPv4)
	stats.AddressesRemaining = min(maxIssued, (1<<(32-c.Subnet.Bits()))-3) - len(r.r.Devices)
	for _, d := range r.r.Devices {
		out.Devices = append(out.Devices, DeviceView{ID: d.ID, State: d.State, Tunnel: d.Tunnel, Mode: d.Mode, Exit: d.Exit})
		switch d.State {
		case Active:
			stats.Active++
		case Paused:
			stats.Paused++
		case Revoked:
			stats.Revoked++
		}
		if d.State != Revoked && d.Mode == Dedicated {
			stats.DedicatedFree--
		}
	}
	stats.Available = min(stats.AddressesRemaining, c.Capacity-stats.Active-stats.Paused)
	for _, s := range r.r.Services {
		s.Sources = slices.Clone(s.Sources)
		out.Services = append(out.Services, ServiceView{Service: s, Status: s.status(now)})
	}
	return out
}
