package upstream

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// DialIPAuthorized is a separate, explicitly opted-in transport for approved
// read-only HTTPS documentation services. It is never a fallback from Dial.
//
// The caller MUST supply an administrator-registered, fixed provider endpoint,
// a current acknowledgment specific to that endpoint, and a numeric target
// selected from the authorized service's validated addresses. No request
// parameters, credentials or headers may be used to select the endpoint.
//
// The outer TCP connection is NOT encrypted or authenticated. Network observers
// can see and modify CONNECT metadata, including the target IP and port. A 200
// establishes only a byte stream. The caller MUST establish and verify HTTPS
// for the original approved service name before sending application bytes,
// and must enforce the read-only resource policy at the application layer.
// Never hand this stream to an unrestricted or untrusted client.
func DialIPAuthorized(ctx context.Context, provider string, endpoint netip.AddrPort, acknowledged bool, target netip.Addr) (net.Conn, error) {
	d := &net.Dialer{KeepAlive: -1}
	return (ipTransport{local: net.InterfaceAddrs, dial: d.DialContext}).open(ctx, provider, endpoint, acknowledged, target)
}

// No resolver, authentication fields, protocol selector, probe or default
// endpoint. These private dependencies allow wholly in-memory tests.
type ipTransport struct {
	local func() ([]net.Addr, error)
	dial  func(context.Context, string, string) (net.Conn, error)
}

func interfaceIPs(listLocal func() ([]net.Addr, error)) (map[netip.Addr]bool, error) {
	list, err := listLocal()
	if err != nil || len(list) == 0 {
		return nil, ErrUnavailable
	}
	addresses := make(map[netip.Addr]bool, len(list))
	for _, addr := range list {
		var ip net.IP
		switch a := addr.(type) {
		case *net.IPNet:
			if a != nil {
				ip = a.IP
			}
		case *net.IPAddr:
			if a != nil {
				ip = a.IP
			}
		}
		local, ok := netip.AddrFromSlice(ip)
		if !ok {
			return nil, ErrUnavailable
		}
		addresses[local.Unmap()] = true
	}
	return addresses, nil
}

func (tr ipTransport) rejectLocal(endpoint, target netip.Addr) error {
	addresses, e := interfaceIPs(tr.local)
	if e != nil {
		return e
	}
	if addresses[endpoint] {
		return ErrConfig
	}
	if addresses[target] {
		return ErrTarget
	}
	return nil
}

func validIPProxy(provider string, endpoint netip.AddrPort) bool {
	return (provider == ProxySeller || provider == Webshare) && endpoint.IsValid() &&
		endpoint.Addr().Is4() && endpoint.Port() != 0 && AllowedDestination(endpoint.Addr())
}

func (tr ipTransport) open(ctx context.Context, provider string, endpoint netip.AddrPort, acknowledged bool, target netip.Addr) (net.Conn, error) {
	if !acknowledged {
		return nil, ErrInsecure
	}
	if ctx == nil || !validIPProxy(provider, endpoint) {
		return nil, ErrConfig
	}
	if !AllowedDestination(target) || target.Is4In6() || target == endpoint.Addr() {
		return nil, ErrTarget
	}
	ctx, cancel := context.WithTimeout(ctx, setupLimit)
	defer cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := tr.rejectLocal(endpoint.Addr(), target); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	conn, err := tr.dial(ctx, "tcp4", endpoint.String())
	if err != nil {
		return nil, classify(ctx, err, ErrUnavailable)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	handedOver := false
	defer func() {
		if !handedOver {
			stop()
			_ = conn.Close()
		}
	}()
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return nil, classify(ctx, err, ErrUnavailable)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	authority := netip.AddrPortFrom(target, 443).String()
	req := &http.Request{
		Method: http.MethodConnect, Host: authority, URL: &url.URL{Opaque: authority},
		Header: http.Header{"User-Agent": {"Pathloom-Chain/1"}},
	}
	if err = req.Write(conn); err != nil {
		return nil, classify(ctx, err, ErrUnavailable)
	}
	r := bufio.NewReaderSize(conn, 8192)
	if err = readConnectReply(ctx, r, req, provider == Webshare); err != nil {
		return nil, err
	}
	if !stop() || ctx.Err() != nil {
		return nil, classify(ctx, nil, ErrUnavailable)
	}
	if err = conn.SetDeadline(time.Time{}); err != nil {
		return nil, ErrUnavailable
	}
	handedOver = true
	return &stream{conn: conn, reader: r}, nil
}
