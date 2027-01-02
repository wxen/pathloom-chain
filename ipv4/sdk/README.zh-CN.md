# @pathloom/ipv4 0.1.0

[English](README.md) · [许可](LICENSE)

需要 Node.js 22.14 或更新版本，以及同版本的本机 `pathloom-ipv4` 可执行文件。此 ESM 包含 TypeScript 类型声明，没有其他 npm 运行依赖。请先核验本地归档。

```sh
npm install --offline --ignore-scripts --no-audit --no-fund ./pathloom-ipv4-v0.1.0-node-sdk.tgz
```

传入可信的绝对路径。状态和输出文件应在本人持有的私有目录中。SDK 使用参数数组直接运行 CLI，不经过 shell。所有校验与 Go 库一致。

```js
import { IPv4Admin } from '@pathloom/ipv4'

const admin = new IPv4Admin({
  executable: '/usr/local/bin/pathloom-ipv4',
  state: '/private/work/state'
})
// 首次初始化使用 await admin.init('/private/work/gateway.json')。
const before = await admin.status()
if (before.capacity.available > 0) {
  await admin.issue({ id: 'laptop', publicKeyFile: '/private/work/laptop.pub', mode: 'shared' })
  await admin.exportGrant('laptop', '/private/work/laptop.grant.json')
  await admin.gateway('/private/work/review')
}
```

专用出口同时指定 `mode: 'dedicated'` 和供应商已分配的 `dedicatedIPv4`。每次变更都应由管理员单独审核并应用，包括暂停和撤销。状态中的 `not-checked` 表示没有现场连接证据。

```js
await admin.approve({
  device: 'laptop', name: 'web', protocol: 'tcp', listen: 18443, port: 443,
  sources: ['198.51.100.7/32']
})
await admin.publish('web', 3600)
await admin.gateway('/private/work/review-window')
```

示例为 TEST-NET 文档地址，仅用于演练环境。实际配置请指定已批准的真实来源。时长为 1 至 86400 整秒。使用 `unpublish(name)` 关闭时段，使用 `forget(name)` 删除审批。设备接口为 `pause(id)`、`resume(id)` 和不可逆的 `revoke(id)`。应串行写入，出错时先查看状态再决定是否重试。

以下代码仅在设备端运行。先通过独立渠道核验网关身份。新文件请求 IPv4 默认路由，在官方 WireGuard 客户端激活之前不会更改网络。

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

JavaScript 不接收私钥正文。此 SDK 不应用防火墙或接口配置。不要把它直接暴露为未经鉴权的网络 API。原生客户端可参考 [WireGuard 官方嵌入指南](https://www.wireguard.com/embedding/)。
