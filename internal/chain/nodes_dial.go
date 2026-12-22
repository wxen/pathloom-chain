package chain

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wxen/pathloom-chain/internal/policy"
	"github.com/wxen/pathloom-chain/internal/upstream"
	"golang.org/x/net/proxy"
)

type nodeTarget struct {
	name    string
	address netip.AddrPort
}

func localDestination(target netip.Addr) bool {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return true
	}
	for _, value := range addresses {
		if network, ok := value.(*net.IPNet); ok {
			if address, ok := netip.AddrFromSlice(network.IP); ok && address.Unmap() == target.Unmap() {
				return true
			}
		}
	}
	return false
}

func nodeDestinationAllowed(address netip.Addr) bool {
	address = address.Unmap()
	if !upstream.AllowedDestination(address) {
		return false
	}
	if address.Is6() {
		for _, prefix := range []string{"2001::/23", "2002::/16", "3fff::/20"} {
			if netip.MustParsePrefix(prefix).Contains(address) {
				return false
			}
		}
	}
	return !localDestination(address)
}

func nodeHost(value string) (string, error) {
	if strings.ContainsAny(value, "/:@\\?#% \t\n\r") {
		return "", errNodeInput
	}
	name, err := policy.Name(value)
	if err != nil {
		return "", errNodeInput
	}
	for _, suffix := range []string{".local", ".localdomain", ".home", ".internal", ".invalid", ".test", ".localhost", ".onion", ".alt", ".arpa", ".example"} {
		if strings.HasSuffix(name, suffix) {
			return "", errNodeInput
		}
	}
	return name, nil
}
func nodePortAllowed(port int) bool {
	switch port {
	case 0, 25, 135, 137, 138, 139, 445, 465, 587, 1900, 11211:
		return false
	}
	return port > 0 && port <= 65535
}

func (service *nodeService) resolveTarget(ctx context.Context, host string, port int, own bool) (nodeTarget, error) {
	if !nodePortAllowed(port) {
		return nodeTarget{}, errNodeAccess
	}
	name := ""
	address, err := netip.ParseAddr(host)
	if err != nil {
		name, err = nodeHost(host)
		if err != nil || name == service.host && !own {
			return nodeTarget{}, errNodeAccess
		}
		addresses, lookupErr := service.resolve(ctx, name)
		if lookupErr != nil || len(addresses) == 0 || len(addresses) > 64 {
			return nodeTarget{}, errOffline
		}
		for _, candidate := range addresses {
			if !upstream.AllowedDestination(candidate) || localDestination(candidate) != own {
				return nodeTarget{}, errNodeAccess
			}
			candidate = candidate.Unmap()
			if !address.IsValid() || candidate.Is4() && !address.Is4() {
				address = candidate
			}
		}
	}
	address = address.Unmap()
	if !upstream.AllowedDestination(address) || own != localDestination(address) {
		return nodeTarget{}, errNodeAccess
	}
	return nodeTarget{name, netip.AddrPortFrom(address, uint16(port))}, nil
}

func (service *nodeService) route(use *nodeUse, target nodeTarget) (nodeExit, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	account := service.db.Credentials[use.id]
	if !account.activeAt(service.now().Unix()) || use.ctx.Err() != nil || use.live != service.live[use.id] {
		return nodeExit{}, errCredential
	}
	plan := service.db.Policies[account.Policy].Plan
	action := nodeDecision(plan, target.name, target.address.Addr()).Action
	if action == policy.Direct {
		return nodeExit{exitFields: exitFields{ID: policy.Direct, Enabled: true}}, nil
	}
	if action == policy.Deny {
		return nodeExit{}, errDenied
	}
	exit := service.db.Upstreams[action]
	if exit == nil || !exit.Enabled {
		return nodeExit{}, errOffline
	}
	return *exit, nil
}

type dialContextFunc func(context.Context, string, string) (net.Conn, error)

func (fn dialContextFunc) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return fn(ctx, network, address)
}
func (fn dialContextFunc) Dial(network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return fn(ctx, network, address)
}
func (service *nodeService) proxyEndpoint(ctx context.Context, exit nodeExit) (netip.AddrPort, string, error) {
	if err := checkNodeExit(exit); err != nil {
		return netip.AddrPort{}, "", err
	}
	if exit.Transport == "tls" {
		endpoint, _ := url.Parse(exit.Endpoint)
		port := 443
		if endpoint.Port() != "" {
			port, _ = strconv.Atoi(endpoint.Port())
		}
		target, err := service.resolveTarget(ctx, endpoint.Hostname(), port, false)
		return target.address, endpoint.Hostname(), err
	}
	endpoint, err := netip.ParseAddrPort(exit.Endpoint)
	if err != nil || !nodeDestinationAllowed(endpoint.Addr()) || !nodePortAllowed(int(endpoint.Port())) {
		return netip.AddrPort{}, "", errNodeAccess
	}
	return endpoint, "", nil
}

func (service *nodeService) openRoute(ctx context.Context, exit nodeExit, target nodeTarget) (net.Conn, error) {
	if !exit.Enabled {
		return nil, errNodeAccess
	}
	if exit.ID == policy.Direct {
		return service.dial(ctx, "tcp", target.address.String())
	}
	endpoint, host, err := service.proxyEndpoint(ctx, exit)
	if err != nil || endpoint.Addr() == target.address.Addr() {
		return nil, errNodeAccess
	}
	if exit.Transport == "socks5" {
		connector, err := proxy.SOCKS5("tcp", endpoint.String(), nil, dialContextFunc(service.dial))
		if err != nil {
			return nil, errOffline
		}
		return connector.(proxy.ContextDialer).DialContext(ctx, "tcp", target.address.String())
	}
	socket, err := service.dial(ctx, "tcp", endpoint.String())
	if err != nil {
		return nil, errOffline
	}
	success := false
	defer func() {
		if !success {
			_ = socket.Close()
		}
	}()
	stop := context.AfterFunc(ctx, func() { _ = socket.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = socket.SetDeadline(deadline)
	}
	var channel net.Conn = socket
	if exit.Transport == "tls" {
		protected := tls.Client(socket, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}})
		if protected.HandshakeContext(ctx) != nil {
			return nil, errOffline
		}
		channel = protected
	}
	conn, err := upstream.ConnectAssigned(ctx, channel, exit.Provider, upstream.Credentials{Username: exit.Username, Password: exit.Password}, target.address)
	if err != nil || !stop() || ctx.Err() != nil || conn.SetDeadline(time.Time{}) != nil {
		return nil, errOffline
	}
	success = true
	return conn, nil
}

func (service *nodeService) openNode(ctx context.Context, use *nodeUse, host string, port int) (net.Conn, error) {
	target, err := service.resolveTarget(ctx, host, port, false)
	if err != nil {
		return nil, err
	}
	exit, err := service.route(use, target)
	if err != nil {
		return nil, err
	}
	return service.openRoute(ctx, exit, target)
}

func (service *nodeService) probe(ctx context.Context, version uint64, id string) (nodeProbe, error) {
	service.mu.Lock()
	if service.db.Version != version {
		service.mu.Unlock()
		return nodeProbe{}, errNodeConflict
	}
	exit := nodeExit{exitFields: exitFields{ID: "direct", Enabled: true}}
	if id != policy.Direct {
		entry := service.db.Upstreams[id]
		if entry == nil || !entry.Enabled {
			service.mu.Unlock()
			return nodeProbe{}, errNodeAccess
		}
		exit = *entry
	}
	if service.checking[id] {
		service.mu.Unlock()
		return nodeProbe{}, errors.New("A check is in progress")
	}
	service.checking[id] = true
	service.mu.Unlock()
	start := time.Now()
	child, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	err := service.checkOwner(child, exit)
	sample := nodeProbe{Checked: service.now().Unix(), Latency: time.Since(start).Milliseconds(), Healthy: err == nil, Result: "unavailable"}
	if err == nil {
		sample.Result = "ok"
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	delete(service.checking, id)
	if service.db.Version != version {
		return nodeProbe{}, errNodeConflict
	}
	service.probes[id] = sample
	return sample, nil
}

func (service *nodeService) checkOwner(ctx context.Context, exit nodeExit) error {
	target, err := service.resolveTarget(ctx, service.host, 443, true)
	if err != nil {
		return err
	}
	conn, err := service.openRoute(ctx, exit, target)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	protected := tls.Client(conn, &tls.Config{ServerName: service.host, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}})
	if protected.HandshakeContext(ctx) != nil {
		return errOffline
	}
	request, err := http.NewRequestWithContext(ctx, "GET", "https://"+service.host+"/healthz", nil)
	if err != nil || request.Write(protected) != nil {
		return errOffline
	}
	response, err := http.ReadResponse(bufio.NewReader(io.LimitReader(protected, 16384)), request)
	if err != nil {
		return errOffline
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64))
	if err != nil || response.StatusCode != 200 || strings.TrimSpace(string(data)) != "{\"ok\":true}" {
		return errOffline
	}
	return nil
}
