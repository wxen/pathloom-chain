import type { EventSourceMessage } from "eventsource-parser"

export type ProxyClientErrorCode =
  | "CONFIG" | "CREDENTIAL" | "TARGET" | "REQUEST" | "PROXY" | "TLS"
  | "NETWORK" | "TIMEOUT" | "ABORTED" | "CLOSED" | "REDIRECT" | "HTTP"
  | "FORMAT" | "LIMIT"

export class ProxyClientError extends Error {
  constructor(code: ProxyClientErrorCode, status?: number)
  readonly code: ProxyClientErrorCode
  readonly status?: number
  describe(locale?: string): string
}

export type ProxyClientOptions = {
  url: string | URL
  timeoutMs?: number
  proxyCA?: string
  originCA?: string
} & (
  | { proxy?: string, proxyFile?: never, proxyEnv?: never }
  | { proxyFile: string, proxy?: never, proxyEnv?: never }
  | { proxyEnv: string, proxy?: never, proxyFile?: never }
)

export interface ProxyClient {
  readonly fetch: (input?: string | URL | Request, init?: RequestInit) => Promise<Response>
  readonly json: <Value = unknown>(init?: RequestInit) => Promise<Value>
  readonly events: (init?: RequestInit) => AsyncGenerator<EventSourceMessage, void, unknown>
  readonly close: () => Promise<void>
  readonly [Symbol.asyncDispose]: () => Promise<void>
}

export function createProxyClient(config: ProxyClientOptions): Promise<ProxyClient>
