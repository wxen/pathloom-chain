# Optional LAN gateway management

[简体中文](lan.zh-CN.md) · [Console roles](access.md) · [Wire types](../lanlink/protocol.go)

Use the HTTPS site from a desktop or a mobile browser. Sign in on **Nodes** with the owner's console key and the current authenticator code. Open **LAN gateways**. This entry requires a configured gateway registration. A device or API proxy credential cannot sign in. Members do not have access to LAN settings.

## Owner workflow

1. Select the gateway. Check the saved version, loaded version, physical port and assignment. The gateway must have checked in, permit writes locally, and return a fresh view.
2. Edit one port. Choose only among assigned exits. The hub egress sends traffic out of the server. A local website exception uses the network at the selected gateway. Shared hostnames affect all applications using them.
3. Review exact service names and additional domains. An extension group contributes individual domains to the same list as custom domains. The combined maximum is 128 entries per port. Selecting a parent domain does not include its subdomains.
4. Save the port draft. Publishing separately applies the selected gateway's **entire saved version**. Verify all ports first. Restoring a previous plan creates a new draft, which also requires a separate publication.
5. If a write's outcome is unclear, manually reload and compare the gateway's actual revision before deciding what to do. A timed-out reply may have followed a completed change. Nothing automatically changes the connection or retries a write. Do not close the browser with unsaved changes.

## What the public hub includes

This release contains the mobile web interface, owner-only API, rendezvous service, common types and synthetic tests. A **separately installed gateway adapter** must implement the local policy and access controls. The public package does not include a private appliance implementation, local site configuration or vendor-specific network enforcement. The hub cannot open a device shell, pick arbitrary client destinations, fetch files or forward inbound connections using this interface.

The optional LAN feature requires a node-enabled hub and two-factor authentication. A gateway initiates its own outbound HTTPS connection. Keep its controller on trusted private addresses. Both ends must enable writes. No additional inbound home firewall rule is required. New deployments have no registration or member by default. The HTTP interface is served under the existing approved HTTPS domain.

## Enrollment contract

Use one independent, cryptographically random 32-byte service credential per gateway, encoded as base64url without padding. Generate it on the trusted gateway, keep it in a private file, and transfer only its digest to the hub through a trusted administrative channel. The digest is SHA-256 of the **encoded credential string**, encoded as unpadded base64url. Never use an administrator password, enrollment QR, client proxy key, short password or subscription. Do not include the credential in arguments, logs or URLs.

The service owner installs `lan.v1.json` in the protected hub state directory as a private regular file with mode 0600. The template below intentionally requires a replacement value. Registration changes take effect on hub startup. Start with writes off.

```json
{
  "schema": 1,
  "sites": [
    {"id":"studio","name":"Studio","digest":"REPLACE_WITH_REGISTERED_DIGEST","write":false}
  ]
}
```

Use distinct IDs and digests for up to 16 sites. Each device may publish a smaller subset than the schema allows. Local enforcement must validate every field, destination assignment, version and confirmation. The registered adapter controls the accuracy of its status. A malformed file disables the LAN channel while leaving ordinary hub operation available. Revocation starts with stopping the adapter or withdrawing its local permission. Remove its registration on the hub, restart in a maintenance window and issue a new independent credential as needed.

## Scope and transport

- `GET /api/session` advertises LAN availability only to the owner. `GET /api/lan/sites` returns brief site status. Owner POST endpoints require the regular authenticated session, JSON content type, same origin and CSRF value.
- `POST /api/lan/state` takes a site ID. `save` additionally takes a positive version, port and a device object. `undo` and `publish` both require an explicit confirmation and the saved version. See [the types](../lanlink/protocol.go) for the complete representation.
- The adapter uses TLS 1.3 with full certificate verification and no redirects. `POST /link/lan` accepts the gateway's bearer credential, refuses browser cookies and origin headers, and exchanges a single typed request or result. The usual poll lasts up to 13 seconds. Only one operation can be active per site. The hub waits at most 3.5 seconds for a poll and 19 seconds total for the operation. The adapter must honor the request's short deadline and never execute an expired request. Use synchronized clocks.
- Gateway heartbeats contain an ID and write capability. Requested views carry saved policy names, host lists, connection status and version information. The hub retains **no durable command queue**. No proxy passwords, user documents, browsing history or arbitrary administrator commands are part of this protocol. The server still sees the gateway's network source, timing and any policy requested by the owner.
- This is a trusted operator relationship. A compromised owner account or hub can affect registered writable sites. Use a separate operator identity for limited delegated work, keep local recovery available, and switch off remote writes at the gateway if that trust changes.

## Testing and maintenance

Run `go test -race ./internal/chain ./lanlink` and the local UI fixtures `node scripts/lan_ui.cjs`, `python3 -I -B -S scripts/lan_live.py` after provisioning the same local test dependencies as the node panel. They use synthetic sites. A public login form alone does not demonstrate a working gateway.

For upgrades, rehearse only on an isolated private state copy. The `check-copy` command requires a file named `rehearsal.flag` containing `offline-copy-v1` followed by one newline. It uses the current service UID and requires a 0700 copy directory containing 0600 files, the original service configuration and access to its existing node encryption key. It reads the copied records with normal store readers and can reconcile counters on that copy. Never place the marker in a live state directory. Only counts and status are returned. Preserve stopped backups, protect key material separately and dispose of the rehearsal copy after the check.
