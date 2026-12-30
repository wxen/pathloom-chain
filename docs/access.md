# Console access by role

[简体中文](access.zh-CN.md) · [Node manager](nodes.md) · [Security and recovery](../SECURITY.md)

An owner can let someone check usage or pause a specific device from a phone without giving them the owner key. Open the [node hub](nodes.md) at its HTTPS domain on a desktop or mobile browser. The same identity has the same permissions on both.

Delegation is optional on a hub with `nodes` enabled. No additional identities exist initially. The original owner continues to sign in with the existing admin key and authenticator. A classic site or a hub without nodes keeps its existing login and console.

## Choose the smallest scope

| Console identity | What the server permits |
| --- | --- |
| Owner | Existing node and classic administration, member assignments and the LAN console when configured |
| Viewer | Only the name, type, enabled state, expiration, quota, usage and current connection count of explicitly assigned node credentials |
| Operator | Everything a viewer can see, plus pause and resume on those exact credentials |

A member cannot change an exit, policy, credential binding, quota, rate or expiry. Members cannot export a proxy URL or profile, issue subscriptions, run upstream checks, inspect other users, retrieve the classic configuration or manage the LAN. The server enforces these restrictions before dispatching administrative operations. An operator can resume a credential that the owner paused. Remove that assignment first if the pause must remain under owner control.

A **console member** is a person. A **node credential** authorizes proxy traffic. Assigning a credential to a console member permits the operations in the table. It does not give the member the proxy password or permission to download a profile. Existing proxy credentials, independent delivery links, site pairing and classic application grants retain their own lifecycles.

## Enroll and manage a member

1. Sign in as the owner. Select a distinct display name, either Viewer or Operator, and 1–32 existing device or API credentials. Assign the minimum set. An empty list never means all credentials.
2. Create the member. The response shows a new console key and an authenticator QR code with a manual setup secret once. Deliver the key and the authenticator setup through separate trusted channels. The QR and manual value encode the same factor. Do not paste them into logs, issue reports or screenshots. If delivery is interrupted, check the directory, revoke that membership and enroll again.
3. The member opens the same HTTPS domain and enters the **complete member key** plus the current six-digit code. No separate username is needed. Confirm the visible credentials match the assignment.
4. To change a role or assignment, replace the member's complete selection. This ends the member's current sessions. The key and authenticator still work on the next sign-in. Revoke and create a new membership to replace lost factors.
5. Revocation removes that identity and ends its sessions. It does not rotate a proxy secret or invalidate a previously delivered profile. Revoke or rotate the underlying credential separately if needed. Deleted credential IDs disappear from the member's summary. A new credential with the same name requires explicit assignment.

Names must be unique ignoring case and contain 1–64 Unicode characters, without leading or trailing whitespace, control or formatting characters. `Owner` is reserved. The directory holds up to 64 members. The existing service-wide limit of 64 active console sessions also applies. A session expires after 20 idle minutes or 8 hours in total. Polling session metadata or the member summary does not extend the idle limit.

## Same-origin interface

Keep the existing TLS, session cookie and origin checks. Send JSON on POST and include the current `X-CSRF-Token` on all authenticated POSTs. Read `csrf` from `GET /api/session`. The public `/api/info.role` describes a deployment (`hub` or `site`). The authenticated session's `role` describes a person.

| Request | Input and output |
| --- | --- |
| `POST /api/login` | Existing `{key, otp}` for owner and members. Sets the same type of secure session cookie. |
| `GET /api/session` | `{id, name, role, csrf, canManageAccess, lanAvailable}`. Only the owner can have either capability. |
| `GET /api/access` | Owner only. `{version, members}`. Each member has `id, name, role, items, created`. |
| `POST /api/access/create` | Owner only. `{version, name, role, items}`. Returns `{ok, id, version, key, otp, qr}`. The QR is a PNG data URL. |
| `POST /api/access/update` | Owner only. `{version, id, name, role, items}`. Returns `{ok, id, version}`. |
| `POST /api/access/revoke` | Owner only. `{version, id}`. Returns `{ok, id, version}`. |
| `GET /api/nodes/summary` | Viewer or operator. `{csrf, role, version, now, credentials}`. Each entry has `id, name, kind, enabled, expires, quota, used, active`. |
| `POST /api/nodes/toggle-credential` | For an operator, exactly `{version, id, enabled}`. The ID must be assigned and `enabled` must be a boolean. Returns `{ok, id}`. The owner's existing node API remains available. |
| `POST /api/logout` | Any signed-in identity. Ends that session. |

Use `viewer` or `operator` in member edits. `items` contains credential IDs. Time values use Unix seconds, usage and quota use bytes. Expiration or quota of zero means no limit of that type. Enabling a credential does not remove existing expiry, quota or policy restrictions.

**Versions are independent.** Access writes use the directory version from `/api/access`, initially 1. Operator changes use the node version from `/api/nodes/summary`. Member login does not advance either version. A successful toggle advances the node version and records the operation and member ID in the owner's node event list. Changing a credential's enabled state can close its active connections.

Handle 400 as an invalid request, 401 as an ended session or invalid sign-in, 403 as insufficient permission, 404 as a missing member, 409 as a revision conflict, 429 as throttling and 503 as temporary unavailability. Reload the relevant view after a conflict or interrupted response. Never automatically repeat a mutation.

## Storage and recovery

The owner files and `nodes.v1.enc` retain their formats. The first member creation adds `access.v1.enc` in the same private state directory. It uses mode 0600, the existing node encryption key, a distinct authenticated context bound to the endpoint and device port, and atomic replacement. Member keys are stored as salted Argon2id digests. Each member has a separate authenticator secret and a persisted last accepted time step. No enrollment keys appear in the directory or the usage summary.

Back up the **complete matching state and configuration** with the service stopped. Protect the external key separately. A missing access directory file gives an empty member list. If the file exists but cannot be validated, delegation is unavailable and the directory API returns 503. The original owner and existing forwarding remain independent. Restore a verified matching backup and review memberships before reopening service. Older programs do not manage these members. Restoring old state can also restore previously revoked assignments.

`reset-admin` replaces the original owner credentials only. Review and revoke additional memberships separately when recovering a deployment. The separate `pathloom-check` CLI remains an offline tool and grants no console access.

## Reproduce the checks

From a prepared checkout, these tests use temporary state, synthetic credentials and in-process HTTP requests. They do not require a live hub or external provider.

```sh
go test -count=1 -run '^TestAccess' ./internal/chain
go test -race -shuffle=on -run '^Test(Access.*|NodeAdminUsesExistingSession|SessionDeadlinesAndCapacity)$' ./internal/chain
```

For a browser acceptance test, use a disposable test hub with two synthetic credentials and independent browser profiles. Sign in as each role. Verify that only assigned usage appears, that a viewer has no controls and that an operator can pause and resume only its own assignment. Confirm the owner still sees both credentials. Change one membership, verify that only its sessions end and confirm the other user's access after restarting the test hub. Keep enrollment screens and delivery values out of screenshots.
