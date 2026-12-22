import { fileURLToPath } from "node:url"
import { createProxyClient, ProxyClientError } from "../index.mjs"

const selected = process.argv[2]
const allowed = /^[a-z][a-z0-9-]{0,47}$/

async function probe() {
  if (process.argv.length !== 3 || !allowed.test(selected)) throw new ProxyClientError("CONFIG")
  const proxyFile = fileURLToPath(new URL("../credentials/" + selected + ".proxy", import.meta.url))
  const network = await createProxyClient({ url: "https://docs.python.org/3/", proxyFile, timeoutMs: 30_000 })
  const start = performance.now()
  try {
    const response = await network.fetch()
    const elapsed = Math.round(performance.now() - start)
    await response.body?.cancel()
    if (!response.ok) throw new ProxyClientError("HTTP", response.status)
    return { profile: selected, status: response.status, timeToHeadersMs: elapsed }
  } finally {
    await network.close()
  }
}

try {
  console.log(JSON.stringify(await probe()))
} catch (error) {
  const safe = error instanceof ProxyClientError ? error : new ProxyClientError("NETWORK")
  console.error(JSON.stringify({ code: safe.code, status: safe.status }))
  process.exitCode = 1
}
