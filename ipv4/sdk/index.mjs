// Thin binding to the same local registry and validation rules as the Go SDK.
// Deliberately no shell, remote listener, password or private-key argument.
import { execFile } from 'node:child_process'
import { isAbsolute } from 'node:path'
import { promisify } from 'node:util'

const execute = promisify(execFile)
const path = value => {
  if (typeof value !== 'string' || !isAbsolute(value) || value.includes('\0')) {
    throw new TypeError('A trusted absolute local path is required.')
  }
  return value
}
const field = value => {
  if (typeof value !== 'string' || !value || /[\s\0]/u.test(value)) {
    throw new TypeError('Invalid field value.')
  }
  return value
}
const port = value => {
  if (!Number.isInteger(value) || value < 1 || value > 65535) {
    throw new RangeError('Expected an integer port from 1 through 65535.')
  }
  return String(value)
}

async function invoke(executable, args, status = true) {
  try {
    const { stdout } = await execute(executable, args, {
      shell: false, windowsHide: true, timeout: 30_000, maxBuffer: 4 * 1024 * 1024,
      env: process.platform === 'win32' ? { SystemRoot: process.env.SystemRoot } : {}
    })
    if (!status && stdout === '') return
    const value = JSON.parse(stdout)
    if (status && value.schema === 1 && value.gateway === 'not-checked') return value
  } catch {
    // Native errors can include argv, local paths and captured streams.
    throw new Error('Pathloom IPv4 command failed. Review the local state and inputs.')
  }
  throw new Error('Unexpected Pathloom IPv4 CLI output.')
}

export class IPv4Admin {
  #executable
  #state

  constructor({ executable, state }) {
    this.#executable = path(executable)
    this.#state = path(state)
  }

  #run(command, args = [], status = true) {
    return invoke(this.#executable, [command, '-state', this.#state, ...args], status)
  }

  init(configFile) { return this.#run('init', ['-config', path(configFile)]) }
  status() { return this.#run('status') }
  issue({ id, publicKeyFile, mode, dedicatedIPv4 }) {
    if (!['shared', 'dedicated'].includes(mode) || (mode === 'dedicated') !== (dedicatedIPv4 !== undefined)) {
      throw new TypeError('Only dedicated devices select an assigned public IPv4 address.')
    }
    const ip = mode === 'dedicated' ? ['-ip', field(dedicatedIPv4)] : []
    return this.#run('issue', ['-id', field(id), '-public', path(publicKeyFile), '-mode', mode, ...ip])
  }
  pause(id) { return this.#run('pause', ['-id', field(id)]) }
  resume(id) { return this.#run('resume', ['-id', field(id)]) }
  revoke(id) { return this.#run('revoke', ['-id', field(id)]) }
  approve({ name, device, protocol, listen, port: destination, sources }) {
    if (!Array.isArray(sources) || !sources.length || sources.length > 16 ||
        !sources.every(s => typeof s === 'string' && !s.includes(','))) {
      throw new TypeError('Provide one to sixteen explicit source prefixes.')
    }
    return this.#run('approve', [
      '-id', field(device), '-name', field(name), '-proto', field(protocol),
      '-listen', port(listen), '-port', port(destination), '-source', sources.map(field).join(',')
    ])
  }
  publish(name, seconds) {
    if (!Number.isInteger(seconds) || seconds < 1 || seconds > 86400) {
      throw new RangeError('Use a duration of 1 through 86400 seconds.')
    }
    return this.#run('publish', ['-name', field(name), '-ttl', String(seconds) + 's'])
  }
  unpublish(name) { return this.#run('unpublish', ['-name', field(name)]) }
  forget(name) { return this.#run('forget', ['-name', field(name)]) }
  exportGrant(id, file) { return this.#run('export', ['-id', field(id), '-out', path(file)], false) }
  gateway(directory) { return this.#run('gateway', ['-out', path(directory)], false) }
}

// Invoke on the device only. The CLI verifies the key pair before writing.
export function writeProfile({ executable, grantFile, privateKeyFile, outputFile, allowDefaultIPv4, keepalive = false }) {
  if (allowDefaultIPv4 !== true || typeof keepalive !== 'boolean') {
    throw new TypeError('Explicit IPv4 route consent and a boolean keepalive setting are required.')
  }
  return invoke(path(executable), [
    'profile', '-grant', path(grantFile), '-key', path(privateKeyFile),
    '-out', path(outputFile), '-allow-default-ipv4', ...(keepalive ? ['-keepalive'] : [])
  ], false)
}
