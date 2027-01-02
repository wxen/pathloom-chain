# Pathloom Chain

[简体中文](README.zh-CN.md) · [Download v0.7.0](https://github.com/wxen/pathloom-chain/releases/tag/v0.7.0) · [Deployment](docs/nodes.md) · [Developers](#for-developers) · [License options](LICENSING.md)

**Give each device or application its own route.** Run a Linux hub, define ordered network policies, and issue credentials with independent traffic counters, expiration, concurrency and rate limits. A single laptop or phone can use the hub without a hardware gateway.

![Policy editor in the desktop console](docs/screens/policy-desktop-en.png)

## Control from a phone

Visit `/nodes` on your own HTTPS domain. The owner signs in with the key for that server and a current, single-use authenticator code. Use `/lan` for an enrolled gateway. Its outbound connector keeps the home management port private. Review the port and the current revision before publishing.

<p align="center">
  <img src="docs/screens/overview-phone-en.png" width="31%" alt="Node usage and exit overview on mobile">
  <img src="docs/screens/lan-phone-en.png" width="31%" alt="Mobile LAN gateway and active ports">
  <img src="docs/screens/lan-review-phone-en.png" width="31%" alt="Review changes before publishing a revision">
</p>

*Screens use synthetic data at 393 × 852 CSS pixels. [More bilingual mobile views](docs/screens/README.md).*

## Choose the scope

| Task | Use | First decision |
| --- | --- | --- |
| Route one API or remote MCP connection | [Request Proxy SDK](sdk/request-proxy/README.md) | Configure an optional HTTPS proxy URL separately from the model or service key |
| Connect a laptop or phone | [Device profiles](docs/nodes.md) | Use a new grant for each device. Export Mihomo, Shadowrocket or a node list |
| Use an assigned upstream | [Exits](docs/upstreams.md) · [Fixed ISP configuration](docs/oxylabs.md) | Explicitly bind a hub exit, Proxy-Seller, Webshare, Oxylabs ISP or another supported HTTPS service |
| Share a fixed IPv4 address | [Pathloom IPv4](ipv4/README.md) | An enrolled WireGuard peer uses the Linux server’s public IPv4. A dedicated address requires an additional assigned IP |
| Publish your own service | [Gateway operator guide](ipv4/GATEWAY.md) | Approve a peer, port, protocol and sources, then explicitly open a time window. Default is closed |
| Manage an existing wired site | [Pathloom Guard](https://github.com/wxen/pathloom-guard) · [Mobile connector](docs/lan.md) | Pair the local controller first. Connecting a new server does not silently publish a route |

## Download and run

| Artifact | Contains |
| --- | --- |
| Linux hub [x86-64](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/pathloom-chain-v0.7.0-linux-amd64.tar.gz) · [ARM64](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/pathloom-chain-v0.7.0-linux-arm64.tar.gz) | Server, `pathloom-check`, embedded UI, local deployment helpers, configuration examples, instructions and notices |
| [IPv4 tools and SDKs](https://github.com/wxen/pathloom-chain/releases/tag/v0.7.0) | Separate Linux, macOS and Windows bundles for x86-64 and ARM64. Use the official WireGuard app on mobile |
| [SHA-256 manifest](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/SHA256SUMS) | File integrity for the published packages. Obtain it from a trusted channel |

1. Verify the downloaded archive, then extract it as an ordinary user into an empty private folder. Read [the node setup](docs/nodes.md) before installing anything.
2. Prepare an HTTPS domain, a separate device port, a dedicated unprivileged account, an owner bundle and protected node storage. Keep all credentials outside the checkout.
3. Create an exit and test an owned destination. Build a policy as a graph or text. An explicit final `MATCH,REJECT` is useful for limited access. A catch-all exit authorizes more destinations.
4. Grant one device or application access. Transfer its configuration privately. Revoking a subscription prevents later downloads. Pause or revoke the underlying grant to stop an installed copy.

If the assigned path fails, the hub does not choose another exit. A client's independent DNS, local exceptions and traffic outside its configuration still require review. The [mobile permission model](docs/access.md) separates owners, operators and viewers. See [transfer accounting](docs/transfer-cost.md) before budgeting large downloads.

## For developers

| Integration | Package or guide |
| --- | --- |
| Optional HTTPS proxy, JSON, streaming responses and remote MCP | [Node.js / TypeScript](sdk/request-proxy/README.md) · [npm archive](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/pathloom-request-proxy-0.1.0.tgz) |
| Public IPv4 grants, withdrawal, and gateway configuration | [Go](ipv4/SDK.md) · [Node.js / TypeScript](ipv4/sdk/README.md) |
| Site status and owner-managed port policies | [Protocol](lanlink/protocol.go) · [LAN registration](docs/lan.md) |
| Check a stale saved proxy, a route or a local service dependency | [Offline diagnostics](compatibility/README.md) |

Public IPv4 management uses a separate local CLI and registry. The web console manages proxy grants. The IPv4 tool does not purchase addresses, install VPNs or automatically publish services. See [security](SECURITY.md) and [upgrade and recovery](docs/upgrade.md).

## Build from source

```sh
go mod download
make build
make test
python3 -IBS scripts/package.py
```

Use Go 1.26 or later and Python 3.12 or later for packaging. The packaging command requires a clean committed checkout and a new destination. See [the developer walkthrough](docs/developer-start.md) for the local classic console, optional browser tests and more guides.

## Licensing

Personal and noncommercial internal use, modification and free sharing are available under the [Pathloom Noncommercial License 1.0](LICENSE). Commercial use, resale, external services and recovery of operating costs require separate prior written permission from [wxen](https://github.com/wxen). [Choose a license](LICENSING.md) · [Third-party notices](third_party/README.md) · [Release history](CHANGELOG.md)
