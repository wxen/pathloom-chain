import assert from "node:assert/strict"
import { test } from "node:test"
import { sendJSON, streamEvents } from "../examples/api.mjs"
import { listTools } from "../examples/mcp.mjs"
import { lab } from "./lab.mjs"

test("the shipped API and MCP adapters work together through separate clients", async context => {
  const fixture = await lab(context)
  const payload = { prompt: "代理客户端测试", stream: false }
  const answer = await sendJSON(fixture.options, "key-json", payload)
  assert.equal(answer.message, "你好")
  const settings = { ...fixture.options, url: "https://service.test/sse" }
  const events = await Array.fromAsync(streamEvents(settings, "key-sse", { ...payload, stream: true }))
  assert.equal(events.length, 1)
  assert.equal(events[0].data, "你好\n世界")
  const mcp = await listTools({ ...settings, url: "https://service.test/mcp" }, "key-mcp")
  assert.equal(mcp.tools[0].name, "clock")
  assert.equal(fixture.requests[0].headers.authorization, "Bearer key-json")
  assert.equal(fixture.requests[1].headers.authorization, "Bearer key-sse")
  assert.ok(fixture.requests.slice(2).every(request => request.headers.authorization === "Bearer key-mcp"))
  assert.ok(fixture.requests.every(request => !request.headers["proxy-authorization"]))
  assert.ok(fixture.tunnels.every(tunnel => tunnel.valid && !tunnel.keys.includes("authorization")))
  assert.equal(fixture.requests.at(-1).method, "DELETE")
})

test("a missing API key cannot turn into a request containing 'undefined'", async context => {
  const fixture = await lab(context)
  await assert.rejects(sendJSON(fixture.options, undefined, {}), TypeError)
  await assert.rejects(listTools(fixture.options, "bad\nvalue"), TypeError)
  assert.equal(fixture.tunnels.length, 0)
})
