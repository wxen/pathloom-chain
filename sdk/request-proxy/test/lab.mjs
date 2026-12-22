import { execFileSync } from "node:child_process"
import { once } from "node:events"
import { mkdtemp, readFile, rm } from "node:fs/promises"
import { createServer } from "node:https"
import { createConnection } from "node:net"
import { tmpdir } from "node:os"
import { join } from "node:path"

const hostname = "127.0.0.1"

async function certificate(folder, name, hosts) {
  const key = join(folder, name + ".key")
  const cert = join(folder, name + ".crt")
  execFileSync("openssl", [
    "req", "-new", "-x509", "-batch", "-nodes", "-days", "1", "-newkey", "ec",
    "-pkeyopt", "ec_paramgen_curve:prime256v1", "-subj", "/CN=" + name,
    "-addext", "subjectAltName=" + hosts,
    "-keyout", key, "-out", cert
  ], { stdio: "ignore" })
  return { key: await readFile(key, "utf8"), cert: await readFile(cert, "utf8") }
}

function json(reply, body, headers = {}) {
  reply.writeHead(200, { "content-type": "application/json; charset=utf-8", ...headers })
  reply.end(JSON.stringify(body))
}

function respondMcp(request, reply, body) {
  if (request.method === "GET") return reply.writeHead(405).end()
  if (request.method === "DELETE") return reply.writeHead(204).end()
  const message = JSON.parse(body)
  const response = { jsonrpc: "2.0", id: message.id }
  if (message.method === "initialize") {
    return json(reply, {
      ...response, result: {
        protocolVersion: message.params.protocolVersion,
        capabilities: { tools: {} },
        serverInfo: { name: "loopback", version: "1.0.0" }
      }
    }, { "Mcp-Session-Id": "local-session" })
  }
  if (message.method === "notifications/initialized") return reply.writeHead(202).end()
  if (message.method === "tools/list") {
    const answer = { ...response, result: { tools: [{ name: "clock", inputSchema: { type: "object" } }] } }
    reply.writeHead(200, { "content-type": "text/event-stream" })
    return reply.end("event: message\ndata: " + JSON.stringify(answer) + "\n\n")
  }
  return reply.writeHead(400).end()
}

export async function lab(test) {
  const folder = await mkdtemp(join(tmpdir(), "request-proxy-tls-"))
  const sockets = new Set()
  const servers = []
  const requests = []
  const tunnels = []
  const fixture = { folder, requests, tunnels, status: 200 }
  test.after(async () => {
    for (const connection of sockets) connection.destroy()
    await Promise.all(servers.map(server => new Promise(resolve => server.close(resolve))))
    await rm(folder, { recursive: true, force: true })
  })
  function track(connection) {
    sockets.add(connection)
    connection.on("close", () => sockets.delete(connection))
    connection.on("error", () => {})
    return connection
  }
  async function serve(server) {
    servers.push(server)
    server.on("connection", track)
    server.listen(0, hostname)
    await once(server, "listening")
    return server.address().port
  }
  const inner = await certificate(folder, "service.test", "DNS:service.test,DNS:localhost")
  const outer = await certificate(folder, "localhost", "DNS:localhost")
  const service = createServer(inner, async (request, reply) => {
    const incoming = []
    for await (const packet of request) incoming.push(packet)
    const body = Buffer.concat(incoming).toString()
    requests.push({
      path: request.url, body, method: request.method, headers: request.headers,
      secure: request.socket.encrypted, version: request.socket.getProtocol()
    })
    switch (request.url) {
      case "/mcp":
        return respondMcp(request, reply, body)
      case "/redirect":
        return reply.writeHead(307, { location: "https://untrusted.test/path" }).end()
      case "/relative":
        return reply.writeHead(302, { location: "/other" }).end()
      case "/forbidden":
        return reply.writeHead(401).end("sensitive origin content")
      case "/bad":
        return reply.writeHead(200, { "content-type": "application/json" }).end("sensitive origin content")
      case "/wait":
        return
      case "/slowbody":
        reply.writeHead(200, { "content-type": "application/json" })
        return reply.write("{")
      case "/big":
        return reply.writeHead(200, { "content-type": "application/json" }).end("a".repeat(8_388_609))
      case "/bigevent":
        return reply.writeHead(200, { "content-type": "text/event-stream" }).end("data:" + "a".repeat(1_048_578))
      case "/sse":
      case "/pending": {
        reply.writeHead(200, { "content-type": "text/event-stream; charset=utf-8" })
        const data = Buffer.from(": ready\r\nid: 42\r\nevent: delta\r\ndata: 你好\r\ndata: 世界\r\n\r\n")
        const split = data.indexOf("你") + 1
        reply.write(data.subarray(0, split))
        setTimeout(() => {
          reply.write(data.subarray(split))
          if (request.url === "/sse") reply.end("data: [DONE]\n\n")
        }, 3)
        return
      }
      default:
        return json(reply, { ok: true, message: "你好" })
    }
  })
  const servicePort = await serve(service)
  const proxy = createServer(outer, (request, reply) => reply.writeHead(400).end())
  proxy.on("connect", (request, socket, head) => {
    track(socket)
    const valid = request.headers["proxy-authorization"] === "Basic " + Buffer.from("demo:sample_KEY-01").toString("base64")
    tunnels.push({
      target: request.url, host: request.headers.host, valid, keys: Object.keys(request.headers),
      encrypted: request.socket.encrypted, protocol: request.httpVersion,
      proxyAuthorizationCount: request.headersDistinct["proxy-authorization"]?.length
    })
    const expected = ["service.test:443", "localhost:" + servicePort].includes(request.url)
    const status = !expected ? 403 : valid ? fixture.status : 407
    if (status !== 200) {
      socket.end("HTTP/1.1 " + status + " Refused\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
      return
    }
    const origin = track(createConnection({ host: hostname, port: servicePort }))
    socket.on("close", () => origin.destroy())
    origin.on("close", () => socket.destroy())
    origin.once("connect", () => {
      socket.write("HTTP/1.1 200 Connection Established\r\n\r\n")
      if (head.length) origin.write(head)
      socket.pipe(origin)
      origin.pipe(socket)
    })
  })
  const port = await serve(proxy)
  fixture.options = {
    url: "https://service.test/endpoint",
    proxy: "https://demo:sample_KEY-01@localhost:" + port,
    originCA: inner.cert,
    proxyCA: outer.cert
  }
  fixture.local = "https://localhost:" + servicePort + "/endpoint"
  return fixture
}
