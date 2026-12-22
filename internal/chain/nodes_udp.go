package chain

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
	"github.com/wxen/pathloom-chain/internal/upstream"
)

func numericAddress(addr netip.AddrPort) []byte {
	kind := byte(1)
	if addr.Addr().Is6() {
		kind = 4
	}
	head := append([]byte{kind}, addr.Addr().AsSlice()...)
	return binary.BigEndian.AppendUint16(head, addr.Port())
}

type packetRoute struct {
	channel net.Conn
	control net.Conn
	target  netip.AddrPort
}

func (flow *packetRoute) close() {
	_ = flow.channel.Close()
	if flow.control != nil {
		_ = flow.control.Close()
	}
}
func (service *nodeService) packetPath(use *nodeUse, host string, port int) (*packetRoute, error) {
	ctx, cancel := context.WithTimeout(use.ctx, 8*time.Second)
	defer cancel()
	target, err := service.resolveTarget(ctx, host, port, false)
	if err != nil {
		return nil, err
	}
	exit, err := service.route(use, target)
	if err != nil {
		return nil, err
	}
	flow := &packetRoute{target: target.address}
	if exit.ID == policy.Direct {
		flow.channel, err = service.dial(ctx, "udp", target.address.String())
		return flow, err
	}
	if exit.Transport != "socks5" || exit.Provider != upstream.ProxySeller || !target.address.Addr().Is4() {
		return nil, errDenied
	}
	endpoint, _, err := service.proxyEndpoint(ctx, exit)
	if err != nil || endpoint.Addr() == target.address.Addr() {
		return nil, errDenied
	}
	control, err := service.dial(ctx, "tcp", endpoint.String())
	if err != nil {
		return nil, errOffline
	}
	success := false
	defer func() {
		if !success {
			_ = control.Close()
		}
	}()
	deadline, _ := ctx.Deadline()
	_ = control.SetDeadline(deadline)
	if _, err = control.Write([]byte{5, 1, 0}); err != nil {
		return nil, errOffline
	}
	var response [3]byte
	if _, err = io.ReadFull(control, response[:2]); err != nil || response[0] != 5 || response[1] != 0 {
		return nil, errDenied
	}
	if _, err = control.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return nil, errOffline
	}
	if _, err = io.ReadFull(control, response[:]); err != nil || response != [3]byte{5, 0, 0} {
		return nil, errOffline
	}
	relayHost, relayPort, err := readAuthority(bufio.NewReader(control))
	if err != nil || !nodePortAllowed(relayPort) || relayHost != "0.0.0.0" && relayHost != endpoint.Addr().String() {
		return nil, errDenied
	}
	relay := netip.AddrPortFrom(endpoint.Addr(), uint16(relayPort))
	flow.channel, err = service.dial(ctx, "udp", relay.String())
	if err != nil {
		return nil, errOffline
	}
	_ = control.SetDeadline(time.Time{})
	flow.control = control
	success = true
	return flow, nil
}

func (flow *packetRoute) write(data []byte) error {
	if flow.control != nil {
		prefix := append([]byte{0, 0, 0}, numericAddress(flow.target)...)
		data = append(prefix, data...)
	}
	_ = flow.channel.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := flow.channel.Write(data)
	return err
}
func (flow *packetRoute) read(data []byte) ([]byte, error) {
	_ = flow.channel.SetReadDeadline(time.Now().Add(2 * time.Minute))
	length, err := flow.channel.Read(data)
	if err != nil {
		return nil, err
	}
	payload := data[:length]
	if flow.control != nil {
		prefix := append([]byte{0, 0, 0}, numericAddress(flow.target)...)
		if !bytes.HasPrefix(payload, prefix) {
			return nil, errDenied
		}
		payload = payload[len(prefix):]
	}
	return payload, nil
}

func (service *nodeService) datagrams(use *nodeUse, client net.Conn, reader *bufio.Reader) {
	stop := context.AfterFunc(use.ctx, func() { _ = client.Close() })
	defer stop()
	paths := map[string]*packetRoute{}
	var sending sync.Mutex
	var workers sync.WaitGroup
	defer func() {
		_ = client.SetDeadline(time.Now())
		service.finish(use)
		for _, path := range paths {
			path.close()
		}
		workers.Wait()
	}()
	deliver := func(flow *packetRoute) {
		packet := make([]byte, 65536)
		for {
			data, err := flow.read(packet)
			if err != nil || len(data) == 0 || len(data) > 65507 {
				_ = client.Close()
				return
			}
			if takeBytes(use.ctx, use.live.down, len(data)) != nil || service.debit(use, len(data)) != nil {
				_ = client.Close()
				return
			}
			response := binary.BigEndian.AppendUint16(numericAddress(flow.target), uint16(len(data)))
			response = append(response, '\r', '\n')
			sending.Lock()
			_ = client.SetWriteDeadline(time.Now().Add(15 * time.Second))
			_, err = client.Write(append(response, data...))
			sending.Unlock()
			if err != nil {
				_ = client.Close()
				return
			}
		}
	}
	packet := make([]byte, 65536)
	for {
		_ = client.SetReadDeadline(time.Now().Add(2 * time.Minute))
		host, port, err := readAuthority(reader)
		if err != nil || !nodePortAllowed(port) {
			return
		}
		var field [2]byte
		if _, err = io.ReadFull(reader, field[:]); err != nil || !endLine(reader) {
			return
		}
		size := int(binary.BigEndian.Uint16(field[:]))
		if size == 0 || size > 65507 {
			return
		}
		if _, err = io.ReadFull(reader, packet[:size]); err != nil {
			return
		}
		key := net.JoinHostPort(host, strconv.Itoa(port))
		path := paths[key]
		if path == nil {
			if len(paths) >= 8 {
				return
			}
			path, err = service.packetPath(use, host, port)
			if err != nil {
				return
			}
			paths[key] = path
			workers.Go(func() { deliver(path) })
		}
		if takeBytes(use.ctx, use.live.up, size) != nil || service.debit(use, size) != nil || path.write(packet[:size]) != nil {
			return
		}
	}
}
