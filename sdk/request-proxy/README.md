# Request Proxy SDK

[简体中文](README.zh-CN.md) · [Transport design](DESIGN.md) · [Service settings schema](service.schema.json)

Request Proxy connects one model API or remote MCP endpoint through an optional, authenticated HTTPS proxy. The service’s own HTTPS URL and API key stay in their usual fields. The extra `proxy` field contains a proxy URL. Users can copy it once from the node console. Prefer storing a reference to the secret on disk.

The package name is `@pathloom/request-proxy`. Install it from this checkout or the source archive. It runs in a trusted Node.js backend, local CLI or Electron main process. It requires Node.js 22.14 or later, ESM and npm. TypeScript declarations ship with the JavaScript source. The core uses Undici and eventsource-parser. There is no local listener or system proxy configuration.

## Quick start

Inside the SDK directory, install only the runtime dependencies for JSON, SSE and plain fetch.

```sh
npm ci --omit=dev --ignore-scripts --no-fund --no-audit
```

Configure **one** provider with a secret lookup. This example reads a local file, sends an authorized request and closes that client's connection pool.

```js
import { createProxyClient } from "./index.mjs"

const network = await createProxyClient({
  url: "https://api.example/v1/models",
  proxyFile: "./credentials/demo-model.proxy"
})
try {
  const result = await network.json({
    headers: { authorization: "Bearer " + modelApiKey },
    signal: AbortSignal.timeout(15_000)
  })
  useModels(result)
} finally {
  await network.close()
}
```

Replace the example endpoint and provide `modelApiKey` through your application's secret store. `useModels` represents your UI. Relative filenames resolve from the process working directory. For a packaged application, resolve the absolute path below the user's private data directory. The operator must permit the selected destination and protocol. The SDK does not change the server policy.

## One optional field

The following is a **synthetic** configuration. The identifiers represent separate credentials.

```json
{
  "url": "https://api.example/v1/messages",
  "proxy": "https://demo:example_only@gateway.example:443"
}
```

| Setting | Meaning |
| --- | --- |
| Omit `proxy` or set it to exactly `""` | Connect to the service using the default OS route, with no application proxy from this SDK. |
| `proxy` | A full HTTPS URL with a client ID and secret. The credential profile accepts ASCII letters, digits, hyphens and underscores in each token. Use the address issued by the console. |
| `proxyFile` | One UTF-8 URL line, optionally ending in LF or CRLF. On macOS/Linux the file must be owned by the process user, mode 0600 or 0400, one hard link. The immediate parent directory must be private, normally 0700. Actual files stay outside source control. |
| `proxyEnv` | The **name** of a nonempty `PATHLOOM_` environment variable holding the complete URL, for example `"PATHLOOM_PROXY"`. Use this or an OS secret manager on Windows. |
| `timeoutMs` | Request deadline in milliseconds, including body consumption. Default 120,000 and maximum 86,400,000. Set a longer deadline for long-running streams. |

Pick one proxy input at most. An explicitly present but undefined `proxy`, an empty secret reference, malformed address or unreadable file is an error. A missing secret never selects the direct route. Reject failed lookups instead of converting them to an empty string in the UI. The proxy input belongs to the transport. Never place it in the model's request JSON or in an MCP prompt.

A blank setting means “do not add a per-service proxy.” Existing OS routing, firewalls, DNS and VPN/TUN software still apply. A configured proxy uses its own verified tunnel. A rejected connection never triggers a direct retry. The proxy decides its own outbound path. A server-side route change may affect existing or subsequent connections according to server policy. To reload a replaced local secret, close this client and create a new one.

## Local credential handoff

Use a local filename stem of up to 48 lowercase letters, digits and hyphens, starting with a letter. The following examples are placeholders. Each file grants access and must remain private. No working credentials or recipient names are distributed.

| Label | Local file | Optional check |
| --- | --- | --- |
| `demo-model` | `credentials/demo-model.proxy` | `node examples/probe.mjs demo-model` |
| `demo-tools` | `credentials/demo-tools.proxy` | `node examples/probe.mjs demo-tools` |
| `demo-work` | `credentials/demo-work.proxy` | `node examples/probe.mjs demo-work` |

The checks above are opt-in network requests to `https://docs.python.org/3/`. Each needs a live grant for that service. They report only the selected label, final HTTP status and time to response headers, or a sanitized error. A successful check demonstrates one authorized request. It does not establish ISP address stability or account eligibility. The SDK archive excludes every live grant. A label alone has no authority.

## API, streams and MCP

- `network.fetch(input?, init?)` behaves like fetch for the configured HTTPS origin. Omit the first argument to use the original endpoint. This returns a standard Response even when the origin responds with an HTTP error. Consume or cancel its body.
- `network.json(init?)` is for JSON at the configured URL. It requires success and a JSON media type and limits the decoded body to 8 MiB. TypeScript may use `network.json<MyType>()`. Validate your own response schema.
- `network.events(init?)` yields decoded SSE messages. Its parser limits buffered incomplete events to 1,048,576 characters. The consumer decides whether a marker such as `[DONE]` ends the stream. See [API helpers](examples/api.mjs).
- Pass a caller's AbortSignal through `init.signal`. Use one client per service and credential for the lifetime of the connection pool. `await network.close()` cancels outstanding work, releases sockets and prevents future use.

For remote MCP Streamable HTTP, install the official TypeScript SDK in your application. This source tree includes it as a development dependency. Running the examples or full test suite here uses `npm ci --ignore-scripts --no-fund --no-audit`.

```js
import { listTools } from "./examples/mcp.mjs"

const catalog = await listTools({
  url: "https://tools.example/mcp",
  proxyEnv: "PATHLOOM_PROXY",
  timeoutMs: 180_000
}, mcpAccessToken, signal)
```

The [MCP adapter](examples/mcp.mjs) passes `network.fetch` to the official `StreamableHTTPClientTransport`, lists available tools and closes its session. It never invokes a tool. A longer-lived application should keep the MCP client and network alive until the integration is disconnected. Provide the MCP access token separately. The tested adapter negotiates protocol 2025-11-25 using SDK 1.32.3. The SDK owns session handling. Distinct OAuth origins need their own reviewed network clients. Local stdio processes and arbitrary child process networking are outside this transport.

## Error handling

```js
import { ProxyClientError } from "./index.mjs"

function userMessage(error, locale) {
  if (error instanceof ProxyClientError) return error.describe(locale)
  return locale.startsWith("zh") ? "服务请求失败" : "Service request failed"
}
```

| Code | Action |
| --- | --- |
| `CONFIG`, `CREDENTIAL` | Check the provider's local settings, secret source and permissions. |
| `TARGET`, `REQUEST`, `REDIRECT` | Use the final HTTPS endpoint. Verify the bound origin and remove reserved headers or transport overrides. |
| `PROXY` | Check `error.status` in the console. A 407 indicates proxy authentication, 403 a policy refusal and 429 a proxy-side limit. No fallback is attempted. |
| `TLS`, `NETWORK` | Check certificates, the fixed route and service availability. Keep certificate checks enabled. |
| `TIMEOUT`, `ABORTED`, `CLOSED` | Respect cancellation and deadlines. Reopen explicitly when credentials or settings change. |
| `HTTP`, `FORMAT`, `LIMIT` | Origin HTTP status, media type or body limits. Inspect only approved diagnostics. |

The wrapper sanitizes its own errors. Model SDKs, MCP libraries, raw fetch responses, tracing tools and application logs may contain user or service data. Display an allowlisted code and status. Do not log a raw provider object, URL, error chain or response body.

## Verify and distribute

```sh
npm ci --ignore-scripts --no-fund --no-audit
npm run check
python3 -I -B -S package_sdk.py --output "$HOME/.local/share/pathloom/request-proxy-export"
```

Tests use loopback TLS servers, ephemeral synthetic credentials and a local OpenSSL executable with `req -addext`. They do not load the handoff profiles. The Python 3.10+ packager copies a fixed list of source files, verifies a SHA-256 manifest and writes `request-proxy-sdk.zip`. Keep your local credentials separate. Share the archive alone. There are no bundled dependencies or production secrets in it. The installed dependency versions are locked by `package-lock.json`.

Pathloom's [noncommercial license](LICENSE) applies to the original integration code. Third-party dependencies retain their own licenses. Production delivery must also respect the chosen network and upstream provider terms.
