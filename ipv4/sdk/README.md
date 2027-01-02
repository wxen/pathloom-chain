# @pathloom/ipv4 0.1.0

[简体中文](README.zh-CN.md) · [License](LICENSE)

Use Node.js 22.14+ with the matching local `pathloom-ipv4` executable. This ESM package includes TypeScript declarations and no npm runtime dependencies. Install from the verified local archive.

```sh
npm install --offline --ignore-scripts --no-audit --no-fund ./pathloom-ipv4-v0.1.0-node-sdk.tgz
```

Pass trusted absolute paths. Keep the state and output paths in directories you own with private permissions. The binding uses an argument array and never starts a shell. The CLI performs the same validation as the Go library.

```js
import { IPv4Admin } from '@pathloom/ipv4'

const admin = new IPv4Admin({
  executable: '/usr/local/bin/pathloom-ipv4',
  state: '/private/work/state'
})
// Initialize once with await admin.init('/private/work/gateway.json').
const before = await admin.status()
if (before.capacity.available > 0) {
  await admin.issue({ id: 'laptop', publicKeyFile: '/private/work/laptop.pub', mode: 'shared' })
  await admin.exportGrant('laptop', '/private/work/laptop.grant.json')
  await admin.gateway('/private/work/review')
}
```

Select `mode: 'dedicated'` and `dedicatedIPv4` together for an extra provider-assigned exit. The operator must separately review and apply each revision, including pauses and revocations. A status of `not-checked` describes the absence of live observations.

```js
await admin.approve({
  device: 'laptop', name: 'web', protocol: 'tcp', listen: 18443, port: 443,
  sources: ['198.51.100.7/32']
})
await admin.publish('web', 3600)
await admin.gateway('/private/work/review-window')
```

The example source is TEST-NET for an example registry. Use your actual approved source for assigned mode. Durations are integer seconds from 1 to 86400. Call `unpublish(name)` to close a window or `forget(name)` to delete the approval. Use `pause(id)`, `resume(id)` and terminal `revoke(id)` for devices. Serialize mutations. Review state after errors before retrying.

On the device alone, generate a private profile. Verify the gateway identity through another trusted channel. The generated file requests the IPv4 default route. It does not change the local network until activated in WireGuard.

```js
import { writeProfile } from '@pathloom/ipv4'

await writeProfile({
  executable: '/usr/local/bin/pathloom-ipv4',
  grantFile: '/private/device/laptop.grant.json',
  privateKeyFile: '/private/device/laptop.key',
  outputFile: '/private/device/laptop.conf',
  allowDefaultIPv4: true,
  keepalive: true
})
```

No key bytes are passed to JavaScript. The binding never applies host firewall or interface changes. Do not expose it as an unauthenticated network API. Native app integrations can use [WireGuard's official embedding options](https://www.wireguard.com/embedding/).
