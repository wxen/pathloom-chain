export type Mode = 'shared' | 'dedicated'
export type Issue = { id: string; publicKeyFile: string } & (
  | { mode: 'shared'; dedicatedIPv4?: never }
  | { mode: 'dedicated'; dedicatedIPv4: string }
)
export interface Service {
  name: string
  device: string
  protocol: 'tcp' | 'udp'
  listen: number
  port: number
  sources: readonly string[]
}
export interface Status {
  schema: 1
  revision: number
  environment: 'assigned' | 'example'
  gateway: 'not-checked'
  capacity: {
    limit: number
    active: number
    paused: number
    revoked: number
    available: number
    dedicatedFree: number
    addressesRemaining: number
  }
  devices: {
    id: string
    state: 'active' | 'paused' | 'revoked'
    tunnel: string
    mode: Mode
    exit: string
  }[]
  services: (Service & {
    status: 'closed' | 'published' | 'expired' | 'pending'
    from?: number
    until?: number
  })[]
}
export declare class IPv4Admin {
  constructor(options: { executable: string; state: string })
  init(configFile: string): Promise<Status>
  status(): Promise<Status>
  issue(device: Issue): Promise<Status>
  pause(id: string): Promise<Status>
  resume(id: string): Promise<Status>
  revoke(id: string): Promise<Status>
  approve(service: Service): Promise<Status>
  publish(name: string, seconds: number): Promise<Status>
  unpublish(name: string): Promise<Status>
  forget(name: string): Promise<Status>
  exportGrant(id: string, file: string): Promise<void>
  gateway(directory: string): Promise<void>
}
export declare function writeProfile(options: {
  executable: string
  grantFile: string
  privateKeyFile: string
  outputFile: string
  allowDefaultIPv4: true
  keepalive?: boolean
}): Promise<void>
