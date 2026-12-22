import { Client } from "@modelcontextprotocol/sdk/client/index.js"
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js"
import { createProxyClient } from "../index.mjs"

export async function listTools(settings, apiKey, signal) {
  if (apiKey !== undefined && (typeof apiKey !== "string" || !apiKey || /[\r\n]/.test(apiKey))) {
    throw new TypeError("Invalid API key")
  }
  const network = await createProxyClient(settings)
  try {
    const headers = apiKey === undefined ? {} : { authorization: "Bearer " + apiKey }
    const transport = new StreamableHTTPClientTransport(new URL(settings.url), {
      fetch: network.fetch,
      requestInit: { headers },
      reconnectionOptions: {
        initialReconnectionDelay: 1000, maxReconnectionDelay: 30000, reconnectionDelayGrowFactor: 1.5, maxRetries: 0
      }
    })
    const client = new Client({ name: "request-proxy", version: "0.1.0" })
    try {
      await client.connect(transport, { signal })
      return await client.listTools({}, { signal })
    } finally {
      try {
        if (transport.sessionId) await transport.terminateSession()
      } finally {
        await client.close()
      }
    }
  } finally {
    await network.close()
  }
}
