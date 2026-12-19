package upstream

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

// CheckOwnService verifies one fixed GET /healthz on the operator's own public
// HTTPS server. Owner must come from the deployed controller identity, never
// from a web request. Every resolved address must be public and locally bound.
// No connection, body or response metadata is returned to the caller.
//
// In IP mode Endpoint is a canonical public IPv4:port, and acknowledgment of
// the unencrypted CONNECT metadata is mandatory. Otherwise Endpoint uses the
// normal HTTPS proxy syntax. Neither mode sends credentials or follows redirects.
func CheckOwnService(ctx context.Context, cfg Config, ipMode bool, acknowledged bool, owner string) error {
	return (ownServiceCheck{proxyTransport: standard(), local: net.InterfaceAddrs}).check(ctx, cfg, ipMode, acknowledged, owner)
}

// These dependencies are internal test seams. The check never exposes a
// tunnel to a local destination, even inside the package.
type ownServiceCheck struct {
	proxyTransport transport
	local          func() ([]net.Addr, error)
	serviceRoots   *x509.CertPool
}

func ownerName(name string) bool {
	if !validName(name) {
		return false
	}
	switch name[strings.LastIndexByte(name, '.')+1:] {
	case "alt", "arpa", "example", "internal", "invalid", "local", "localdomain", "localhost", "onion", "test":
		return false
	}
	return true
}

func (sc ownServiceCheck) check(ctx context.Context, cfg Config, ipMode, acknowledged bool, owner string) error {
	if ipMode && !acknowledged {
		return ErrInsecure
	}
	if ctx == nil {
		return ErrConfig
	}
	if !ownerName(owner) {
		return ErrTarget
	}
	ctx, cancel := context.WithTimeout(ctx, setupLimit)
	defer cancel()
	if ctx.Err() != nil {
		return ctx.Err()
	}

	var proxy netip.AddrPort
	var ep endpoint
	var err error
	network := "tcp"
	if ipMode {
		proxy, err = netip.ParseAddrPort(cfg.Endpoint)
		if err != nil || proxy.String() != cfg.Endpoint || !validIPProxy(cfg.Provider, proxy) {
			return ErrConfig
		}
		network = "tcp4"
	} else {
		ep, err = cfg.parse()
		if err != nil {
			return err
		}
		if ep.host == owner {
			return ErrConfig
		}
	}

	answers, err := sc.proxyTransport.lookup(ctx, "ip", owner+".")
	if err != nil || len(answers) == 0 || len(answers) > 64 {
		return classify(ctx, err, ErrUnavailable)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var target netip.Addr
	for _, ip := range answers {
		if !AllowedDestination(ip) {
			return ErrTarget
		}
		ip = ip.Unmap()
		if !target.IsValid() || ip.Less(target) {
			target = ip
		}
	}
	if !ipMode {
		proxy, err = sc.proxyTransport.address(ctx, ep)
		if err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	locals, err := interfaceIPs(sc.local)
	if err != nil {
		return err
	}
	if locals[proxy.Addr()] {
		return ErrConfig
	}
	for _, ip := range answers {
		if !locals[ip.Unmap()] {
			return ErrTarget
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	raw, err := sc.proxyTransport.dial(ctx, network, proxy.String())
	if err != nil {
		return classify(ctx, err, ErrUnavailable)
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err = raw.SetDeadline(deadline); err != nil {
		return classify(ctx, err, ErrUnavailable)
	}
	channel := raw
	if !ipMode {
		outer := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13, ServerName: ep.host, RootCAs: sc.proxyTransport.roots, NextProtos: []string{"http/1.1"}})
		if err = outer.HandshakeContext(ctx); err != nil {
			return classify(ctx, err, ErrTLS)
		}
		channel = outer
	}
	authority := netip.AddrPortFrom(target, 443).String()
	connect := &http.Request{
		Method: http.MethodConnect, Host: authority, URL: &url.URL{Opaque: authority},
		Header: http.Header{"User-Agent": {"Pathloom-Chain/1"}},
	}
	if err = connect.Write(channel); err != nil {
		return classify(ctx, err, ErrUnavailable)
	}
	r := bufio.NewReaderSize(channel, 8192)
	if err = readConnectReply(ctx, r, connect, ipMode && cfg.Provider == Webshare); err != nil {
		return err
	}
	// A TLS server cannot send its response before the client's hello.
	if r.Buffered() != 0 {
		return ErrProtocol
	}

	service := tls.Client(channel, &tls.Config{MinVersion: tls.VersionTLS13, ServerName: owner, RootCAs: sc.serviceRoots, NextProtos: []string{"http/1.1"}})
	if err = service.HandshakeContext(ctx); err != nil {
		return classify(ctx, err, ErrTLS)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	get := &http.Request{
		Method: http.MethodGet, Host: owner, URL: &url.URL{Scheme: "https", Host: owner, Path: "/healthz"},
		Header: http.Header{"Accept": {"application/json"}, "User-Agent": {"Pathloom-Chain/1"}}, Close: true,
	}
	if err = get.Write(service); err != nil {
		return classify(ctx, err, ErrUnavailable)
	}
	reply, err := io.ReadAll(io.LimitReader(service, maxHealthBytes+1))
	if err != nil {
		return classify(ctx, err, ErrUnavailable)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return checkHealthReply(reply, get)
}

// The local response is deliberately tiny and length-framed. A complete
// connection-close response also lets us reject trailing bytes and extra frames.
const maxHealthBytes = 8192

func checkHealthReply(raw []byte, get *http.Request) error {
	if len(raw) > maxHealthBytes {
		return ErrProtocol
	}
	header, body, ok := bytes.Cut(raw, []byte("\r\n\r\n"))
	if !ok || (!bytes.Equal(body, []byte(`{"ok":true}`)) && !bytes.Equal(body, []byte("{\"ok\":true}\n"))) {
		return ErrProtocol
	}
	lines := bytes.Split(header, []byte("\r\n"))
	if len(lines) < 3 || len(lines) > maxHeaderLines || bytes.ContainsAny(lines[0], "\r\n\x00") {
		return ErrProtocol
	}
	seenLength := false
	for _, line := range lines[1:] {
		key, _, ok := bytes.Cut(line, []byte(":"))
		if !ok || len(key) == 0 || line[0] == ' ' || line[0] == '\t' || bytes.ContainsAny(line, "\r\n\x00") {
			return ErrProtocol
		}
		switch strings.ToLower(string(key)) {
		case "content-length":
			if seenLength {
				return ErrProtocol
			}
			seenLength = true
		case "transfer-encoding", "content-encoding", "location", "upgrade", "trailer":
			return ErrProtocol
		}
	}
	resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), get)
	if err != nil {
		return ErrProtocol
	}
	defer resp.Body.Close()
	if resp.Proto != "HTTP/1.1" || resp.StatusCode != http.StatusOK || !seenLength ||
		resp.ContentLength != int64(len(body)) || len(resp.Header.Values("Content-Type")) != 1 {
		return ErrProtocol
	}
	name, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || name != "application/json" || len(params) > 1 || len(params) == 1 && !strings.EqualFold(params["charset"], "utf-8") {
		return ErrProtocol
	}
	return nil
}
