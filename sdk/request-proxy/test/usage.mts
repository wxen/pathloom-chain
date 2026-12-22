import { createProxyClient, ProxyClientError, type ProxyClientOptions } from "@pathloom/request-proxy"
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js"

const settings = { url: new URL("https://service.example/mcp"), proxyEnv: "PATHLOOM_PROXY" } satisfies ProxyClientOptions
await using network = await createProxyClient(settings)
const fetcher: typeof fetch = network.fetch
new StreamableHTTPClientTransport(settings.url, { fetch: fetcher })
await network.fetch()
const result = await network.json<{ model: string }>()
result.model.toUpperCase()
for await (const event of network.events({ signal: AbortSignal.timeout(1000) })) {
  event.data.toLowerCase()
}
new ProxyClientError("TLS").describe("zh-CN")
