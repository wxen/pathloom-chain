package upstream

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	setupLimit     = 10 * time.Second
	maxHeaderBytes = 16 << 10
	maxHeaderLines = 64
)

// Dial creates a single authenticated or explicitly header-free CONNECT to
// the authorized numeric destination on TCP 443. The context bounds setup.
// The caller owns the returned stream, including its lifetime, quota and
// destination TLS verification. Never retry on another route after an error.
func Dial(ctx context.Context, cfg Config, creds Credentials, target netip.Addr) (net.Conn, error) {
	return standard().open(ctx, cfg, creds, target)
}

// Probe checks only CONNECT acceptance for a caller-approved, operator-owned
// service. It never supplies credentials or writes application data. Success
// does not attest to the destination's TLS identity or application health.
func Probe(ctx context.Context, cfg Config, target netip.Addr) error {
	return standard().probe(ctx, cfg, target)
}

type transport struct {
	lookup func(context.Context, string, string) ([]netip.Addr, error)
	dial   func(context.Context, string, string) (net.Conn, error)
	roots  *x509.CertPool
}

func standard() transport {
	dialer := &net.Dialer{KeepAlive: 30 * time.Second}
	return transport{lookup: net.DefaultResolver.LookupNetIP, dial: dialer.DialContext}
}

func (tr transport) probe(ctx context.Context, cfg Config, target netip.Addr) error {
	conn, e := tr.open(ctx, cfg, Credentials{}, target)
	if e != nil {
		return e
	}
	return conn.Close()
}

// Lookup once and validate the entire set before selecting one address.
// Dialing a literal prevents implicit multi-address retries by net.Dialer.
func (tr transport) address(ctx context.Context, ep endpoint) (netip.AddrPort, error) {
	ip, e := netip.ParseAddr(ep.host)
	if e != nil {
		list, err := tr.lookup(ctx, "ip", ep.host+".")
		if err != nil || len(list) == 0 || len(list) > 64 {
			return netip.AddrPort{}, classify(ctx, err, ErrUnavailable)
		}
		for _, answer := range list {
			if !AllowedDestination(answer) {
				return netip.AddrPort{}, ErrConfig
			}
			candidate := answer.Unmap()
			if !ip.IsValid() || candidate.Less(ip) {
				ip = candidate
			}
		}
	}
	if !AllowedDestination(ip) {
		return netip.AddrPort{}, ErrConfig
	}
	return netip.AddrPortFrom(ip.Unmap(), ep.port), nil
}

func classify(ctx context.Context, cause, fallback error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var timeout net.Error
	if errors.As(cause, &timeout) && timeout.Timeout() {
		return ErrTimeout
	}
	return fallback
}

func (tr transport) open(ctx context.Context, cfg Config, creds Credentials, target netip.Addr) (net.Conn, error) {
	ep, err := cfg.parse()
	if err != nil {
		return nil, err
	}
	if err = creds.Validate(); err != nil {
		return nil, err
	}
	if !AllowedDestination(target) {
		return nil, ErrTarget
	}
	target = target.Unmap()
	if ctx == nil {
		return nil, ErrConfig
	}
	ctx, cancel := context.WithTimeout(ctx, setupLimit)
	defer cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	address, err := tr.address(ctx, ep)
	if err != nil {
		return nil, err
	}
	if address == netip.AddrPortFrom(target, 443) {
		return nil, ErrTarget
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	raw, err := tr.dial(ctx, "tcp", address.String())
	if err != nil {
		return nil, classify(ctx, err, ErrUnavailable)
	}
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	handedOver := false
	defer func() {
		if !handedOver {
			stop()
			_ = raw.Close()
		}
	}()
	deadline, _ := ctx.Deadline()
	if err = raw.SetDeadline(deadline); err != nil {
		return nil, classify(ctx, err, ErrUnavailable)
	}
	conn := tls.Client(raw, &tls.Config{
		ServerName: ep.host, RootCAs: tr.roots, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"},
	})
	if err = conn.HandshakeContext(ctx); err != nil {
		return nil, classify(ctx, err, ErrTLS)
	}
	if proto := conn.ConnectionState().NegotiatedProtocol; proto != "" && proto != "http/1.1" {
		return nil, ErrTLS
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// Construct a fresh request only after verifying the peer. No user or
	// administrator headers, original URL, domain, cookies or other metadata.
	authority := netip.AddrPortFrom(target, 443).String()
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: authority}, Host: authority, Header: make(http.Header)}
	req.Header.Set("User-Agent", "Pathloom-Chain/1")
	if creds.Username != "" {
		auth := base64.StdEncoding.EncodeToString([]byte(creds.Username + ":" + creds.Password))
		req.Header.Set("Proxy-Authorization", "Basic "+auth)
	}
	if err = req.Write(conn); err != nil {
		return nil, classify(ctx, err, ErrUnavailable)
	}
	reader := bufio.NewReaderSize(conn, 8192)
	if err = readReply(ctx, reader, req); err != nil {
		return nil, err
	}
	if !stop() || ctx.Err() != nil {
		return nil, classify(ctx, nil, ErrUnavailable)
	}
	if err = conn.SetDeadline(time.Time{}); err != nil {
		return nil, ErrUnavailable
	}
	handedOver = true
	return &stream{conn: conn, reader: reader}, nil
}

// Parse a bounded copy of the header only. The original reader keeps all
// bytes arriving with the success response for the caller's first Read.
func readReply(ctx context.Context, r *bufio.Reader, req *http.Request) error {
	return readConnectReply(ctx, r, req, false)
}

// Some IP-authorized Webshare endpoints answer CONNECT with a headerless
// HTTP/1.0 200 status line. It establishes the tunnel itself only. Do not
// relax the version or certificate requirements for either TLS endpoint.
func readConnectReply(ctx context.Context, r *bufio.Reader, req *http.Request, headerless10 bool) error {
	lines := 0
	var header bytes.Buffer
	invalidTunnel := false
	for i := 0; ; i++ {
		if i >= maxHeaderLines {
			return ErrProtocol
		}
		line, e := r.ReadSlice('\n')
		if e != nil {
			return classify(ctx, e, ErrProtocol)
		}
		if !bytes.HasSuffix(line, []byte("\r\n")) || line[0] == ' ' || line[0] == '\t' ||
			len(line)+header.Len() > maxHeaderBytes {
			return ErrProtocol
		}
		// ReadResponse may remove hop-by-hop fields, including Connection:
		// close. Check their original values before giving the copy to it.
		if i > 0 && len(line) > 2 && conflictsWithTunnel(line) {
			invalidTunnel = true
		}
		lines++
		header.Write(line)
		if len(line) == 2 {
			break
		}
	}
	resp, e := http.ReadResponse(bufio.NewReader(&header), req)
	if e != nil {
		return ErrProtocol
	}
	defer resp.Body.Close()
	if resp.Proto != "HTTP/1.1" && !(headerless10 && resp.Proto == "HTTP/1.0" && resp.StatusCode == 200 && lines == 2) {
		return ErrProtocol
	}
	switch resp.StatusCode {
	case 200:
		if invalidTunnel {
			return ErrProtocol
		}
		return nil
	case 401, 407:
		return ErrAuth
	case 403, 451:
		return ErrDenied
	case 429:
		return ErrQuota
	case 408, 504:
		return ErrTimeout
	default:
		if resp.StatusCode >= 500 && resp.StatusCode <= 599 {
			return ErrUnavailable
		}
		return ErrProtocol
	}
}

func conflictsWithTunnel(line []byte) bool {
	key, value, ok := strings.Cut(string(line), ":")
	if !ok {
		return true
	}
	switch strings.ToLower(key) {
	case "content-length", "transfer-encoding", "upgrade", "trailer", "location":
		return true
	case "connection", "proxy-connection":
		for _, field := range strings.Split(value, ",") {
			switch strings.ToLower(strings.TrimSpace(field)) {
			case "close", "upgrade":
				return true
			}
		}
	}
	return false
}

// Retain net.Conn's concurrent-read contract while using a buffered reader.
// Forward only public error categories, even after CONNECT has completed.
type stream struct {
	conn   net.Conn
	reader *bufio.Reader
	readMu sync.Mutex
}

func (s *stream) Read(p []byte) (int, error) {
	s.readMu.Lock()
	defer s.readMu.Unlock()
	n, e := s.reader.Read(p)
	return n, streamError(e)
}
func (s *stream) Write(p []byte) (int, error)        { n, e := s.conn.Write(p); return n, streamError(e) }
func (s *stream) Close() error                       { return streamError(s.conn.Close()) }
func (s *stream) LocalAddr() net.Addr                { return s.conn.LocalAddr() }
func (s *stream) RemoteAddr() net.Addr               { return s.conn.RemoteAddr() }
func (s *stream) SetDeadline(t time.Time) error      { return streamError(s.conn.SetDeadline(t)) }
func (s *stream) SetReadDeadline(t time.Time) error  { return streamError(s.conn.SetReadDeadline(t)) }
func (s *stream) SetWriteDeadline(t time.Time) error { return streamError(s.conn.SetWriteDeadline(t)) }
func streamError(e error) error {
	switch {
	case e == nil:
		return nil
	case errors.Is(e, io.EOF):
		return io.EOF
	case errors.Is(e, net.ErrClosed):
		return net.ErrClosed
	default:
		return classify(context.Background(), e, ErrUnavailable)
	}
}
