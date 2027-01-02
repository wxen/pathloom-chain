# Go SDK

[Node.js and TypeScript](sdk/README.md) · [网关中文说明](GATEWAY.zh-CN.md)

The Go library is `github.com/wxen/pathloom-chain/ipv4`. Import it directly in this checkout or extract the separate Go SDK archive into a local directory. Its standalone module needs Go 1.26+ and no external packages. For a local integration, add the following entries to your own development module using the actual extracted directory.

```go
require github.com/wxen/pathloom-chain/ipv4 v0.1.0
replace github.com/wxen/pathloom-chain/ipv4 => ../pathloom-ipv4-v0.1.0-go-sdk
```

The example test in the Go SDK uses ephemeral public keys. Run `go test ./...` from the extracted SDK to exercise it offline. No method starts a server or configures an interface.

```go
package enrollment

import (
    "net/netip"
    "time"

    "github.com/wxen/pathloom-chain/ipv4"
)

// Enroll operates on a caller-owned registry snapshot. Serialize concurrent
// writers and persist next atomically before handing the grant to the device.
func Enroll(stored, publicFile []byte) (next []byte, grant ipv4.Grant, err error) {
    r, err := ipv4.Open(stored)
    if err != nil { return nil, grant, err }
    pub, err := ipv4.KeyFile(publicFile)
    if err != nil { return nil, grant, err }
    if err = r.Issue("laptop", pub, ipv4.Shared, netip.Addr{}); err != nil {
        return nil, grant, err
    }
    next, err = r.Encode()
    if err != nil { return nil, grant, err }
    grant, err = r.Grant("laptop")
    return next, grant, err
}

func OpenWindow(r *ipv4.Registry, now time.Time) error {
    service := ipv4.Service{
        Name: "web", Device: "laptop", Protocol: "tcp", Listen: 18443, Port: 443,
        Sources: []netip.Prefix{netip.MustParsePrefix("198.51.100.7/32")},
    }
    if err := r.Approve(service); err != nil { return err }
    return r.Publish("web", time.Hour, now)
}
```

| API | Contract |
| --- | --- |
| `ParseConfig`, `New`, `Open`, `Encode` | Create an inventory or restore and validate its bounded JSON. Keep one writer per registry. Use the CLI for built-in file permissions and locking |
| `Issue`, `SetState` | Supply the device public key and an explicit exit mode. Use `Active`, `Paused` or terminal `Revoked` |
| `Approve`, `Publish`, `Unpublish`, `Forget` | Register a closed tuple, open a bounded window, close it or delete the approval. A publication references a device ID and has no arbitrary backend address |
| `Status(now)`, `Gateway(now)` | Inspect planned state or generate public gateway files at a trusted time. The gateway bundle must be applied separately |
| `Grant(id)`, `ParseGrant` | Deliver and parse a single-device enrollment. Verify the gateway public key independently |
| `Grant.Profile(key, true, keepalive)` | On the device only. A true second argument consents to IPv4 default routing. The returned bytes contain the device's private key |
| `Registry.GatewayProfile(key)` | On the gateway only. The returned bytes contain the gateway key. Prefer the reviewed `gateway-profile` CLI workflow for actual deployment |

Protect secret buffers, clear them when done and avoid logging them. Runtime libraries and operating systems can hold additional copies. The library does not promise complete memory erasure. Status timestamps are Unix seconds. Treat user-facing authorization as a separate application responsibility. Never offer these APIs directly to untrusted network callers.

## 中文接入

解压 Go SDK 后在本机项目的 `go.mod` 中按上例配置路径。运行 `go test ./...` 可离线验证。首次初始化用 `ParseConfig` 和 `New`，以后用 `Open` 恢复。签发只接收设备公钥。调用方应串行修改、检查错误并原子保存 `Encode` 返回的状态，保存成功后才交付单台设备的 `Grant`。需要现成的文件权限检查和写入锁时可直接使用 CLI。

`Approve` 只登记审批，`Publish` 必须指定受控时长。暂停会关闭已发布服务，恢复不会重新开放，撤销不可逆。使用可信时钟生成 `Gateway(now)` 并审核后单独应用。设备侧的 `Profile` 和网关侧的 `GatewayProfile` 都会返回含私钥的字节，必须留在各自设备，不写日志。示例来源网段仅适用于 `example` 环境。应用层仍须自行做授权，不可直接把这些管理能力暴露给外部调用者。
