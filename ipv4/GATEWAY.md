# Linux gateway operations

[简体中文](GATEWAY.zh-CN.md) · [Client setup](README.md) · [SDK](SDK.md)

Use a dedicated interface on a Linux host you administer. The reference controller targets a host whose existing `inet` table has `input` and `forward` base chains at filter priority 0 with policy `drop`. The bundled systemd unit also expects the existing `pathloom-filter.service` to own and restore that table. Review the host firewall and a separate recovery channel before enabling anything. On other layouts, use the offline planner and have the host firewall owner review integration separately.

## Verify in isolation first

Use a disposable Linux machine with kernel WireGuard support, `wireguard-tools`, `iproute2`, `nftables`, `util-linux`, Bash, Python 3.11+ and administrative permission to create network namespaces. Keep Ubuntu's AppArmor policy intact. This kit uses 0700 temporary directories under `/etc/wireguard` because some Ubuntu installations confine `wg` to that directory. Ensure the directory is present and trusted.

From a verified Linux bundle or a source checkout with `make build` completed, run the three tests independently.

```sh
sudo env TMPDIR=/etc/wireguard sh tests/check-linux.sh ./bin/pathloom-ipv4
sudo env TMPDIR=/etc/wireguard bash tests/traffic-linux.sh ./bin/pathloom-ipv4
sudo bash tests/controller-linux.sh ./bin/pathloom-ipv4
```

The first test checks nftables syntax, idempotence and local peer import. The second creates an isolated gateway, two devices and a requester, checks both exits, tests TCP and UDP approval, expiry of an established flow, stopping a publication, peer isolation, pause, resume and revocation. The third verifies controller ownership, restart, stale-revision refusal, and restoration of the initial filter table. These checks use temporary keys and [TEST-NET addresses](https://www.iana.org/assignments/iana-ipv4-special-registry/). No public traffic or provider account is required. Do not run a test expecting it to validate actual WAN ownership.

## Prepare a dedicated installation

The following commands assume an authorized Linux administrator shell, verified files and unused installation paths. Do not overwrite another installation. The unit is optional and does not enable itself.

```sh
install -m 0755 bin/pathloom-ipv4 /usr/local/bin/pathloom-ipv4
install -d -m 0755 /usr/local/libexec/pathloom-ipv4
install -m 0755 gateway-linux.py sync-peers.sh /usr/local/libexec/pathloom-ipv4/
install -m 0644 pathloom-ipv4.service /etc/systemd/system/pathloom-ipv4.service
umask 077
mkdir -m 0700 /etc/wireguard/pathloom-ipv4
cd /etc/wireguard/pathloom-ipv4
set -C
wg genkey > gateway.key
wg pubkey < gateway.key > gateway.pub
```

Run key creation only once in a new directory. Keep the device private key on its own device. The public-key file is a single line from `wg pubkey`. Use the gateway public value for `publicKey` below. Keep the state, bundles, keys, and backups outside source control. Never provide a private key as a command-line value or in an environment variable.

Create a private `gateway.json` using this example. The example deliberately contains a placeholder and documentation addresses. For an actual gateway change the environment to `assigned`, replace the addresses with your assigned values and use your public key.

```json
{
  "schema": 1,
  "environment": "example",
  "publicKey": "REPLACE_WITH_GATEWAY_PUBLIC_KEY",
  "endpoint": "192.0.2.10:51820",
  "subnet": "10.71.0.0/24",
  "capacity": 16,
  "wan": "eth0",
  "hostTable": "pathloom_host",
  "reservedTCP": [22, 80, 443, 8443],
  "reservedUDP": [],
  "sharedIPv4": "192.0.2.10"
}
```

- **Endpoint and exit.** Use literal IPv4 addresses. The endpoint is the WireGuard UDP listener. It can equal the shared exit. Add `"dedicatedIPv4": ["192.0.2.11"]` only for separately assigned addresses. For one-to-one provider NAT, `"mapping": [{"publicIPv4":"192.0.2.10","localIPv4":"172.20.1.10"}]` maps an exit to a distinct private address on the WAN. The provider must separately route that address and preserve the required ports. The controller verifies local assignment. It cannot validate a provider's upstream translation.
- **Capacity.** Select an unused, aligned RFC 1918 subnet from /16 to /30. Its first host is the gateway. Reserve the network, gateway and broadcast addresses. The active plus paused limit is at most 1024 and bounded by the remaining host space. Up to 8192 lifetime enrollments are supported per inventory, subject to subnet size. Up to 128 service approvals can exist. These limits do not predict bandwidth or simultaneous sessions.
- **Reserved ports.** Include every existing listener that must not be used for a publication. The WireGuard UDP port is always reserved. Check upstream firewall policy, operating-system bindings and address ownership. The helper neither changes cloud security groups nor inspects other services.
- **Forwarding.** The controller requires the host's existing IPv4 forwarding setting to be enabled. It never toggles the setting. [Linux documents](https://docs.kernel.org/networking/ip-sysctl.html) side effects of changing it. Leave a host with unrelated routing duties under its existing administrator's control.

## Enroll and review

A device ID and a service name use a lowercase letter followed by up to 39 lowercase letters, digits or hyphens. Keep the original gateway configuration and all current keys for recovery. Never initialize over existing state.

```sh
pathloom-ipv4 init -state state -config gateway.json
pathloom-ipv4 issue -state state -id laptop -public laptop.pub -mode shared
pathloom-ipv4 export -state state -id laptop -out laptop.grant.json
pathloom-ipv4 gateway -state state -out current
pathloom-ipv4 status -state state
```

For a separate provider assignment, issue a new device with `-mode dedicated -ip 192.0.2.11` in place of shared mode. Each device receives only its own grant. Never send the registry or the entire review bundle to a device.

| Review file | Purpose |
| --- | --- |
| `summary.json` | Revision, gateway public key, local addresses, device states, services and source scope |
| `peers.txt` | Public inventory for review only. Never use it as a complete WireGuard configuration |
| `attach.nft` | First-time creation of owned chains and narrow jumps into the existing host filter |
| `rules.nft` | Atomic replacement of owned chain contents for this revision |
| `disable.nft` | Stop forwarding through the dedicated interface and deny the endpoint on its declared WAN address |

The private file used by `wg syncconf` must include the gateway private key. A public-only input can clear the running identity. The controller invokes `sync-peers.sh`, which calls `gateway-profile` to verify the local key and match every reviewed file against the current registry. It creates a 0600 temporary complete configuration, syncs only `plwg0`, verifies the public key and the exact peer /32 set and removes the temporary files. The CLI alone never applies changes.

## Apply and roll back

Run checks only after verifying the files in `current`. A check reads the host configuration and verifies local identity in a temporary private directory. It leaves the network unchanged.

```sh
controller=/usr/local/libexec/pathloom-ipv4/gateway-linux.py
python3 -IBS "$controller" check
```

Use **one** lifecycle owner. For direct control, select `python3 -IBS "$controller" start` to activate reviewed egress. For a host with the expected systemd dependency, load the installed unit and explicitly start it. Review the effect on active sessions before each update.

```sh
systemctl daemon-reload
systemctl start pathloom-ipv4.service
systemctl is-active pathloom-ipv4.service
wg show plwg0 public-key
```

Only enable startup separately with `systemctl enable pathloom-ipv4.service` if desired. Startup requires `pathloom-filter.service` and waits for the host filter and network. A normal start or reload refuses a revision with unexpired service windows. Do not assume egress will restart during such a window. Close the publications, regenerate the bundle and apply it first. Check a connection to a destination you operate from each intended device. Confirm observed source address, DNS, IPv6, return traffic, and the ability to disconnect.

Each change requires a new directory. For instance, after a pause, resume or revocation, run `pathloom-ipv4 gateway -state state -out next` and `python3 -IBS "$controller" check --bundle next`. Under exclusive administrative control, preserve `current` as an unused backup name, rename the reviewed `next` directory to `current`, and then use the matching start action or `systemctl reload pathloom-ipv4.service`. Do not substitute a symlink. Never restore an older revision to undo a revocation.

The controller verifies the host's default-drop base chains, interface ownership, public key, local WAN addresses and subnet overlap. It attaches dedicated hooks ahead of general established-connection rules. It blocks tunnel access to the host, peer-to-peer forwarding and special/private IPv4 destinations. Each peer has a unique /32 and explicit SNAT. Changes temporarily disable forwarding on this interface. A failed preflight leaves an existing revision in place. If a revocation cannot be applied, **stop the gateway immediately**.

To stop the service, use `systemctl stop pathloom-ipv4.service`. Under direct control use `python3 -IBS "$controller" stop`. Stop removes the managed link and the verified hooks and table using an ownership receipt. It retains the private directory and enrollment state. With an unchanged, valid egress bundle, starting again does not require new keys or grants. To remove boot integration, first stop and verify the gateway, then disable the unit. Remove only files you installed. Preserve the registry and key separately under your recovery policy. An ownership mismatch requires local review. Never flush the host ruleset.

## Publish one approved service

Only publish a service you control that has its own authentication and appropriate transport protection. The target is always the registered device's tunnel address. The application must accept traffic at that address. An idle device behind NAT may need `-keepalive`. Use a source /32 where possible. Each service accepts 1–16 non-overlapping, aligned public IPv4 prefixes from /24 to /32. The example address below is reserved for documentation.

```sh
pathloom-ipv4 approve -state state -id laptop -name web -proto tcp -listen 18443 -port 443 -source 198.51.100.7/32
pathloom-ipv4 publish -state state -name web -ttl 1h
pathloom-ipv4 gateway -state state -out reviewed-window
python3 -IBS "$controller" check --bundle reviewed-window
```

Approval alone opens nothing. Inspect the device, source, protocol, external port, application port and UTC expiry in `summary.json`. Only after review and while the egress gateway is managed, apply the new revision explicitly.

```sh
python3 -IBS "$controller" apply-published --bundle reviewed-window
```

Windows last from one second to 24 hours. The gateway checks absolute Unix time in DNAT and in both directions of forwarding for every published flow, including established connections. Keep the gateway clock accurate. No timer process is required. A stale or rolled-back system clock can undermine time guarantees. Do not enable hardware or software flow offload for these flows.

For early closure, use `unpublish -state state -name web`. Use `forget` instead to remove the approval as well. For device changes, use `pause`, `resume` or `revoke` with `-state state -id laptop`. In each case regenerate, review, and **apply** the new bundle immediately. Restore `current` to the latest reviewed egress revision for future boots. For emergency isolation, use the stop action.

[WireGuard namespaces](https://www.wireguard.com/netns/) · [WireGuard tools](https://www.wireguard.com/quickstart/) · [Netfilter reference](https://netfilter.org/projects/nftables/manpage.html) · [Ubuntu AppArmor](https://ubuntu.com/server/docs/how-to/security/apparmor/) · [systemd dependencies](https://www.freedesktop.org/software/systemd/man/latest/systemd.unit.html)
