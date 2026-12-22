package chain

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func nodeName(name string) string {
	label := strings.Map(func(char rune) rune {
		if unicode.IsLetter(char) || unicode.IsNumber(char) || strings.ContainsRune(" -_.", char) {
			return char
		}
		return '-'
	}, name)
	label = strings.TrimSpace(label)
	for _, reserved := range []string{"direct", "reject", "global", "proxy", "pathloom", "pass", "reject-drop", "compatible", "match"} {
		if strings.EqualFold(label, reserved) {
			return "Node " + label
		}
	}
	return label
}

func yamlText(value string) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func (service *nodeService) export(ids []string, format string) (map[string]any, error) {
	if len(ids) < 1 || len(ids) > 32 || format == "proxy" && len(ids) != 1 {
		return nil, errNodeInput
	}
	endpoints := make([]string, 0, len(ids))
	var out strings.Builder
	names := map[string]bool{}
	files := map[string]string{"mihomo": "pathloom-mihomo.yaml", "shadowrocket": "pathloom-shadowrocket.conf", "nodes": "pathloom-nodes.txt", "proxy": "pathloom.proxy"}
	if _, ok := files[format]; !ok {
		return nil, errNodeInput
	}
	if format == "mihomo" {
		out.WriteString("mode: rule\nallow-lan: false\nproxies:\n")
	} else if format == "shadowrocket" {
		out.WriteString("[General]\nbypass-system = true\nskip-proxy = localhost, 127.0.0.1, 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, *.local\nipv6 = true\nudp-policy-not-supported-behaviour = REJECT\n\n[Proxy]\n")
	}
	for index, id := range ids {
		account := service.db.Credentials[id]
		if !account.activeAt(service.now().Unix()) || account.Quota > 0 && account.Used >= account.Quota || slices.Contains(ids[:index], id) {
			return nil, errNodeAccess
		}
		if format == "proxy" {
			destination, _ := url.Parse(service.endpoint)
			if destination.Port() == "" {
				destination.Host = net.JoinHostPort(destination.Hostname(), "443")
			}
			destination.User = url.UserPassword(id, account.Password)
			out.WriteString(destination.String())
			break
		}
		if account.Kind != "device" {
			return nil, errNodeInput
		}
		base := nodeName(service.db.Policies[account.Policy].Name)
		name := base
		for duplicate := 2; names[strings.ToLower(name)]; duplicate++ {
			name = base + " " + strconv.Itoa(duplicate)
		}
		names[strings.ToLower(name)] = true
		endpoints = append(endpoints, name)
		switch format {
		case "mihomo":
			fmt.Fprintf(&out, "  - name: %s\n    type: trojan\n    server: %s\n    port: %d\n    password: %s\n    sni: %s\n    udp: true\n    skip-cert-verify: false\n", yamlText(name), yamlText(service.host), service.port, yamlText(account.Password), yamlText(service.host))
		case "shadowrocket":
			fmt.Fprintf(&out, "%s = trojan, %s, %d, password=%s, peer=%s, allowInsecure=0, udp-relay=true\n", name, service.host, service.port, account.Password, service.host)
		case "nodes":
			entry := url.URL{Scheme: "trojan", User: url.User(account.Password), Host: net.JoinHostPort(service.host, strconv.Itoa(service.port)), Fragment: name}
			entry.RawQuery = url.Values{"sni": {service.host}, "allowInsecure": {"0"}}.Encode()
			out.WriteString(entry.String() + "\n")
		}
	}
	if format == "mihomo" {
		out.WriteString("proxy-groups:\n  - name: Pathloom\n    type: select\n    proxies:\n")
		for _, name := range endpoints {
			out.WriteString("      - " + yamlText(name) + "\n")
		}
		out.WriteString("rules:\n  - \"DOMAIN," + service.host + ",DIRECT\"\n  - \"DOMAIN-SUFFIX,local,DIRECT\"\n")
		for _, block := range []string{"10.0.0.0/8", "127.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16"} {
			fmt.Fprintf(&out, "  - \"IP-CIDR,%s,DIRECT,no-resolve\"\n", block)
		}
		for _, block := range []string{"::1/128", "fe80::/10", "fc00::/7"} {
			fmt.Fprintf(&out, "  - \"IP-CIDR6,%s,DIRECT,no-resolve\"\n", block)
		}
		out.WriteString("  - \"MATCH,Pathloom\"\n")
	} else if format == "shadowrocket" {
		out.WriteString("\n[Proxy Group]\nPathloom = select, " + strings.Join(endpoints, ", ") + "\n\n[Rule]\nDOMAIN," + service.host + ",DIRECT\nFINAL,Pathloom\n")
	}
	content := out.String()
	if format == "nodes" {
		content = base64.StdEncoding.EncodeToString([]byte(content))
	}
	return map[string]any{"ok": true, "filename": files[format], "content": content}, nil
}

func (a *App) serveNodeProfile(writer http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || r.Header.Get("Origin") != "" || r.Header.Get("Purpose") != "" || r.Header.Get("Sec-Purpose") != "" || !a.allow("sub:"+peerKey(r), 60, time.Minute) {
		fail(writer, 403, errNodeAccess)
		return
	}
	id, key, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/subscriptions/"), "/")
	if !ok || !canonicalToken(id, 12) || !canonicalToken(key, 32) {
		fail(writer, 404, errNodeMissing)
		return
	}
	profile, err := a.nodes.download(id, key)
	if err != nil {
		fail(writer, 404, errNodeMissing)
		return
	}
	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", profile["filename"]))
	writer.Header().Set("X-Robots-Tag", "noindex, nofollow")
	_, _ = writer.Write([]byte(profile["content"].(string)))
}

func (service *nodeService) download(id, key string) (map[string]any, error) {
	service.mu.Lock()
	defer service.mu.Unlock()
	sub := service.db.Subscriptions[id]
	now := service.now().Unix()
	if sub == nil || !equal(sub.Digest, hash(key)) || now < sub.Created || sub.Expires > 0 && now >= sub.Expires {
		return nil, errNodeMissing
	}
	profile, err := service.export(sub.Items, sub.Format)
	if err != nil {
		return nil, err
	}
	if sub.Once {
		delete(service.db.Subscriptions, id)
		service.db.Version++
		if err = service.save(service.db); err != nil {
			return nil, err
		}
	}
	return profile, nil
}
