import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { chmod, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { IPv4Admin, writeProfile } from '../sdk/index.mjs'

const binary = process.platform === 'win32' ? 'pathloom-ipv4.exe' : 'pathloom-ipv4'
const executable = fileURLToPath(new URL('../bin/' + binary, import.meta.url))
function pair() {
  const jwk = generateKeyPairSync('x25519').privateKey.export({ format: 'jwk' })
  return [jwk.d, jwk.x].map(k => Buffer.from(k, 'base64url').toString('base64'))
}

test('offline SDK lifecycle and local profile', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'pathloom-sdk-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  await chmod(dir, 0o700)
  const state = join(dir, 'state')
  const config = join(dir, 'gateway.json')
  const device = join(dir, 'phone.pub')
  const grantFile = join(dir, 'phone.grant.json')
  const privateKeyFile = join(dir, 'phone.key')
  const outputFile = join(dir, 'phone.conf')
  const [, publicKey] = pair()
  const [secret, pub] = pair()
  await writeFile(config, JSON.stringify({
    schema: 1, environment: 'example', publicKey, endpoint: '192.0.2.10:51820',
    subnet: '10.71.0.0/24', capacity: 8, wan: 'eth0', sharedIPv4: '192.0.2.10'
  }))
  await writeFile(device, pub)
  await writeFile(privateKeyFile, secret, { mode: 0o600 })
  const api = new IPv4Admin({ executable, state })
  assert.equal((await api.init(config)).revision, 1)
  assert.equal((await api.issue({ id: 'phone', publicKeyFile: device, mode: 'shared' })).capacity.active, 1)
  await api.approve({ name: 'web', device: 'phone', protocol: 'tcp', listen: 18443, port: 443, sources: ['198.51.100.7/32'] })
  assert.equal((await api.publish('web', 60)).services[0].status, 'published')
  await api.gateway(join(dir, 'review'))
  await api.exportGrant('phone', grantFile)
  await writeProfile({ executable, privateKeyFile, outputFile, grantFile, allowDefaultIPv4: true })
  assert.ok((await readFile(outputFile, 'utf8')).includes(secret))
  assert.ok(!(await readFile(join(state, 'ipv4.registry.json'), 'utf8')).includes(secret))
  await api.unpublish('web')
  await api.forget('web')
  await api.pause('phone')
  await api.resume('phone')
  await api.revoke('phone')
  assert.equal((await api.status()).capacity.revoked, 1)
  await assert.rejects(api.resume('phone'), err => !err.message.includes(dir))
  await assert.rejects(api.revoke('sensitive;false'), err => !err.message.includes('sensitive'))
})

test('binding rejects ambiguous inputs before running a process', () => {
  assert.throws(() => new IPv4Admin({ executable: 'bin/relative', state: '.' }), TypeError)
  const api = new IPv4Admin({ executable, state: executable })
  assert.throws(() => api.publish('web', 86401), RangeError)
  assert.throws(() => api.issue({ mode: 'dedicated' }), TypeError)
  assert.throws(() => api.approve({ sources: [] }), TypeError)
  assert.throws(() => writeProfile({ allowDefaultIPv4: false }), TypeError)
})
