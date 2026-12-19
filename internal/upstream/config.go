// Package upstream connects through one operator-approved HTTPS proxy. The
// caller is responsible for the device, service and destination grant. This
// package accepts only a pre-authorized numeric target and fixes its port at 443.
package upstream

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const (
	ProxySeller = "proxy-seller"
	Webshare    = "webshare"
	Generic     = "generic"
)

// Errors are fixed categories. Never return endpoint names, authentication
// values, upstream status text, server response bodies or transport errors.
var (
	ErrConfig      = errors.New("invalid upstream configuration")
	ErrInsecure    = errors.New("upstream requires a verified TLS connection")
	ErrTarget      = errors.New("unsupported upstream destination")
	ErrCredentials = errors.New("invalid upstream credentials")
	ErrTLS         = errors.New("upstream TLS verification failed")
	ErrAuth        = errors.New("upstream authentication required or rejected")
	ErrDenied      = errors.New("upstream refused the requested destination")
	ErrQuota       = errors.New("upstream rate or quota limit")
	ErrProtocol    = errors.New("invalid upstream CONNECT response")
	ErrUnavailable = errors.New("upstream unavailable")
	ErrTimeout     = context.DeadlineExceeded
)

// Config identifies one trusted endpoint. Provider is a configuration label,
// never an instruction to discover, rotate or silently replace an endpoint.
type Config struct {
	Provider string `json:"provider"`
	Endpoint string `json:"endpoint"`
}

func (Config) String() string     { return "upstream.Config{redacted}" }
func (c Config) GoString() string { return c.String() }

// Credentials must be supplied separately from the non-secret configuration.
// The zero value requests an explicitly authorized, header-free connection.
type Credentials struct {
	Username string `json:"-"`
	Password string `json:"-"`
}

func (Credentials) String() string     { return "upstream.Credentials{redacted}" }
func (c Credentials) GoString() string { return c.String() }

// UnmarshalJSON refuses blind decoding that would otherwise silently discard
// both excluded fields and turn a password-protected setup into an empty one.
// Decode the operator's private store separately, then construct credentials.
func (*Credentials) UnmarshalJSON([]byte) error { return ErrCredentials }

// Validate requires either no credentials, or a complete pair. A Basic user
// name cannot contain a colon. No controls or implicit trimming are accepted.
func (c Credentials) Validate() error {
	if c.Username == "" && c.Password == "" {
		return nil
	}
	if strings.Contains(c.Username, ":") {
		return ErrCredentials
	}
	for _, value := range []string{c.Username, c.Password} {
		if len(value) < 1 || len(value) > 256 {
			return ErrCredentials
		}
		for i := 0; i < len(value); i++ {
			if value[i] < 0x21 || value[i] > 0x7e {
				return ErrCredentials
			}
		}
	}
	return nil
}

type endpoint struct {
	host string
	port uint16
}

// Validate checks syntax and literal addresses without making network calls.
func (c Config) Validate() error {
	_, e := c.parse()
	return e
}

func (c Config) parse() (endpoint, error) {
	switch c.Provider {
	case ProxySeller, Webshare, Generic:
	default:
		return endpoint{}, ErrConfig
	}
	raw := c.Endpoint
	if len(raw) > 267 {
		return endpoint{}, ErrConfig
	}
	if !strings.HasPrefix(raw, "https://") {
		if strings.Contains(raw, "://") {
			return endpoint{}, ErrInsecure
		}
		return endpoint{}, ErrConfig
	}
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host == "" || raw != "https://"+u.Host || strings.ContainsAny(u.Host, "%\\") {
		return endpoint{}, ErrConfig
	}
	host := u.Hostname()
	port := 443
	if text := u.Port(); text != "" {
		port, e = strconv.Atoi(text)
		if e != nil || port <= 0 || port > 65535 || strconv.Itoa(port) != text || net.JoinHostPort(host, text) != u.Host {
			return endpoint{}, ErrConfig
		}
	} else if host != u.Host && "["+host+"]" != u.Host {
		return endpoint{}, ErrConfig
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.String() != host || ip.Is4In6() || !AllowedDestination(ip) || ip.Is6() != strings.HasPrefix(u.Host, "[") {
			return endpoint{}, ErrConfig
		}
	} else if !validName(host) || strings.HasPrefix(u.Host, "[") {
		return endpoint{}, ErrConfig
	}
	return endpoint{host: host, port: uint16(port)}, nil
}

func validName(host string) bool {
	if len(host) > 253 {
		return false
	}
	dot := strings.LastIndexByte(host, '.')
	if dot <= 0 || dot+1 >= len(host) || host[dot+1] < 'a' || host[dot+1] > 'z' {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			b := label[i]
			if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-') {
				return false
			}
		}
	}
	return true
}

var assignedV6 = netip.MustParsePrefix("2000::/3")
var reserved = func() []netip.Prefix {
	var list []netip.Prefix
	for _, raw := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "169.254.0.0/16", "192.0.0.0/24", "192.0.2.0/24",
		"192.31.196.0/24", "192.52.193.0/24", "192.88.99.0/24", "192.175.48.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20", "2620:4f:8000::/48",
	} {
		list = append(list, netip.MustParsePrefix(raw))
	}
	return list
}()

// AllowedDestination is a conservative address-class check, not an
// authorization decision. The caller must still enforce its service catalog.
func AllowedDestination(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	ip := addr.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !assignedV6.Contains(ip) {
		return false
	}
	for _, block := range reserved {
		if block.Contains(ip) {
			return false
		}
	}
	return true
}
