package ipv4

import (
	"errors"
	"net/netip"
	"slices"
	"time"
)

const MaxWindow = 24 * time.Hour

var (
	ErrService = errors.New("invalid, overlapping, reserved or unapproved service")
	ErrWindow  = errors.New("use an active device and a single window of 1 second to 24 hours")
)

// Service is an owner-approved tuple. No backend address is accepted. Both the
// local interface address and the target /32 come from the device enrollment.
// From and Until are UTC Unix seconds, with an exclusive upper bound.
type Service struct {
	Name     string         `json:"name"`
	Device   string         `json:"device"`
	Protocol string         `json:"protocol"`
	Listen   uint16         `json:"listen"`
	Port     uint16         `json:"port"`
	Sources  []netip.Prefix `json:"sources"`
	From     int64          `json:"from,omitempty"`
	Until    int64          `json:"until,omitempty"`
}

func (s Service) status(now time.Time) string {
	switch {
	case s.Until == 0:
		return "closed"
	case s.Until <= now.Unix():
		return "expired"
	case now.Unix() < s.From:
		return "pending"
	default:
		return "published"
	}
}

func (r *Registry) checkService(s Service) error {
	d := r.device(s.Device)
	c := r.r.Config
	if !idPattern.MatchString(s.Name) || d == nil || d.State == Revoked || s.Listen == 0 || s.Port == 0 ||
		len(s.Sources) == 0 || len(s.Sources) > 16 || len(r.r.Services) >= MaxServices {
		return ErrService
	}
	switch s.Protocol {
	case "tcp":
		if slices.Contains(c.ReservedTCP, s.Listen) {
			return ErrService
		}
	case "udp":
		if s.Listen == c.Endpoint.Port() || slices.Contains(c.ReservedUDP, s.Listen) {
			return ErrService
		}
	default:
		return ErrService
	}
	if s.From != 0 || s.Until != 0 {
		if d.State != Active || s.From < 1 || s.Until <= s.From || s.Until > 1<<32-1 || s.Until-s.From > int64(MaxWindow/time.Second) {
			return ErrWindow
		}
	}
	for i, source := range s.Sources {
		if !c.external(source.Addr()) || source.Bits() < 24 || source != source.Masked() {
			return ErrService
		}
		for _, previous := range s.Sources[:i] {
			if source.Overlaps(previous) {
				return ErrService
			}
		}
	}
	for _, other := range r.r.Services {
		if s.Name == other.Name || (s.Protocol == other.Protocol && s.Listen == other.Listen && d.Exit == r.device(other.Device).Exit) {
			return ErrService
		}
	}
	return nil
}

// Approve registers a closed service. A separate Publish call is required.
func (r *Registry) Approve(s Service) error {
	if s.From != 0 || s.Until != 0 {
		return ErrWindow
	}
	if err := r.checkService(s); err != nil {
		return err
	}
	s.Sources = slices.Clone(s.Sources)
	r.r.Services = append(r.r.Services, s)
	r.r.Revision++
	return nil
}

func (r *Registry) service(name string) *Service {
	for i := range r.r.Services {
		if r.r.Services[i].Name == name {
			return &r.r.Services[i]
		}
	}
	return nil
}

// Publish never extends an open service implicitly.
func (r *Registry) Publish(name string, ttl time.Duration, now time.Time) error {
	s := r.service(name)
	if s == nil {
		return ErrService
	}
	if r.device(s.Device).State != Active || s.Until > now.Unix() || now.Unix() < 1 ||
		ttl < time.Second || ttl > MaxWindow || ttl%time.Second != 0 || now.Add(ttl).Unix() > 1<<32-1 {
		return ErrWindow
	}
	s.From = now.Unix()
	s.Until = now.Add(ttl).Unix()
	r.r.Revision++
	return nil
}

// Unpublish preserves the approval so that it can be published later.
func (r *Registry) Unpublish(name string) error {
	s := r.service(name)
	if s == nil || s.Until == 0 {
		return ErrService
	}
	s.From, s.Until = 0, 0
	r.r.Revision++
	return nil
}

// Forget closes the window and deletes the approval.
func (r *Registry) Forget(name string) error {
	if r.service(name) == nil {
		return ErrService
	}
	r.r.Services = slices.DeleteFunc(r.r.Services, func(s Service) bool { return s.Name == name })
	r.r.Revision++
	return nil
}
