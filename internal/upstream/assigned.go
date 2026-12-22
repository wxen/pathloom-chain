package upstream

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"net"
	"net/http"
	"net/netip"
	"net/url"
)

func ConnectAssigned(ctx context.Context, conn net.Conn, provider string, credentials Credentials, target netip.AddrPort) (net.Conn, error) {
	if !target.IsValid() || target.Port() == 0 || !AllowedDestination(target.Addr()) {
		return nil, ErrTarget
	}
	if err := credentials.Validate(); err != nil {
		return nil, err
	}
	authority := target.String()
	request := &http.Request{Method: http.MethodConnect, Host: authority, URL: &url.URL{Opaque: authority}, Header: make(http.Header)}
	request.Header.Set("User-Agent", "Pathloom-Chain/1")
	if credentials.Username != "" {
		protected, ok := conn.(*tls.Conn)
		if !ok || len(protected.ConnectionState().VerifiedChains) == 0 {
			return nil, ErrInsecure
		}
		request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(credentials.Username+":"+credentials.Password)))
	}
	if err := request.Write(conn); err != nil {
		return nil, ErrUnavailable
	}
	reader := bufio.NewReaderSize(conn, 8192)
	if err := readConnectReply(ctx, reader, request, provider == Webshare); err != nil {
		return nil, err
	}
	return &stream{conn: conn, reader: reader}, nil
}
