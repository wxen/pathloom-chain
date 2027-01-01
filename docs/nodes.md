# Operating a Pathloom node hub

[简体中文](nodes.zh-CN.md) · [Project overview](../README.md) · [Security and recovery](../SECURITY.md) · [Request Proxy](../sdk/request-proxy/README.md) · [Fixed Oxylabs ISP](oxylabs.md)

The 0.5.0 node manager routes traffic explicitly submitted by a device or application. It runs on the hub and works without a physical switch or separate site controller. Use only your own or expressly authorized systems and destinations. Check your upstream agreement before issuing credentials. The project license requires prior written permission to provide a network service to third parties.

## 1. Choose a permission boundary

| Entry | Authentication | What controls a request |
| --- | --- | --- |
| Node console at `/` or `/nodes` | Administrator key and six-digit authenticator code | Administrative session, browser origin, anti-forgery token and node configuration version |
| Device endpoint, e.g. TCP 8443 | Device credential, Trojan over TLS 1.3, correct service hostname and SNI | The credential's node policy and limits |
| Per-service proxy on the hub's HTTPS listener, normally TCP 443 | HTTP/1.1 CONNECT over TLS 1.3 with proxy Basic authentication | The same node policy and limits. An API / MCP credential only has this entry. A device credential can also export this URL |
| Classic application and paired-site service | Existing application or device grant | Classic site, port, approved catalog, grant and existing classic routing semantics |

**The node manager has a separate policy database.** Classic `web.domains`, application pins, logical port rules and site readiness do not restrict a new node credential. A default exit opens that credential to a broad set of eligible public destinations. For a single-purpose integration, allow the required targets explicitly and end with `MATCH,REJECT`. Matching a hostname cannot limit encrypted request paths, payloads or methods.

## 2. Enable nodes

### Prerequisites

Use the [Linux hub service](../deploy/pathloom-hub.service) with a dedicated `pathloom` account, a private state directory and an HTTPS hostname you control. A public deployment needs DNS records for that host pointing to the hub, ACME, TCP 80 for domain validation and TCP 443 for the web service. The configured device port must be a separate unused TCP port from 1024 through 65535. The example uses 8443. There is no separate public UDP listener to open. The device server reuses the hub's TLS identity.

**Existing hub.** Stop the service and take an encrypted backup of the complete matching configuration, state, service definition, address files, program and certificate material before upgrading. Retain the existing site inventory, catalog and `web` settings. Add only `nodes` if the existing hub already meets the requirements. Do not repeat `init`. Changing the original `web` scope, including `clients`, can freeze old grants. See the [classic migration notes](upgrade.md). A site or hub without `nodes` keeps its original root page.

**New hub.** Use the [Linux installation layout](deploy.md) and the following example as a starting point for `/etc/pathloom/hub.json`. Replace the sample hostnames before deploying. The classic inventory is required by the shared configuration format. It does not authorize any node. This example has no classic origins and starts with a deny policy for the classic inventory.

```json
{
  "role": "hub",
  "title": "Example hub",
  "listen": ":443",
  "hosts": ["hub.example.org"],
  "acme": true,
  "requireOTP": true,
  "sites": [{
    "id": "studio",
    "label": "Example inventory",
    "model": "TL-SG108E",
    "labels": ["1", "2", "3", "4", "5", "6", "7", "8"],
    "enabled": [4]
  }],
  "origins": [],
  "initialPlan": {"rules": [], "default": "deny"},
  "web": {
    "clients": true,
    "endpoint": "https://hub.example.org",
    "domains": ["docs.example.org"]
  },
  "nodes": {
    "keyFile": "/etc/pathloom/nodes.key",
    "devicePort": 8443
  }
}
```

For a fresh systemd host, save the reviewed configuration as `$HOME/pathloom-setup/hub.json`. The following assumes Linux amd64, an unused service account and no existing installation. Use `pathloom-linux-arm64` on arm64. Run from the checkout. Skip these installation commands on an existing host.

```sh
make linux
bin/pathloom-linux-amd64 validate -config "$HOME/pathloom-setup/hub.json"
sudo useradd --system --user-group --home-dir /var/lib/pathloom --shell /usr/sbin/nologin pathloom
sudo install -d -m 0755 /usr/local/libexec
sudo install -m 0755 bin/pathloom-linux-amd64 /usr/local/libexec/pathloom
sudo install -d -m 0750 -o root -g pathloom /etc/pathloom
sudo install -m 0640 -o root -g pathloom "$HOME/pathloom-setup/hub.json" /etc/pathloom/hub.json
```

### Generate the external state key once

After creating the service account, the root-owned directory `/etc/pathloom` (group `pathloom`, mode 0750) and the configuration, run this on the hub **only for a new node store**. A running node store already has a matching key. Overwriting it loses access to that store.

```sh
sudo sh -eu <<'PATHLOOM'
umask 077
key=/etc/pathloom/nodes.key
test ! -e "$key"
test ! -L "$key"
set -C
openssl rand -hex 32 > "$key"
chown root:pathloom "$key"
chmod 0640 "$key"
PATHLOOM
sudo -u pathloom test -r /etc/pathloom/nodes.key
sudo -u pathloom /usr/local/libexec/pathloom validate -config /etc/pathloom/hub.json
```

The key file is exactly 32 random bytes encoded as 64 hexadecimal characters, optionally followed by one LF. Keep `root:pathloom` mode 0640 with a trusted service group, or use 0600 owned by the service account. A root-only 0600 file is unreadable to the unprivileged service. Use an absolute path, one regular file, one hard link, trusted parent directories and no symlinks. Store a protected recovery copy separately from the encrypted database.

`validate` checks the configuration. Service startup performs actual key reads, state decryption and socket binding. For a **new installation only**, initialize an empty state location and a new private handover directory. Protect the server clock and restrict inbound access to the intended listeners before starting.

```sh
sudo /usr/local/libexec/pathloom init -config /etc/pathloom/hub.json -state /var/lib/pathloom -bundle /root/pathloom-handover
sudo chown -R pathloom:pathloom /var/lib/pathloom
sudo install -m 0644 deploy/pathloom-hub.service /etc/systemd/system/pathloom-hub.service
sudo systemd-analyze verify /etc/systemd/system/pathloom-hub.service
sudo systemctl daemon-reload
sudo systemctl enable --now pathloom-hub.service
```

Use a private authenticated channel to retrieve `admin.txt` and `authenticator.png` from the handover directory. Store the admin key and authenticator separately and secure the recovery copies. Clean up the initial plaintext copies after verification. For a previously initialized instance, restart the backed-up service with the upgraded binary and keep the existing credentials. Check the unit and endpoints, substituting your domain.

```sh
sudo systemctl is-active pathloom-hub.service
base=https://hub.example.org
curl -q --silent --show-error --max-time 15 "$base/healthz"
curl -q --silent --show-error --max-time 15 --output /dev/null --write-out '%{http_code}\n' "$base/api/nodes"
```

Expect an OK health response and 401 for the unauthenticated node state. Open `/nodes`, authenticate, verify that **Overview** loads, then check **Classic console** at `/classic`. If the node manager is disabled, use the classic root page. A health response alone cannot establish device, ISP or client connectivity.

## 3. Register assigned exits

An exit belongs to the hub. Choose **Exits → Add exit** and enter the assignment obtained from your provider. The ID must start with a lowercase letter and contain only lowercase letters, digits and hyphens, at most 32 characters. Reserve `direct`, `deny` and `reject`. Use a stable ID in rules and a human-readable label in the UI.

| Panel transport | What to enter | Protection on the hub-to-upstream hop |
| --- | --- | --- |
| HTTPS proxy · TLS | `https://proxy.example.org:443` without path, user information or query. Enter both username and password in the dedicated fields or leave both empty | Verifies the upstream certificate using TLS 1.2 or newer. Optional upstream credentials require this transport |
| HTTP proxy · IP allowlist | A public IPv4 address and port as assigned by Proxy-Seller or Webshare | Authorize the hub's public source IP with the provider first. The handshake and destination metadata are exposed. No password is sent |
| SOCKS5 · IP allowlist | The provider's public IPv4 and SOCKS5 port | Also requires source-IP authorization and explicit acceptance of an unencrypted upstream hop. No password is sent |

The provider choice selects an integration. It does not purchase a plan, sync an order or guarantee that an advertised “HTTPS” service accepts TLS **to the proxy itself**. Enter assignments individually. For an existing installation, eligible deployment endpoints can appear as inherited entries. Review them before enabling. Editing creates a node-only override. Removing the override restores the original deployment entry. A changed or missing inherited assignment must be reviewed again. The classic catalog and its approvals are managed separately.

After enabling, select **Check**. The hub requests its own HTTPS `/healthz` through that exit and checks the certificate and response. This can consume provider data. The hub name must resolve to an eligible address present on that hub for this test. State records a last observation in memory. A failure leaves routing unchanged. The displayed time includes server-side connection and response work, not the user's device-to-server latency.

## 4. Give each exit an editable policy

In **Policies → New policy**, set a unique name. Pick **Graph** or **Rules**. The following are three independent examples. Register the corresponding IDs first. The names have no special behavior.

| Example policy name | Complete one-line rule | Result for eligible traffic submitted to this policy |
| --- | --- | --- |
| Hub | `MATCH,DIRECT` | Use the server's own network |
| Provider A | `MATCH,isp-a` | Use the assigned Proxy-Seller exit named `isp-a` |
| Provider B | `MATCH,isp-b` | Use the assigned Webshare exit named `isp-b` |

An upstream outage, rejected connection or disabled exit does not select another upstream or the server's direct network. Client-side exceptions remain separate. If the provider replaces an address, check the assignment and observed public source independently.

To limit a credential, use the narrowest policy that serves its purpose. A synthetic example follows.

```text
DOMAIN,docs.example.org,DIRECT
DOMAIN-SUFFIX,assets.example.org,isp-a
IP-CIDR,192.0.2.0/24,REJECT
IP-CIDR6,2001:db8::/32,REJECT
MATCH,REJECT
```

- Conditions run in order, first match wins. A suffix includes the apex and its subdomains. Numeric input has no domain to match. Hub resolution of a domain supplies an address for IP conditions, preferring an eligible IPv4 address when available. Selected upstreams receive a numeric destination.
- **Preview** uses the draft without DNS or a connection. Pasted URLs contribute only the hostname. An earlier IP rule can change the result after resolution. Private, reserved, local-hub and prohibited service destinations remain restricted independently of policy.
- **Import** accepts UTF-8 rule text and a limited rules-only YAML list, up to 32 KiB, 128 conditions and a final `MATCH`. Use network prefixes in canonical form. The editor does not evaluate scripts, resolve remote lists or import a full client profile. Saving normalizes the rules. Use **Export rules** to keep a copy of the draft.
- **Save policy** updates every linked credential. Duplicate a policy before changing just one recipient. Changes to effective rules, referenced exits or credential settings can close active connections. **Restore previous rules** swaps the current and preceding rule set. Clear references in both before deleting a custom exit. A configuration conflict requires refreshing and reviewing the draft.

## 5. Issue and manage credentials

Choose **Credentials → Issue credential**. For each independently managed recipient, issue one credential per policy. For example, two devices with three choices each use six device credentials. An integration can receive its own seventh API credential without inheriting a physical port. Sharing a credential also shares its limits and revocation boundary.

| Setting | Console units and behavior |
| --- | --- |
| Data quota | Combined upload and download in MiB. Zero means unlimited. Changes retain prior consumption |
| Upload / download | Separate limits in KiB/s shared across connections for that credential. Zero means unlimited. Short bursts are possible |
| Concurrent connections | 1–256 per credential. The node service also has a shared cap of 768 active uses |
| Expiry | Local browser time, validated against server time. Blank means no expiry. Use a finite period where practical |

The hub meters relay bytes before delivery. A failed write can count against usage. Finite quotas reserve up to 1 MiB per credential in advance. After an abrupt stop, recovery counts outstanding reservations conservatively. Unlimited counters can lose recent increments. Counts differ from provider bills and exclude traffic outside this hub. There is no cross-hub shared ledger.

**Pause** stops use until re-enabled within the existing quota and expiry. **Rotate secret** invalidates the old secret and removes subscription links containing it. **Revoke credential** deletes the credential and its links. Revoking a subscription alone only prevents future downloads. The administrator can export valid credentials again, so administrator access must be protected like a secret vault.

## 6. Deliver profiles or a single service URL

**Device.** In **Delivery**, choose **Export** and select one to 32 enabled, unexpired device credentials with quota remaining. Display names derive from policy names. Distinct names simplify client selection.

| Format | What is delivered |
| --- | --- |
| Clash Verge Rev · Mihomo | Rule-mode YAML with a manual `Pathloom` group. The hub host, local names and specified private/link-local ranges are direct. Other matched traffic uses the selected node |
| Shadowrocket | A configuration with a manual group and `FINAL,Pathloom`. It contains explicit system, hub and local exceptions |
| Nodes only · Base64 | A list of Trojan URIs. Existing client rules determine which connections reach the hub. Base64 is reversible |

Back up active profiles and retain a verified management connection before testing a new one. The exported profiles do not configure a system TUN, guarantee DNS handling or preserve all custom local rules. A disabled or expired member can make a multi-credential export unavailable. Test DNS, UDP and local resources with each actual client version.

**Subscriptions.** Choose **Create link** for one-time delivery within two minutes or uncheck that option for recurring updates with an optional expiry. The complete HTTPS URL appears only on creation. Treat it as a bearer secret. A one-time GET can consume the link before the transfer finishes. Do not preview it, put it through a shared converter or log request paths. A downloaded profile keeps working according to the credentials inside it.

**API / MCP.** Export **HTTPS proxy URL** for one credential. Put the complete value into the application's optional `proxy` secret field, separate from the service URL and API key. Use a maintained library that supports an HTTPS proxy, HTTP/1.1 CONNECT and independent verification of origin TLS. The [Request Proxy SDK](../sdk/request-proxy/README.md) also accepts a reference to a private file. This setting covers only requests sent by the configured client.

## 7. Protocol limits, verification and recovery

- The HTTPS proxy uses TCP CONNECT. Device UDP datagrams travel inside the device TLS connection. Direct UDP is subject to destination and network restrictions. Relayed UDP is implemented only for eligible IPv4 targets through a Proxy-Seller SOCKS5 assignment. Its [provider restrictions](https://docs.proxy-seller.com/api-v2/http-3-and-udp) still apply. [Webshare](https://help.webshare.io/en/articles/8570214-what-are-the-configuration-errors) supports TCP only on these proxy interfaces. A client UDP flag cannot add service support.
- The server denies private and special-purpose destinations and selected sensitive ports. Clients may handle unsupported UDP differently. Review [Mihomo's rule behavior](https://wiki.metacubex.one/en/config/rules/) and the actual mobile client. Keep origin TLS verification on for every service. A device tunnel protects the device-to-hub hop. It cannot encrypt plaintext applications beyond the hub.
- Compare each credential at an owner-controlled endpoint. Check the expected source separately from a green health result. Use a short-lived test credential to verify rejection, quota, rate, pause and revocation. Confirm unrelated clients keep working. A 407 on HTTPS CONNECT indicates invalid or inactive credentials, 403 a denied request, 429 quota or rate/concurrency pressure and 502 an unavailable route. An origin HTTP status inside a successful tunnel is separate.
- Recheck settings after a restart. The hub stores node data in `nodes.v1.enc` with mode 0600, authenticated under the external key, the exact `web.endpoint` and `nodes.devicePort`. Changing those values can make the file unreadable. A missing database starts a new empty store. Stop and inspect unexpected missing state before serving users. Restore the matching files from a verified backup and reconcile stale grants and usage before reopening access. Never delete encrypted state or regenerate the key as a troubleshooting shortcut.

The authenticated snapshot is `GET /api/nodes`. Node changes use versioned, same-origin, session-authenticated `POST /api/nodes/<operation>` requests. These are console operations. Client credentials belong on the device or CONNECT listener, never in administrative requests. The existing `/api/state`, `/api/live`, `/profiles/`, `/handoff/` and site pairing interfaces remain separate.
