// Package clientprofile renders sensitive local settings for an explicitly
// authorized HTTPS CONNECT service. It does not enroll devices or open sockets.
package clientprofile

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Spec must be assembled from an approved endpoint and the effective grant.
// Domains are canonical ASCII DNS names and identify HTTPS services on TCP 443.
// Endpoint is the proxy's HTTPS origin, with no path, userinfo, or query.
// Username and Password are separate per-device tokens.
type Spec struct {
	Endpoint, Username, Password string
	Domains                      []string
	PublicCA                     bool
}

// Avoid accidental credential disclosure in diagnostics.
func (Spec) String() string     { return "clientprofile.Spec{redacted}" }
func (s Spec) GoString() string { return s.String() }

// ErrMihomoPrivateCA prevents an export from silently installing a global trust
// anchor. The HTTP outbound cannot load a per-proxy CA from a companion path.
var ErrMihomoPrivateCA = errors.New("Mihomo 导出要求代理使用受信任的公开证书。私有证书请使用 curl 和配套的 proxy-ca.pem")

// ErrShadowrocketPrivateCA keeps the optional mobile profile on normal public
// certificate validation. Profiles never install trust anchors.
var ErrShadowrocketPrivateCA = errors.New("Shadowrocket 试用配置要求代理使用受信任的公开证书")

// Render returns plaintext sensitive bytes. The caller must keep the file
// owner-only, out of logs, browser storage, source control and public links.
// curl only selects and authenticates to the proxy. The server must enforce
// every CONNECT destination even when the client has its own routing rules.
// Private CA curl profiles require proxy-ca.pem in the working directory.
func Render(s Spec, format string) ([]byte, error) {
	if format != "curl" && format != "mihomo" && format != "shadowrocket" {
		return nil, errors.New("不支持此客户端格式")
	}
	host, port, ok := endpoint(s.Endpoint)
	if !ok {
		return nil, errors.New("代理地址须为规范的 HTTPS 主机和可选端口")
	}
	if !token(s.Username) || !token(s.Password) {
		return nil, errors.New("客户端凭据必须为非空的设备授权令牌")
	}
	if len(s.Domains) == 0 || len(s.Domains) > 128 {
		return nil, errors.New("请提供 1 到 128 个已授权的精确域名")
	}
	seen := make(map[string]bool, len(s.Domains))
	for _, name := range s.Domains {
		if !domain(name) || seen[name] {
			return nil, errors.New("目标必须是规范、不重复的完整域名")
		}
		seen[name] = true
	}

	var out bytes.Buffer
	if format == "curl" {
		// An ambient NO_PROXY must not silently bypass the configured proxy.
		out.WriteString("noproxy = \"\"\nproto = \"=https\"\nproto-redir = \"=https\"\n")
		fmt.Fprintf(&out, "proxy = %q\nproxy-basic\nproxy-user = %q\n", s.Endpoint, s.Username+":"+s.Password)
		if !s.PublicCA {
			out.WriteString("proxy-cacert = \"proxy-ca.pem\"\n")
		}
		return out.Bytes(), nil
	}
	if format == "shadowrocket" {
		if !s.PublicCA {
			return nil, ErrShadowrocketPrivateCA
		}
		// This opt-in, split-routing profile is deliberately limited to a
		// single named node and exact hosts. Unmatched traffic goes direct.
		// No groups or client fallback settings are installed. The service
		// still independently enforces the grant and TCP 443 restriction.
		fmt.Fprintf(&out, "[Proxy]\nPathloom=https,%s,%d,%s,%s\n\n[Rule]\n", host, port, s.Username, s.Password)
		for _, name := range s.Domains {
			fmt.Fprintf(&out, "DOMAIN,%s,Pathloom\n", name)
		}
		out.WriteString("FINAL,DIRECT\n")
		return out.Bytes(), nil
	}
	if !s.PublicCA {
		return nil, ErrMihomoPrivateCA
	}
	// The only interpolated strings are strict ASCII atoms. Quoting also
	// keeps YAML scalars such as "true" or numeric-looking tokens as strings.
	fmt.Fprintf(&out, `mode: rule
allow-lan: false
proxies:
  - name: Pathloom
    type: http
    server: %q
    port: %d
    tls: true
    skip-cert-verify: false
    username: %q
    password: %q
rules:
`, host, port, s.Username, s.Password)
	for _, name := range s.Domains {
		fmt.Fprintf(&out, "  - \"AND,((DOMAIN,%s),(NETWORK,TCP),(DST-PORT,443)),Pathloom\"\n", name)
	}
	out.WriteString("  - \"MATCH,REJECT\"\n")
	return out.Bytes(), nil
}

// This is deliberately a strict subset of URI syntax. An endpoint can be a
// DNS name or canonical unicast IPv4 literal, including private and loopback
// IPv4 for an internal test service. A destination must always be a DNS name.
func endpoint(raw string) (string, int, bool) {
	authority, ok := strings.CutPrefix(raw, "https://")
	if !ok || len(authority) > 259 {
		return "", 0, false
	}
	host, value, explicit := strings.Cut(authority, ":")
	port := 443
	if explicit {
		var err error
		port, err = strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != value {
			return "", 0, false
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Is4() || (!ip.IsGlobalUnicast() && !ip.IsLoopback()) {
			return "", 0, false
		}
		// Exclude reserved IPv4 prefixes outside ordinary unicast service.
		if first := ip.As4()[0]; first == 0 || first >= 224 {
			return "", 0, false
		}
	} else if !domain(host) {
		return "", 0, false
	}
	return host, port, true
}

func token(v string) bool {
	if len(v) == 0 || len(v) > 256 {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if !(lower(c) || digit(c) || c >= 'A' && c <= 'Z' || c == '-' || c == '_' || c == '.' || c == '~') {
			return false
		}
	}
	return true
}

// The catalog performs IDNA conversion before export. Do not expand suffixes,
// strip URL components or otherwise reinterpret a caller's target.
func domain(name string) bool {
	if len(name) < 3 || len(name) > 253 {
		return false
	}
	dot := strings.LastIndexByte(name, '.')
	if dot < 1 || dot+1 == len(name) || !lower(name[dot+1]) {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			if c := label[i]; !(lower(c) || digit(c) || c == '-') {
				return false
			}
		}
	}
	return true
}

func lower(c byte) bool { return c >= 'a' && c <= 'z' }
func digit(c byte) bool { return c >= '0' && c <= '9' }
