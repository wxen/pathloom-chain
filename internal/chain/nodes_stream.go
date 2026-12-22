package chain

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

func (a *App) connectNode(writer http.ResponseWriter, r *http.Request, id, pass string) {
	if r.TLS == nil || r.TLS.Version < tls.VersionTLS13 || !a.cfg.allowsIP(remoteIP(r)) || r.ProtoMajor != 1 || r.ProtoMinor != 1 ||
		r.Host != r.RequestURI || r.URL.Host != r.Host || r.URL.Path != "" || r.URL.Scheme != "" || r.URL.User != nil || r.ContentLength != 0 || len(r.TransferEncoding) != 0 ||
		r.Header.Get("Upgrade") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Origin") != "" {
		a.proxyFail(writer, errDenied)
		return
	}
	host, rawPort, err := net.SplitHostPort(r.Host)
	port, convErr := strconv.Atoi(rawPort)
	if err != nil || convErr != nil || strconv.Itoa(port) != rawPort || !nodePortAllowed(port) || host == "" {
		a.proxyFail(writer, errDenied)
		return
	}
	if !a.allow("node-http:"+peerKey(r), 6000, time.Minute) {
		a.proxyFail(writer, errQuota)
		return
	}
	use, err := a.nodes.start(r.Context(), id, pass, "")
	if err != nil {
		if errors.Is(err, errCredential) && !a.allow("invalid-node:"+peerKey(r), 24, time.Minute) {
			a.proxyFail(writer, errQuota)
			return
		}
		a.proxyFail(writer, err)
		return
	}
	defer a.nodes.finish(use)
	ctx, cancel := context.WithTimeout(use.ctx, 14*time.Second)
	stream, err := a.nodes.openNode(ctx, use, host, port)
	cancel()
	if err != nil {
		if errors.Is(err, errNodeAccess) || errors.Is(err, errDenied) {
			a.proxyFail(writer, errDenied)
		} else {
			a.proxyFail(writer, errOffline)
		}
		return
	}
	defer stream.Close()
	client, buffer, err := http.NewResponseController(writer).Hijack()
	if err != nil {
		return
	}
	defer client.Close()
	if use.ctx.Err() != nil {
		return
	}
	_ = client.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil || buffer.Flush() != nil {
		return
	}
	_ = client.SetDeadline(time.Time{})
	a.nodes.relay(use, client, buffer.Reader, stream)
}

func takeBytes(ctx context.Context, limiter *rate.Limiter, count int) error {
	if limiter == nil {
		return ctx.Err()
	}
	for count > 0 {
		chunk := min(count, limiter.Burst())
		if err := limiter.WaitN(ctx, chunk); err != nil {
			return err
		}
		count -= chunk
	}
	return ctx.Err()
}

func (service *nodeService) relay(use *nodeUse, client net.Conn, buffer io.Reader, stream net.Conn) {
	ctx, cancel := context.WithCancel(use.ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() {
		_ = client.SetDeadline(time.Now())
		_ = stream.SetDeadline(time.Now())
		_ = stream.Close()
		_ = client.Close()
	})
	defer stop()
	forward := func(source io.Reader, other net.Conn, output net.Conn, limiter *rate.Limiter) {
		data := make([]byte, 32768)
		if limiter != nil {
			data = data[:min(len(data), limiter.Burst())]
		}
		for {
			if ctx.Err() != nil {
				return
			}
			_ = other.SetReadDeadline(time.Now().Add(15 * time.Minute))
			count, err := source.Read(data)
			if count > 0 {
				if takeBytes(ctx, limiter, count) != nil || service.debit(use, count) != nil {
					return
				}
				_ = output.SetWriteDeadline(time.Now().Add(90 * time.Second))
				written, writeErr := output.Write(data[:count])
				if writeErr != nil || written != count {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	var workers sync.WaitGroup
	workers.Go(func() { defer cancel(); forward(buffer, client, stream, use.live.up) })
	workers.Go(func() { defer cancel(); forward(stream, stream, client, use.live.down) })
	workers.Wait()
}

func (a *App) serveDevices(ctx context.Context, listener net.Listener, config *tls.Config) error {
	gate := make(chan struct{}, 1024)
	var workers sync.WaitGroup
	defer workers.Wait()
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		peer, err := netip.ParseAddrPort(conn.RemoteAddr().String())
		if err != nil || !a.cfg.allowsIP(peer.Addr().Unmap()) {
			_ = conn.Close()
			continue
		}
		select {
		case gate <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		workers.Go(func() {
			defer func() { <-gate; _ = conn.Close() }()
			closeOnStop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer closeOnStop()
			ip := peer.Addr().Unmap()
			if ip.Is6() {
				ip = netip.PrefixFrom(ip, 64).Masked().Addr()
			}
			if !a.allow("node-device:"+ip.String(), 6000, time.Minute) {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
			client := tls.Server(conn, config)
			if client.HandshakeContext(ctx) != nil || !strings.EqualFold(client.ConnectionState().ServerName, a.nodes.host) {
				return
			}
			defer client.Close()
			buffer := bufio.NewReader(client)
			var digest [58]byte
			if _, err := io.ReadFull(buffer, digest[:]); err != nil || digest[56] != '\r' || digest[57] != '\n' {
				return
			}
			use, err := a.nodes.start(ctx, "", "", string(digest[:56]))
			if err != nil {
				if errors.Is(err, errCredential) && !a.allow("bad-device:"+ip.String(), 24, time.Minute) {
					_ = conn.SetDeadline(time.Now())
				}
				return
			}
			defer a.nodes.finish(use)
			method, err := buffer.ReadByte()
			if err != nil || method != 1 && method != 3 {
				return
			}
			host, port, err := readAuthority(buffer)
			if err != nil || !endLine(buffer) {
				return
			}
			_ = client.SetDeadline(time.Time{})
			if method == 3 {
				a.nodes.datagrams(use, client, buffer)
				return
			}
			establish, cancel := context.WithTimeout(use.ctx, 14*time.Second)
			stream, err := a.nodes.openNode(establish, use, host, port)
			cancel()
			if err != nil {
				return
			}
			defer stream.Close()
			a.nodes.relay(use, client, buffer, stream)
		})
	}
}

func endLine(reader io.Reader) bool {
	var delimiter [2]byte
	_, err := io.ReadFull(reader, delimiter[:])
	return err == nil && delimiter == [2]byte{'\r', '\n'}
}
func readAuthority(reader *bufio.Reader) (string, int, error) {
	kind, err := reader.ReadByte()
	if err != nil {
		return "", 0, err
	}
	var host string
	switch kind {
	case 1, 4:
		size := 4
		if kind == 4 {
			size = 16
		}
		raw := make([]byte, size)
		if _, err = io.ReadFull(reader, raw); err != nil {
			return "", 0, err
		}
		ip, _ := netip.AddrFromSlice(raw)
		host = ip.Unmap().String()
	case 3:
		size, readErr := reader.ReadByte()
		if readErr != nil || size == 0 {
			return "", 0, errNodeInput
		}
		raw := make([]byte, int(size))
		if _, err = io.ReadFull(reader, raw); err != nil {
			return "", 0, err
		}
		host = string(raw)
	default:
		return "", 0, errNodeInput
	}
	var port [2]byte
	if _, err = io.ReadFull(reader, port[:]); err != nil {
		return "", 0, err
	}
	return host, int(binary.BigEndian.Uint16(port[:])), nil
}
