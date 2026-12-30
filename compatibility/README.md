# Route compatibility and offline checks

[简体中文](README.zh-CN.md) · [Chain overview](../README.md) · [Endpoint catalog](catalog.json)

`pathloom-check` is an optional, local command for two tasks. It renders narrowly scoped route templates and evaluates observations from one selected path. It reads no running client configuration, contacts no service, changes no routes and starts no listener. The Go package exposes `Catalog`, `Export`, `Required`, `Decode` and `Assess` to other tools.

Build once from the repository root using the [project prerequisites](../README.md). Keep the executable and these instructions available locally. The main server binary does not include this command.

```sh
go build -trimpath -o bin/pathloom-check ./cmd/pathloom-check
bin/pathloom-check catalog
go test ./compatibility ./cmd/pathloom-check
```

## Decide which connections to approve

A website visit, successful sign-in, an online device, a new session and sustained display or input are separate observations. Sunlogin documents both peer connections and server forwarding. A list of hostnames cannot identify every peer or relay. Verify the client, edition, role, operating system and account rights with the vendor. If the client reports a region or entitlement restriction, request vendor review and keep the existing exit. [Sunlogin connection guide](https://service.oray.com/question/16055.html)

Approving local egress can expose the local public source to the destination and affect **every application using the same matching host, protocol and port**. The device owner should approve each exception. Nothing is selected by default. An endpoint in the candidate groups needs independent confirmation for the installed version before use.

| Group | Transport | What to verify |
| --- | --- | --- |
| `sunlogin-site` | TCP 443 | Only the [Sunlogin website](https://sunlogin.oray.com/) |
| `sunlogin-login` | TCP 443 | The vendor names `client.oray.net` in a login diagnostic. This says nothing about session availability. [Login FAQ](https://service.oray.com/question/831.html) |
| `sunlogin-control`, `sunlogin-biz` | TCP 443 | Separate candidate groups. A Windows troubleshooting article mentions `slapi.oray.net`. It does not establish a cross-platform dependency or verify every transport. [Vendor troubleshooting](https://sunlogin.oray.com/news/53613.html) |
| `sunlogin-session-tcp`, `sunlogin-session-udp` | TCP 443 or UDP 4118 | Optional, version-dependent candidates. Each group enables only its named transport. Confirm each endpoint and port separately. |

The candidate groups are examples for review. The vendor pages above do not establish a complete list or confirm each candidate host and port. See [catalog.json](catalog.json) for every exact name. Do not infer hosts from a parent domain, a shared address or a numbering pattern. No inbound ports are required by this exporter.

### Separate choices for coding assistants

All six groups below use exact hosts on TCP 443. A regional product label describes the intended client edition. A host can be shared across versions, regions, API paths or other applications. Review the selected hosts with the owner before exporting. Shared-host notices appear on standard error so redirected rule text stays importable. No group selects a related product automatically.

| Group | Exact hostnames | Vendor evidence |
| --- | --- | --- |
| `workbuddy-cn` | `workbuddy.cn`, `www.workbuddy.cn` | [WorkBuddy browser sign-in](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Installation-Win-Guide) |
| `tencent-copilot-cn` | `copilot.tencent.com`, `api.copilot.tencent.com`, `copilot-invite.tencent.com` | [Tencent enterprise endpoints](https://cloud.tencent.com/document/product/1831/134363) and [CodeBuddy endpoints](https://www.codebuddy.cn/docs/ide/Getting-Started/Upgrade-5.0) overlap. |
| `trae-cn` | `trae.cn`, `www.trae.cn`, `api.trae.cn`, `lf-cdn.trae.com.cn` | [China sign-in](https://docs.trae.cn/enterprise_login-failure?lang=zh) and [vendor support guidance](https://forum.trae.cn/t/topic/2564) |
| `deepseek-harness` | `platform.deepseek.com`, `harness.deepseek.com`, `api.deepseek.com` | [Harness defaults](https://github.com/deepseek-ai/deepseek-harness/blob/c66d0951286d8351e85186dc50d660ae2703ba4c/packages/account/deepseek-account/README.zh.md#L57-L78) include the [shared API](https://api-docs.deepseek.com/zh-cn/). |
| `kimi-code-cn` | `api.kimi.com`, `auth.kimi.com`, `code.kimi.com` | [Membership API and authentication](https://www.kimi.com/code/docs/kimi-code-cli/configuration/env-vars.html) and [desktop downloads](https://www.kimi.com/help/kimi-code/desktop-getting-started). Authentication and downloads can span regions. |
| `moonshot-metered-cn` | `api.moonshot.cn` | [Metered platform access](https://www.kimi.com/help/kimi-code/faq) is separate from Kimi Code membership. |

For only the Kimi Code API, omit sign-in, downloads and metered platform traffic by naming the single host.

```sh
bin/pathloom-check export -format mihomo -groups kimi-code-cn -hosts api.kimi.com -allow-local
```

## Export for a LAN client

```sh
bin/pathloom-check export -format mihomo -groups sunlogin-login -allow-local
```

The output is a [YAML sequence fragment](examples/login-only.mihomo.txt) for the existing `rules:` list. Insert it after mandatory deny rules and before broader matches, preserving the final action. Each item joins an exact `DOMAIN`, `NETWORK` and `DST-PORT` with `AND`. `DIRECT` means the network available to the client. An external gateway can still apply its own policy. Check support for logical rules in the installed engine. [Mihomo rule syntax](https://wiki.metacubex.one/en/config/rules/)

To target just one independently confirmed candidate, restrict the selected group with `-hosts`. Use the second acknowledgement only after confirming the name, port and direction.

```sh
bin/pathloom-check export -format mihomo -groups sunlogin-control \
  -hosts slapi.oray.net -allow-local -confirm-candidates
```

Both selection options accept comma-separated identifiers. Omitting `-hosts` selects every name in the specified groups. An empty filter, unknown or repeated name, unsupported format, extra group with no matching hosts or missing approval fails the entire export. No default action or fallback group is appended to the Mihomo fragment. A numeric destination without a known name can miss these rules. Preserve the existing action and review the client rather than broadening the permission. Never install this fragment as a complete client profile.

### Classic TCP 443 application grants

Use these exports together only for a **new, isolated Classic site policy**. The [classic web listener](../docs/web.md) accepts explicit CONNECT requests on TCP 443. Use the JSON array for `web.domains` and grant the application only those names. The [complete example policy](examples/login-only.classic.txt) ends in `MATCH,REJECT`. Replacing a shared policy would deny unrelated traffic. Keep existing plans intact. The exporter rejects UDP for both Classic formats.

```sh
bin/pathloom-check export -format domains -groups sunlogin-login -allow-local
bin/pathloom-check export -format classic -groups sunlogin-login -allow-local
```

The Classic site opens matching connections from that site. The [node manager](../docs/nodes.md) uses a different permission model, where `DIRECT` uses the hub and `DOMAIN` alone cannot express a transport and port limit. Do not use this Classic output there.

Before changing a client, retain a known-good copy and a separate local management channel. Validate the full candidate profile offline. In an authorized test, check the selected host, an unrelated sibling, a different port and the default action. Establish a new remote session and verify continuing interaction. Restore the saved copy manually if needed. No successful syntax check establishes remote access.

## Evaluate a path without the control plane

```sh
bin/pathloom-check template -access gateway -exit provider -service sunlogin
bin/pathloom-check health -lang json < compatibility/examples/control-offline.json
```

The template starts with `checked: 0` and unknown checks. A trusted local observer supplies fresh results on standard input. The [historical example](examples/control-offline.json) intentionally reports stale evidence today and exits with code 1. Never restamp saved observations. This input is independent of [gatewayReport](../docs/gateway.md) and readiness permissions.

Send one JSON object of at most 4 KiB. Use `schema` 1, `checked` equal to the **oldest** observation's Unix time in seconds and a `checks` object with `pass`, `fail` or `unknown` values. Omitted checks remain unknown. Future timestamps and observations at least 15 seconds old cannot indicate health. Avoid identifiers, addresses, credentials, URLs and session contents. Use one snapshot per path.

| Selection | Checks to collect |
| --- | --- |
| All paths | `device` endpoint power and adapter, `link` local carrier and cabling, `carrier` access provider WAN service, `daemon` forwarding service and loaded revision, `dns` approved resolution, `control` independent administrative read |
| `access` = `gateway` or `client` | Add `gateway` for gateway forwarding only when one is in the path |
| `exit` = `local`, `hub` or `provider` | Add `hub` for hub and provider paths. Add `provider` for actual upstream service through the selected assignment. |
| All services | `tcp` connection, `tls` certificate and name, `response` expected application result, `source` intended egress confirmed by an owner-controlled HTTPS endpoint through this path |
| `service` = `https` or `sunlogin` | For Sunlogin also collect `entitlement`, `login`, `presence`, `session` and `transfer`. Record an explicit vendor restriction as failed entitlement. Unverified rights remain unknown. |

The observer must already have consent to perform the checks. This package only assesses reported evidence. An open TCP listener alone leaves the result unknown. The data path and management results are independent. `healthy` requires both to pass, `degraded` means the path passed while management could not be verified, `failed` means a path check failed and `unknown` means insufficient evidence. A failed observation does not establish the cause. Human output defaults to English. Use `-lang zh-CN` or `-lang json` for structured bilingual advice. Exit codes are 0 for healthy, 1 for any other assessment and 2 for invalid input or usage.

### Local API routing

Use `bin/pathloom-check template -access gateway -exit local -service routed-api` for a local API router whose intended endpoint uses an approved local exit. Substitute the actual access method and assigned exit. Each [example](examples/router-unavailable.json) is synthetic. The checker does not read another application's settings or make requests.

| Check | Evidence to collect locally |
| --- | --- |
| `localRouter` | Confirm the application's configured local endpoint responds and the expected provider is selected. A router health page checks this stage only. |
| `outbound` | Check application, provider and inherited proxy settings. Verify any explicit next hop belongs to the expected process and is ready. If the approved plan uses the operating system network directly, verify that choice and that no stale override remains. |
| `forwarded` | Confirm one fresh, authorized request succeeded through that router and reached the intended provider. A successful request made outside the router cannot fill this field. Keep it unknown if the test would require an unapproved request or cost. |

Before moving a proxy to standby, check its saved dependants even if there are no active sockets. Local routing mode and an optional outbound proxy are separate settings. A stale outbound address can cause an HTTP 502 while the local input and network both work. Check for dependencies in other profiles before changing a shared setting. Avoid replaying a user prompt or failing over silently. Record only the three check results, never a raw URL, key, prompt, response body or request log.

### Manual recovery

1. Keep the selected exit. A failed link can time out. The checker never rotates a provider, falls back to another network, changes a rule or stops a service.
2. If management is unavailable, use a trusted local console or a directly attached display and keyboard. Check endpoint and gateway power, the assigned cable and port, the carrier, the forwarding service and the last approved revision. Keep the independent management path open.
3. Confirm hub health separately from the actual upstream, authorization, expiry and quota. Recheck the expected response and source through the original path. If a different public source is necessary, obtain explicit approval first and close sensitive applications before the change.
4. Verify a fresh management session, then repeat the application checks. A recovered admin page alone does not establish usable forwarding.

## Extend the catalog

Add a separate group per purpose and transport in [catalog.json](catalog.json). Keep website, authentication, model and session dependencies separate. Include a bilingual purpose, exact names and an official public source when available. Mark unconfirmed entries as candidates. Expand protocol support only with matching validation, negative tests and operator documentation. Public templates contain no deployment addresses or device identifiers.
