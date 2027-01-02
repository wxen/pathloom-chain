# Pathloom IPv4 0.1.0

[简体中文](README.zh-CN.md) · [Linux gateway](GATEWAY.md) · [Go SDK](SDK.md) · [Node.js and TypeScript](sdk/README.md) · [License](LICENSE)

Use your own Linux gateway for a fixed IPv4 exit. Optionally publish one of your own services to specific source networks for a limited time. The local CLI manages enrollment and produces reviewable files. [WireGuard](https://www.wireguard.com/) carries the traffic. Only the separately invoked Linux controller applies the gateway configuration.

| Choice | What changes | What you need |
| --- | --- | --- |
| Shared exit | Registered devices use the same public IPv4 for outbound traffic | One fixed IPv4 assigned to the gateway |
| Dedicated exit | A single registered device uses an additional, reserved public IPv4 for outbound traffic | A separate address already assigned and routed by your provider |
| Service publication | One approved TCP or UDP port on that device's exit forwards to one port on its tunnel address | An active peer, explicit source prefixes, an open time window and the operator's separate activation |

A device keeps a private tunnel address in every mode. A dedicated exit does not put a public address on its network card. Publication can use a shared exit. An application port is closed by default. The kit neither obtains new addresses nor operates a public proxy.

## Install and rehearse

Choose the archive matching your operating system and CPU. AMD64 means x86-64 and ARM64 includes Apple silicon. Compare its SHA-256 with an independently trusted value, then unpack it in a private directory. These are portable builds without a publisher signature. No WireGuard driver is bundled.

On macOS and Linux, run the included binary or copy it to a new path you control.

```sh
./bin/pathloom-ipv4 version
./bin/pathloom-ipv4 demo
```

On Windows use PowerShell and run `.\bin\pathloom-ipv4.exe demo`. The demo uses ephemeral keys and TEST-NET addresses. Add `-out review` to create a fresh local review directory. It does not bind a port, configure a network interface, or require administrator rights. If building from the source tree, use Go 1.26+ and run `make build` in this directory.

Install the [official WireGuard app](https://www.wireguard.com/install/) for Linux, Windows, macOS, iOS or Android. A mobile device only needs the app. Use an independent connection for setup so a change of default route cannot strand your control session.

## Add a device

1. On the device create a new, distinct WireGuard key pair. Send only the public key to the operator through an authenticated channel. Never reuse an existing device's profile.
2. The operator [initializes the gateway](GATEWAY.md), registers that public key, applies a reviewed revision, and sends back one public grant. Check the gateway public key and endpoint independently. A grant has no cryptographic signature and should be treated as sensitive configuration.
3. Either enter the grant in the official app or generate a client file locally. Inspect its IPv4 route before activation. Enable the tunnel yourself and test a destination you operate. Keep a working route back to the original network.

For the command-line method, create a new private directory on the client. These POSIX examples assume `wg` and `pathloom-ipv4` are already on PATH. Never run key generation over existing files.

```sh
umask 077
mkdir -m 700 my-device && cd my-device
set -C
wg genkey > device.key
wg pubkey < device.key > device.pub
```

After receiving `phone.grant.json`, write a new private file on the same device.

```sh
pathloom-ipv4 profile -grant phone.grant.json -key device.key -out phone.conf -allow-default-ipv4
```

The CLI verifies the key pair. Both private files require a private directory owned by you. On Unix use 0700 directories and 0600 files without hard links. On Windows use user-owned NTFS files and a directory whose access is limited to the current user, SYSTEM and local administrators. Use the official app directly if the filesystem cannot enforce this. A complete `.conf` contains the private key. Do not attach it to issues, post a QR code, or use an online converter.

| Official app field | Value |
| --- | --- |
| Interface private key | Generate on the device or use the matching local key |
| Interface address | Grant `tunnel` followed by `/32` |
| Peer public key | Grant `gatewayPublicKey` |
| Peer endpoint | Grant `endpoint`, including its UDP port |
| Peer allowed IPs | Grant `allowedIPs`, fixed to `0.0.0.0/0` |
| Persistent keepalive | Optional 25 seconds for an idle device receiving authorized service traffic behind NAT. The CLI flag is `-keepalive` |

The profile requests the IPv4 default route. IPv6, DNS, more specific routes, application exceptions and operating-system behavior need an independent review. No DNS server or kill switch is imposed by this module. The assigned exit is not a per-application proxy. The [official quick start](https://www.wireguard.com/quickstart/) and [wg-quick documentation](https://git.zx2c4.com/wireguard-tools/tree/src/man/wg-quick.8) describe the standard tools.

## Manage access

`status -state state` reports desired state and capacity. `gateway: not-checked` is deliberate. The registry cannot confirm a live handshake. Pause retains capacity and closes a device's service windows. Resume keeps those windows closed. Revocation is permanent, deletes approvals, frees the active slot and releases a dedicated exit. The old ID, key and tunnel address remain retired to prevent stale flows from reaching a different device. A fresh enrollment needs a new ID and key.

Every mutation requires a new gateway bundle and an explicit application. If a device is lost, remove it from the running gateway promptly. An old client file can still be used until the gateway actually removes the peer. If an update fails, stop the managed gateway while you investigate. Avoid restoring a snapshot that predates a revocation.

## Build and verification

The source tree provides `make test` and `make check` with Go, Bash, Node.js 22.14+ and Python 3.11+. The latter includes Go's race detector. The Go SDK itself uses the standard library. Windows ACL checks in the CLI also use `golang.org/x/sys/windows`. An offline release build requires the pinned module in the local Go cache. Run `python3 -IBS package.py` from the source checkout to create new archives. See the [gateway guide](GATEWAY.md) for disposable Linux namespace tests.

Pathloom uses the [Pathloom Noncommercial License 1.0](LICENSE). This extension was added on 2027-01-02 for owner-operated devices and noncommercial internal use. WireGuard is a registered trademark of Jason A. Donenfeld. Its applications are installed independently. No private assignments, provider accounts or production keys are included.
