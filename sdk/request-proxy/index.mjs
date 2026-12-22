import { constants, lstat, open } from "node:fs/promises"
import { dirname, resolve } from "node:path"
import { Agent, Pool, ProxyAgent } from "undici"
import { EventSourceParserStream } from "eventsource-parser/stream"

const options = new Set(["url", "proxy", "proxyEnv", "proxyFile", "timeoutMs", "proxyCA", "originCA"])
const messages = {
  CONFIG: ["Invalid proxy client settings.", "代理客户端配置无效。"],
  CREDENTIAL: ["Missing, invalid or unprotected proxy credential.", "代理凭据缺失、无效或未妥善保护。"],
  TARGET: ["Only the configured HTTPS origin is allowed.", "只允许已配置的 HTTPS 来源。"],
  REQUEST: ["Invalid request or disallowed transport override.", "请求无效或尝试覆盖传输设置。"],
  PROXY: ["Proxy denied or failed the tunnel request.", "代理拒绝连接或无法建立隧道。"],
  TLS: ["TLS verification failed.", "TLS 验证失败。"],
  NETWORK: ["Network request failed.", "网络请求失败。"],
  TIMEOUT: ["Request deadline reached.", "请求超时。"],
  ABORTED: ["Request cancelled.", "请求已取消。"],
  CLOSED: ["Client closed.", "客户端已关闭。"],
  REDIRECT: ["Redirect refused. Configure the final endpoint.", "未跟随跳转，请配置最终地址。"],
  HTTP: ["Origin returned an unsuccessful response.", "目标服务返回错误。"],
  FORMAT: ["Unexpected response format.", "响应格式异常。"],
  LIMIT: ["Response or event exceeds the configured limit.", "响应或事件超过大小限制。"]
}

export class ProxyClientError extends Error {
  constructor(code, status) {
    const safeCode = Object.hasOwn(messages, code) ? code : "NETWORK"
    super(messages[safeCode][0])
    this.name = "ProxyClientError"
    this.code = safeCode
    if (Number.isInteger(status) && status >= 100 && status <= 599) this.status = status
  }

  describe(locale = "en") {
    return messages[this.code][locale.toLowerCase().startsWith("zh") ? 1 : 0]
  }
}

function ensure(condition, code) {
  if (!condition) throw new ProxyClientError(code)
}

function httpsURL(input, base) {
  try {
    ensure(typeof input === "string" || input instanceof URL, "TARGET")
    const url = new URL(input, base)
    ensure(url.protocol === "https:" && !url.username && !url.password && !url.hash, "TARGET")
    if (base) ensure(url.origin === base.origin, "TARGET")
    return url
  } catch {
    throw new ProxyClientError("TARGET")
  }
}

async function readCredential(path) {
  ensure(typeof path === "string" && path.length > 0 && typeof process.getuid === "function", "CREDENTIAL")
  const location = resolve(path)
  const folder = await lstat(dirname(location))
  ensure(folder.isDirectory() && folder.uid === process.getuid() && !(folder.mode & 0o077), "CREDENTIAL")
  const handle = await open(location, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK)
  try {
    const info = await handle.stat()
    ensure(info.isFile() && info.nlink === 1 && info.uid === process.getuid(), "CREDENTIAL")
    ensure([0o400, 0o600].includes(info.mode & 0o7777) && info.size > 0 && info.size <= 1024, "CREDENTIAL")
    const data = Buffer.alloc(info.size + 1)
    try {
      const { bytesRead } = await handle.read(data)
      ensure(bytesRead === info.size, "CREDENTIAL")
      return data.toString("utf8", 0, bytesRead).replace(/\r?\n$/, "")
    } finally {
      data.fill(0)
    }
  } finally {
    await handle.close()
  }
}

async function getProxy(settings) {
  const sources = ["proxy", "proxyEnv", "proxyFile"].filter(name => Object.hasOwn(settings, name))
  ensure(sources.length <= 1, "CONFIG")
  if (!sources.length || (sources[0] === "proxy" && settings.proxy === "")) {
    ensure(settings.proxyCA === undefined, "CONFIG")
    return null
  }
  try {
    let value = settings.proxy
    if (sources[0] === "proxyEnv") {
      ensure(typeof settings.proxyEnv === "string" && /^PATHLOOM_[A-Z0-9_]{1,80}$/.test(settings.proxyEnv), "CREDENTIAL")
      value = process.env[settings.proxyEnv]
    } else if (sources[0] === "proxyFile") {
      value = await readCredential(settings.proxyFile)
    }
    ensure(typeof value === "string" && value.length <= 1024 && !/\s/.test(value), "CREDENTIAL")
    ensure(/^https:\/\/[A-Za-z0-9_-]+:[A-Za-z0-9_-]+@[a-zA-Z0-9.-]+(?::[1-9]\d{0,4})?\/?$/.test(value), "CREDENTIAL")
    const url = new URL(value)
    const encoded = Buffer.from(url.username + ":" + url.password).toString("base64")
    ensure(encoded.length <= 192, "CREDENTIAL")
    return { uri: url.origin, token: "Basic " + encoded }
  } catch {
    throw new ProxyClientError("CREDENTIAL")
  }
}

class ConnectPool extends Pool {
  async connect(params) {
    const result = await super.connect({ ...params, headers: { ...params.headers, host: params.path } })
    if (result.statusCode !== 200) {
      result.socket?.on("error", () => {}).destroy()
      throw new ProxyClientError("PROXY", result.statusCode)
    }
    return result
  }
}

function tlsSettings(ca) {
  ensure(ca === undefined || (typeof ca === "string" && ca.includes("-----BEGIN CERTIFICATE-----")), "CONFIG")
  return { ca, rejectUnauthorized: true, minVersion: "TLSv1.2", allowH2: false }
}

function makeDispatcher(proxy, settings) {
  const limits = { connections: 8, pipelining: 1, allowH2: false }
  const requestTls = tlsSettings(settings.originCA)
  if (!proxy) return new Agent({ ...limits, connect: requestTls })
  return new ProxyAgent({
    ...limits, ...proxy, requestTls, proxyTls: tlsSettings(settings.proxyCA), proxyTunnel: true,
    clientFactory: (url, poolOptions) => new ConnectPool(url, poolOptions)
  })
}

function failure(error, signal, stopped) {
  if (stopped.aborted) return new ProxyClientError("CLOSED")
  if (signal?.aborted) return new ProxyClientError(signal.reason?.name === "TimeoutError" ? "TIMEOUT" : "ABORTED")
  for (let current = error, depth = 0; current && depth < 5; current = current.cause, depth++) {
    if (current instanceof ProxyClientError) return new ProxyClientError(current.code, current.status)
    if (/^(?:ERR_TLS_|ERR_SSL_|CERT_|UNABLE_TO_|DEPTH_ZERO_|SELF_SIGNED_|UND_ERR_PRX_TLS)/.test(current.code)) {
      return new ProxyClientError("TLS")
    }
    if (/^UND_ERR_.+_TIMEOUT$/.test(current.code)) return new ProxyClientError("TIMEOUT")
    if (current.type === "max-buffer-size-exceeded") return new ProxyClientError("LIMIT")
    if (current.name === "TimeoutError") return new ProxyClientError("TIMEOUT")
    if (current.name === "AbortError") return new ProxyClientError("ABORTED")
    if (current instanceof SyntaxError) return new ProxyClientError("FORMAT")
  }
  return new ProxyClientError("NETWORK")
}

function prepare(base, input, init, timeoutMs, stopped, accept) {
  ensure(!stopped.aborted, "CLOSED")
  ensure(!init || !["dispatcher", "agent", "proxy"].some(key => key in init), "REQUEST")
  const prior = input instanceof Request
  const target = httpsURL(prior ? input.url : input, base)
  try {
    const request = new Request(prior ? input : target, init)
    for (const header of request.headers.keys()) {
      ensure(header !== "host" && !header.startsWith("proxy-"), "REQUEST")
    }
    if (accept) request.headers.set("accept", accept)
    const signal = AbortSignal.any([request.signal, stopped, AbortSignal.timeout(timeoutMs)])
    return { request, signal }
  } catch {
    throw new ProxyClientError("REQUEST")
  }
}

async function refuse(response, code) {
  await response.body?.cancel().catch(() => {})
  throw new ProxyClientError(code, response.status)
}

export async function createProxyClient(config) {
  ensure(config && typeof config === "object" && Object.keys(config).every(name => options.has(name)), "CONFIG")
  const settings = { ...config }
  const base = httpsURL(settings.url)
  const timeoutMs = settings.timeoutMs ?? 120_000
  ensure(Number.isSafeInteger(timeoutMs) && timeoutMs > 0 && timeoutMs <= 86_400_000, "CONFIG")
  const proxy = await getProxy(settings)
  const dispatcher = makeDispatcher(proxy, settings)
  const stop = new AbortController()
  let closing

  async function requestToOrigin(input, init, accept) {
    const { request, signal } = prepare(base, input, init, timeoutMs, stop.signal, accept)
    try {
      const response = await fetch(request, { dispatcher, signal, redirect: "manual" })
      if ([301, 302, 303, 307, 308].includes(response.status)) await refuse(response, "REDIRECT")
      if (accept && !response.ok) await refuse(response, "HTTP")
      return { response, signal }
    } catch (error) {
      throw failure(error, signal, stop.signal)
    }
  }

  async function scopedFetch(input = base, init) {
    return (await requestToOrigin(input, init)).response
  }

  async function json(init) {
    const { response, signal } = await requestToOrigin(base, init, "application/json")
    if (!response.body || !/^application\/(?:[\w.+-]+\+)?json(?:;|$)/i.test(response.headers.get("content-type"))) {
      await refuse(response, "FORMAT")
    }
    try {
      let size = 0
      const chunks = []
      for await (const chunk of response.body) {
        size += chunk.length
        ensure(size <= 8 * 1024 * 1024, "LIMIT")
        chunks.push(chunk)
      }
      return JSON.parse(Buffer.concat(chunks, size).toString("utf8"))
    } catch (error) {
      throw failure(error, signal, stop.signal)
    }
  }

  async function* events(init) {
    const { response, signal } = await requestToOrigin(base, init, "text/event-stream")
    if (!response.body || !/^text\/event-stream(?:;|$)/i.test(response.headers.get("content-type"))) {
      await refuse(response, "FORMAT")
    }
    try {
      yield* response.body
        .pipeThrough(new TextDecoderStream())
        .pipeThrough(new EventSourceParserStream({ maxBufferSize: 1_048_576 }))
    } catch (error) {
      throw failure(error, signal, stop.signal)
    }
  }

  async function close() {
    if (!closing) {
      stop.abort()
      closing = dispatcher.destroy()
    }
    await closing
  }

  return Object.freeze({ fetch: scopedFetch, json, events, close, [Symbol.asyncDispose]: close })
}
