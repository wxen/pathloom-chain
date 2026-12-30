# Pathloom Chain

[简体中文](README.zh-CN.md) · [Node setup](docs/nodes.md) · [Request Proxy SDK](sdk/request-proxy/README.md) · [Security](SECURITY.md) · [Changelog](CHANGELOG.md)

Pathloom Chain is a self-hosted network console for personal and noncommercial internal use. A hub can serve a laptop, phone or individual API integration without a separate hardware gateway. Each credential has an editable routing policy, usage counter, expiry and connection limits.

**Version 0.6.1** includes [scoped console members](docs/access.md) and a [mobile LAN console](docs/lan.md) for independently enrolled gateways. Sign in with the same domain on mobile or desktop. The owner can manage the server and approved sites. Members receive only their assigned view or explicitly granted pause and resume controls. The interface starts in English and supports Simplified Chinese with a [same-origin font subset](third_party/console-han/README.md).

![Node manager showing an editable routing graph with synthetic destinations](docs/nodes-en.png)

## Choose an entry point

**Using a local API router?** Before retiring a desktop proxy, check the router's saved outbound setting even when it has no active connections. The [routed API checklist](compatibility/README.md#local-api-routing) covers this handoff. It is available in `pathloom-check` 0.5.2.

Keep a local copy of [the offline checks and compatibility guide](compatibility/README.md). Run `make build` and `bin/pathloom-check catalog` to review exact service groups before a deployment. Website, sign-in and remote control can each have different network requirements. The helper can export optional, scoped client rules and diagnose incomplete, stale or conflicting connectivity reports without changing the active exit.

| Task | Where to start | Scope |
| --- | --- | --- |
| Manage a hub's exits and routing rules | [Node manager](docs/nodes.md) at `/` or `/nodes` on an enabled hub | Configure assigned upstreams, edit ordered rules as a graph or text, preview a decision and check an exit |
| Connect a desktop or phone | **Credentials → Device**, then **Delivery** | Trojan over TLS on a separate TCP port. Export Clash Verge Rev / Mihomo, Shadowrocket or a node list |
| Route requests from a single service | **Credentials → API / MCP**, then **HTTPS proxy URL** | Pass the private URL to the [Request Proxy SDK](sdk/request-proxy/README.md) or a compatible HTTPS CONNECT client. Keep the service API key separate |
| Use an existing site, service catalog or per-port grant | **Classic console** at `/classic` on an enabled hub, otherwise `/` | Existing device pairing, service reads, restricted application profiles and management APIs remain available |

**Check the permission model before issuing a node credential.** Node policies are independent of the classic site, logical port, application pins and `web.domains` list. Start with explicit destinations and a final `MATCH,REJECT` for limited access. A catch-all exit authorizes a much broader set of eligible public destinations. The server keeps the selected path on failure. A client can still use paths outside the profile, including local exceptions and its own DNS settings.

## Start a node hub

1. Prepare a single-host, OTP-protected HTTPS hub and a separate node encryption key using the [deployment instructions](docs/nodes.md). Existing operators should take a stopped backup before enabling `nodes`. Leave the field absent to retain the classic layout.
2. In **Exits**, review a deployment-provided endpoint or add an endpoint assigned by your provider. Confirm the supported transport and authentication method. Run **Check** against your own hub.
3. In **Policies**, choose a default action and add any exceptions. Inspect the preview and save. Policy edits affect every linked credential.
4. Issue separate credentials for independent recipients. Deliver only the selected profiles privately. A node subscription URL is a secret. Revoke the underlying credential or rotate its secret if a downloaded copy must stop working.

No account, key, proxy address or private assignment is shipped with this project. It does not change switch settings, enable TUN, modify system routes or guarantee that every application uses a node. Check [protocol limits and verification steps](docs/nodes.md) before attaching a device.

## Try the classic console on loopback

Use Linux or macOS with Go 1.26+, Make, Python 3.10+ and curl with HTTPS proxy support. The Go executable embeds the web assets. The optional Node.js SDK installs separately. Initial builds may download verified Go modules.

```sh
git clone https://github.com/wxen/pathloom-chain.git
cd pathloom-chain
make test
make smoke
```

`make check` adds module verification and race tests on supported cgo platforms. The following classic demo binds only to loopback. Choose an unused state directory, then initialize it once.

```sh
make build
umask 077
base="$HOME/.local/share/pathloom-demo"
mkdir -p "$base"
bin/pathloom init -config examples/local.json -state "$base/state" -bundle "$base/owner"
bin/pathloom serve -config examples/local.json -state "$base/state"
```

From another terminal in the same repository, verify the generated certificate and read the built-in sample.

```sh
base="$HOME/.local/share/pathloom-demo"
curl -q --noproxy '*' --cacert "$base/owner/local.pem" https://127.0.0.1:19443/healthz
bin/pathloom fetch -state "$base/state" -site studio -port 3 -domain local.example.test
```

Verify the certificate independently before opening `https://127.0.0.1:19443`. The initial administrator key is in the private owner bundle. Keep it outside the service state directory. Restart with `serve` only. The [classic web sample](examples/local-web.json) uses its own fresh state and a separate loopback port.

![Classic console with synthetic site and rule data](docs/console.png)

## Documentation

| Guide | Contents |
| --- | --- |
| [Node manager](docs/nodes.md) · [节点管理](docs/nodes.zh-CN.md) | Deployment, encryption, provider inputs, routing, limits, device profiles, subscriptions and recovery |
| [Request Proxy](sdk/request-proxy/README.md) · [中文接入](sdk/request-proxy/README.zh-CN.md) | Node.js and TypeScript SDK for optional per-service HTTPS proxying, JSON, SSE and remote MCP |
| [Classic deployment](docs/deploy.md) · [Migration from 0.3 to 0.4](docs/upgrade.md) | Original Linux service installation, state compatibility and backups, in Chinese |
| [Classic architecture](docs/architecture.md) · [Operator guide](docs/operator.md) | Paired sites, logical ports, ordered policy edits and fixed catalog reads, in Chinese |
| [Classic clients](docs/web.md) · [Classic upstreams](docs/upstreams.md) · [Gateway status](docs/gateway.md) | Exact-host TCP 443 application grants, older client defaults and aggregate reporting, in Chinese |
| [Security and recovery](SECURITY.md) · [Third-party notices](third_party/README.md) | Secret handling, failure boundaries, source inventory and redistribution terms |

## Build and release

To exercise the node console, use a regular user account with Node.js 22+, Google Chrome, Python 3.10+ and Go. Run `go mod download` before the first test. The first check uses synthetic responses and the second starts a disposable HTTPS hub on loopback. Each runs in a separate browser context. Neither test needs a live account or provider.

```sh
npm ci --prefix scripts --ignore-scripts --no-fund --no-audit
node scripts/nodes_ui.cjs
python3 -I -B -S scripts/nodes_ui_live.py
```

`make linux` builds the main program and the offline `pathloom-check` helper for Linux amd64 and arm64. For reproducible release archives, run `python3 scripts/package.py` with Python 3.12+ in a clean committed checkout. The script packages the source, both Linux targets, dependency notices and checksums under `dist/`. Use `--out` to choose another directory. Verify the release source independently of its checksums. Keep runtime state, endpoint files, credentials and private handoff materials outside the repository.

## License

This is **source-available software under the [Pathloom Noncommercial License 1.0](LICENSE)**. Personal use, noncommercial internal use, study, modification and free redistribution are subject to its terms. Commercial use, resale, running a network service for third parties and collecting fees or cost recovery require prior written permission from the rights holder. Provider terms and third-party licenses also apply.
