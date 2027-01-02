import { IPv4Admin, writeProfile, type Status } from '../sdk/index.mjs'
const admin = new IPv4Admin({ executable: '/private/tool', state: '/private/state' })
const state: Status = await admin.issue({ id: 'laptop', mode: 'shared', publicKeyFile: '/private/laptop.pub' })
await admin.approve({ device: state.devices[0].id, name: 'web', protocol: 'tcp', listen: 18443, port: 443, sources: ['198.51.100.7/32'] })
await writeProfile({ executable: '/private/tool', grantFile: '/private/grant.json', privateKeyFile: '/private/device.key', outputFile: '/private/vpn.conf', allowDefaultIPv4: true })
// @ts-expect-error A dedicated device must select an assigned address.
await admin.issue({ id: 'phone', mode: 'dedicated', publicKeyFile: '/private/phone.pub' })
