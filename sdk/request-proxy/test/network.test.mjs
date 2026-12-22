import assert from "node:assert/strict"
import { chmod, link, mkdir, symlink, writeFile } from "node:fs/promises"
import { join } from "node:path"
import { inspect } from "node:util"
import { test } from "node:test"
import { Client } from "@modelcontextprotocol/sdk/client/index.js"
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js"
import { getGlobalDispatcher } from "undici"
import { createProxyClient, ProxyClientError } from "../index.mjs"
import { lab } from "./lab.mjs"

async function clientFor(context, settings) {
  const client = await createProxyClient(settings)
  context.after(() => client.close())
  return client
}

function failed(code, status) {
  return error => {
    assert.ok(error instanceof ProxyClientError)
    assert.equal(error.code, code)
    assert.equal(error.status, status)
    assert.equal(error.cause, undefined)
    assert.doesNotMatch(inspect(error) + JSON.stringify(error), /sample_KEY|api-secret|query-secret|sensitive origin content|other-secret/)
    assert.match(error.describe("zh-CN"), /[\u4e00-\u9fff]/)
    return true
  }
}

test("only the HTTPS proxy receives CONNECT authorization and only the origin receives API credentials", async context => {
  const fixture = await lab(context)
  const original = getGlobalDispatcher()
  const client = await clientFor(context, fixture.options)
  assert.doesNotMatch(inspect(client) + JSON.stringify(client), /sample_KEY/)
  const response = await client.json({
    method: "POST",
    headers: { authorization: "Bearer api-secret", "content-type": "application/json" },
    body: JSON.stringify({ text: "测试" })
  })
  assert.deepEqual(response, { ok: true, message: "你好" })
  assert.equal(fixture.tunnels.length, 1)
  const tunnel = fixture.tunnels[0]
  assert.equal(tunnel.valid, true)
  assert.equal(tunnel.proxyAuthorizationCount, 1)
  assert.equal(tunnel.protocol, "1.1")
  assert.equal(tunnel.target, "service.test:443")
  assert.equal(tunnel.host, tunnel.target)
  assert.ok(tunnel.encrypted)
  assert.ok(!tunnel.keys.includes("authorization"))
  assert.ok(!tunnel.keys.includes("cookie"))
  const origin = fixture.requests[0]
  assert.ok(origin.secure)
  assert.match(origin.version, /^TLSv1\.[23]$/)
  assert.equal(origin.method, "POST")
  assert.equal(origin.headers.authorization, "Bearer api-secret")
  assert.equal(origin.headers["proxy-authorization"], undefined)
  assert.equal(origin.path, "/endpoint")
  assert.deepEqual(JSON.parse(origin.body), { text: "测试" })
  const second = await client.fetch(new Request("https://service.test/next"))
  assert.equal(second.status, 200)
  assert.ok((await second.json()).ok)
  assert.equal(fixture.requests.at(-1).path, "/next")
  assert.equal(getGlobalDispatcher(), original)
})

test("proxy errors have status, never retry directly, ignore ambient proxy variables", async context => {
  const fixture = await lab(context)
  context.mock.method(console, "warn", () => {})
  const old = {}
  for (const [name, value] of Object.entries({
    NO_PROXY: "*", no_proxy: "*", HTTPS_PROXY: "http://127.0.0.1:1", ALL_PROXY: "http://127.0.0.1:1"
  })) {
    old[name] = process.env[name]
    process.env[name] = value
  }
  context.after(() => {
    for (const [name, value] of Object.entries(old)) {
      if (value === undefined) delete process.env[name]
      else process.env[name] = value
    }
  })
  const settings = { ...fixture.options, url: fixture.local }
  const client = await clientFor(context, settings)
  for (const status of [403, 407, 429, 502, 503]) {
    fixture.status = status
    await assert.rejects(client.fetch(), failed("PROXY", status))
    assert.equal(fixture.requests.length, 0)
  }
  assert.equal(fixture.tunnels.length, 5)
  fixture.status = 200
  assert.ok((await client.json()).ok)
  assert.equal(fixture.tunnels.length, 6)
  assert.equal(fixture.requests.length, 1)
  const refused = await clientFor(context, { ...settings, proxy: settings.proxy.replace("sample_KEY-01", "other-secret") })
  await assert.rejects(refused.json(), failed("PROXY", 407))
  assert.equal(fixture.requests.length, 1)
  assert.equal(console.warn.mock.callCount(), 0)
})

test("both proxy and origin TLS verification are mandatory", async context => {
  const fixture = await lab(context)
  const badProxy = await clientFor(context, { ...fixture.options, proxyCA: fixture.options.originCA })
  await assert.rejects(badProxy.fetch(), failed("TLS"))
  assert.equal(fixture.tunnels.length, 0)
  const badOrigin = await clientFor(context, { ...fixture.options, originCA: fixture.options.proxyCA })
  await assert.rejects(badOrigin.fetch(), failed("TLS"))
  assert.equal(fixture.tunnels.length, 1)
  assert.equal(fixture.requests.length, 0)
})

test("direct mode must be an explicit settings choice and uses its own dispatcher", async context => {
  const fixture = await lab(context)
  for (const direct of [{}, { proxy: "" }]) {
    const client = await clientFor(context, { url: fixture.local, originCA: fixture.options.originCA, ...direct })
    assert.ok((await client.json()).ok)
  }
  assert.equal(fixture.tunnels.length, 0)
  assert.equal(fixture.requests.length, 2)
  await assert.rejects(createProxyClient({ url: fixture.local, proxy: undefined }), failed("CREDENTIAL"))
  await assert.rejects(createProxyClient({ url: fixture.local, proxyEnv: "PATHLOOM_TEST_MISSING_SETTING_0911" }), failed("CREDENTIAL"))
  await assert.rejects(createProxyClient({ url: fixture.local, prxoy: "" }), failed("CONFIG"))
})

test("credentials are single-source and strictly validated without echoing bad input", async () => {
  const url = "https://service.test/?api-key=query-secret"
  const good = "https://demo:sample_KEY-01@gateway.test:443"
  for (const proxy of [
    null, " ", "https://gateway.test:443", "http://demo:sample_KEY-01@x.test", good + "\n",
    good + "?extra=1", good + "#token", good + "/../", "socks5://u:p@x.test",
    "https://other-secret:abc@x.test:66666", "https://demo:bad%0a@gateway.test",
    "https://demo:bad@evil.test@gateway.test", "https://:sample_KEY-01@localhost"
  ]) await assert.rejects(createProxyClient({ url, proxy }), failed("CREDENTIAL"))
  await assert.rejects(createProxyClient({ url, proxy: good, proxyEnv: "PATHLOOM_PROXY" }), failed("CONFIG"))
  await assert.rejects(createProxyClient({ url, proxy: good, timeoutMs: -1 }), failed("CONFIG"))
  await assert.rejects(createProxyClient({ url: "http://service.test/", proxy: good }), failed("TARGET"))
  await assert.rejects(createProxyClient({ url: "https://api-secret@service.test/", proxy: good }), failed("TARGET"))
  await assert.rejects(createProxyClient({ url, proxyEnv: "PATH" }), failed("CREDENTIAL"))
  await assert.rejects(createProxyClient({ url, originCA: false }), failed("CONFIG"))
})

test("private single-line files and PATHLOOM_ environment references", async context => {
  const fixture = await lab(context)
  const { proxy, ...base } = fixture.options
  const folder = join(fixture.folder, "credentials")
  await mkdir(folder, { mode: 0o700 })
  const path = join(folder, "fixture.proxy")
  const file = { ...base, proxyFile: path }
  await assert.rejects(createProxyClient(file), failed("CREDENTIAL"))
  await writeFile(path, proxy + "\n", { mode: 0o600 })
  const loaded = await clientFor(context, file)
  assert.ok((await loaded.json()).ok)
  await chmod(path, 0o644)
  await assert.rejects(createProxyClient(file), failed("CREDENTIAL"))
  await chmod(path, 0o600)
  await chmod(folder, 0o755)
  await assert.rejects(createProxyClient(file), failed("CREDENTIAL"))
  await chmod(folder, 0o700)
  await writeFile(path, proxy + "\n" + proxy)
  await assert.rejects(createProxyClient(file), failed("CREDENTIAL"))
  await writeFile(path, proxy + "\r\n")
  const alias = join(folder, "alias")
  await symlink(path, alias)
  await assert.rejects(createProxyClient({ ...base, proxyFile: alias }), failed("CREDENTIAL"))
  await link(path, join(folder, "second"))
  await assert.rejects(createProxyClient(file), failed("CREDENTIAL"))
  process.env.PATHLOOM_TEST_EPHEMERAL_6391 = proxy
  try {
    const envClient = await clientFor(context, { ...base, proxyEnv: "PATHLOOM_TEST_EPHEMERAL_6391" })
    assert.ok((await envClient.json()).ok)
  } finally {
    delete process.env.PATHLOOM_TEST_EPHEMERAL_6391
  }
})

test("origin is bound, transport overrides and redirects are refused", async context => {
  const fixture = await lab(context)
  const client = await clientFor(context, fixture.options)
  for (const address of ["http://service.test", "https://elsewhere.test", "//elsewhere.test", "https://service.test:444"]) {
    await assert.rejects(client.fetch(address), failed("TARGET"))
  }
  for (const options of [
    { headers: { "Proxy-Authorization": "other-secret" } },
    { headers: { Host: "elsewhere.test" } },
    { dispatcher: {} }, { agent: {} }, { proxy: "" }
  ]) await assert.rejects(client.fetch("/private", options), failed("REQUEST"))
  assert.equal(fixture.tunnels.length, 0)
  await assert.rejects(client.fetch("/redirect", { redirect: "follow" }), failed("REDIRECT", 307))
  await assert.rejects(client.fetch("/relative"), failed("REDIRECT", 302))
  assert.deepEqual(fixture.requests.map(row => row.path), ["/redirect", "/relative"])
})

test("HTTP returned by origin stays distinct from proxy status and invalid JSON is redacted", async context => {
  const fixture = await lab(context)
  const forbidden = await clientFor(context, { ...fixture.options, url: "https://service.test/forbidden" })
  const response = await forbidden.fetch()
  assert.equal(response.status, 401)
  await response.body.cancel()
  await assert.rejects(forbidden.json(), failed("HTTP", 401))
  const invalid = await clientFor(context, { ...fixture.options, url: "https://service.test/bad" })
  await assert.rejects(invalid.json(), failed("FORMAT"))
  const oversized = await clientFor(context, { ...fixture.options, url: "https://service.test/big" })
  await assert.rejects(oversized.json(), failed("LIMIT"))
})

test("caller cancellation and total deadline cover response body", async context => {
  const fixture = await lab(context)
  const client = await clientFor(context, { ...fixture.options, timeoutMs: 300 })
  const controller = new AbortController()
  const pending = client.fetch("/wait", { signal: controller.signal })
  controller.abort(new Error("api-secret"))
  await assert.rejects(pending, failed("ABORTED"))
  await assert.rejects(client.fetch("/wait"), failed("TIMEOUT"))
  const body = await clientFor(context, { ...fixture.options, url: "https://service.test/slowbody", timeoutMs: 300 })
  await assert.rejects(body.json(), failed("TIMEOUT"))
  await client.close()
  await client.close()
  await assert.rejects(client.json(), failed("CLOSED"))
})

test("SSE supports chunked UTF-8, cancellation, bounded buffering and early return", async context => {
  const fixture = await lab(context)
  const sse = await clientFor(context, { ...fixture.options, url: "https://service.test/sse" })
  const result = await Array.fromAsync(sse.events())
  assert.equal(result[0].id, "42")
  assert.equal(result[0].event, "delta")
  assert.equal(result[0].data, "你好\n世界")
  assert.equal(result[1].data, "[DONE]")
  const big = await clientFor(context, { ...fixture.options, url: "https://service.test/bigevent" })
  await assert.rejects(Array.fromAsync(big.events()), failed("LIMIT"))
  const stream = await clientFor(context, { ...fixture.options, url: "https://service.test/pending" })
  const controller = new AbortController()
  const iterator = stream.events({ signal: controller.signal })
  assert.equal((await iterator.next()).value.id, "42")
  controller.abort()
  await assert.rejects(iterator.next(), failed("ABORTED"))
  for await (const item of stream.events()) {
    assert.equal(item.event, "delta")
    break
  }
  await stream.close()
})

test("official MCP SDK negotiates initialization, SSE tools/list and session deletion", async context => {
  const fixture = await lab(context)
  const url = new URL("https://service.test/mcp")
  const network = await clientFor(context, { ...fixture.options, url })
  const transport = new StreamableHTTPClientTransport(url, {
    fetch: network.fetch,
    requestInit: { headers: { authorization: "Bearer api-secret" } }
  })
  const client = new Client({ name: "request-proxy-loopback", version: "0.1.0" })
  try {
    await client.connect(transport)
    const { tools } = await client.listTools()
    assert.equal(tools[0].name, "clock")
    await transport.terminateSession()
    assert.ok(fixture.requests.length >= 4)
    assert.equal(fixture.requests.at(-1).method, "DELETE")
    for (const request of fixture.requests) {
      assert.equal(request.headers.authorization, "Bearer api-secret")
      assert.equal(request.headers["proxy-authorization"], undefined)
      assert.equal(request.path, "/mcp")
    }
    const list = fixture.requests.find(request => request.body.includes("tools/list"))
    assert.equal(list.headers["mcp-session-id"], "local-session")
    assert.equal(list.headers["mcp-protocol-version"], "2025-11-25")
    assert.match(list.headers.accept, /text\/event-stream/)
    assert.match(list.headers.accept, /application\/json/)
    assert.ok(fixture.tunnels.every(tunnel => tunnel.valid && tunnel.encrypted && !tunnel.keys.includes("authorization")))
  } finally {
    await client.close()
  }
})
