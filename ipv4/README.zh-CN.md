# Pathloom IPv4 0.1.0

[English](README.md) · [Linux 网关](GATEWAY.zh-CN.md) · [Go SDK](SDK.md) · [Node.js 与 TypeScript](sdk/README.zh-CN.md) · [许可](LICENSE)

使用自己的 Linux 网关提供固定 IPv4 出口。若需让指定来源访问自己的服务，可以限时发布单个 TCP 或 UDP 端口。CLI 只在本机登记设备并生成待审核文件，网络通信由 [WireGuard](https://www.wireguard.com/) 负责。只有单独执行 Linux 控制器才会应用网关配置。

| 选择 | 效果 | 前提 |
| --- | --- | --- |
| 共享出口 | 多台已登记设备使用同一个对外 IPv4 | 网关已有一个固定公网 IPv4 |
| 专用出口 | 某台设备单独使用一个额外的对外 IPv4 | 供应商已分配并路由额外地址 |
| 发布服务 | 把出口地址的一个 TCP 或 UDP 端口转到设备隧道地址上的指定端口 | 设备启用、明确来源、批准时段和单独应用 |

每台设备的隧道地址都是私网地址。专用出口不会把公网地址直接配置到设备网卡上。共享出口同样能发布自有服务。默认不开放应用端口。软件不提供新公网地址，也不提供开放代理。

## 安装与离线演练

选择与操作系统和处理器对应的压缩包。AMD64 指 x86-64，ARM64 包括 Apple 芯片。先通过可信渠道独立核对 SHA-256，再解压到私有目录。便携版未做发行者签名，不含 WireGuard 驱动。

Linux 和 macOS 可直接运行，也能将二进制复制到自己管理的空闲路径。

```sh
./bin/pathloom-ipv4 version
./bin/pathloom-ipv4 demo
```

Windows 的 PowerShell 可执行 `.\bin\pathloom-ipv4.exe demo`。演练只使用临时密钥和文档专用地址，不监听端口、不改网络、不要求管理员权限。加上 `-out review` 可在新目录中查看生成的文件。使用源码时，在本目录以 Go 1.26 或更新版本执行 `make build`。

Linux、Windows、macOS、iOS 和 Android 都使用 [WireGuard 官方客户端](https://www.wireguard.com/install/)。手机只需要该应用。首次连接前请保留独立控制通道，避免默认路由变化中断远程操作。

## 添加设备

1. 在设备本地用 WireGuard 新建独立密钥对。通过已验证的渠道只向管理员交付公钥。每台设备使用不同的配置。
2. 管理员按[网关指南](GATEWAY.zh-CN.md)初始化，登记公钥并应用已审核的版本，再把单台设备的授权文件交回设备。通过独立渠道核对网关公钥和端点。授权文件本身没有数字签名，需要保护。
3. 可在官方应用中手动填写，也可以在设备本地生成配置文件。先检查 IPv4 路由，再自行启用隧道。用自己的服务检查实际出口，并保留断开后返回原网络的方式。

使用命令行时，请先在设备上准备新目录。以下 POSIX 示例假定 `wg` 和 `pathloom-ipv4` 已在 PATH 中。不得覆盖已有密钥。

```sh
umask 077
mkdir -m 700 my-device && cd my-device
set -C
wg genkey > device.key
wg pubkey < device.key > device.pub
```

收到 `phone.grant.json` 后，在同一台设备执行下列命令。

```sh
pathloom-ipv4 profile -grant phone.grant.json -key device.key -out phone.conf -allow-default-ipv4
```

工具会核对公私钥。Unix 文件要求由当前用户持有，目录权限 0700、文件权限 0600，不接受硬链接。Windows 请选择自己持有的私有 NTFS 目录和文件，仅允许当前用户、SYSTEM 和本机管理员访问。文件系统不满足要求时，可直接使用官方应用。完整的 `.conf` 含私钥，不要将其上传到工单、在线转换工具或公开二维码。

| 官方应用字段 | 填写内容 |
| --- | --- |
| 本地私钥 | 设备原生生成，或使用登记时对应的私钥 |
| 本地地址 | 授权文件的 `tunnel` 后加 `/32` |
| 对端公钥 | `gatewayPublicKey` |
| 对端地址 | 含 UDP 端口的 `endpoint` |
| 允许的 IP | `allowedIPs`，固定为 `0.0.0.0/0` |
| 持续保活 | 如设备位于 NAT 后并需在空闲时接收已批准的访问，可选择 25 秒。命令行对应 `-keepalive` |

此配置请求 IPv4 默认路由。IPv6、DNS、更具体的路由、应用例外和系统策略仍需独立确认。该模块不强制指定 DNS，也不保证断线阻断，无法代替逐应用代理。详见 [WireGuard 快速入门](https://www.wireguard.com/quickstart/)和 [wg-quick 手册](https://git.zx2c4.com/wireguard-tools/tree/src/man/wg-quick.8)。

## 管理授权

`status -state state` 显示计划状态和容量。`gateway: not-checked` 表示没有检查现场握手。暂停保留名额并关闭该设备已发布的服务，恢复时仍保持关闭。撤销不可逆，会删除审批并释放有效设备名额和专用出口。旧设备 ID、公钥和隧道地址永久保留，不再分给新设备，以免旧会话误达其他设备。重新登记需要新 ID 和新密钥。

每次改动都要重新导出网关文件并明确应用。设备丢失后，应立即移除运行中网关上的对应对端。在网关实际移除前，旧客户端配置仍可能有效。若更新失败，先停用受管网关，再检查原因。不要恢复早于撤销时间的旧快照。

## 构建与验证

源码目录可执行 `make test` 和 `make check`。需要 Go、Bash、Node.js 22.14 或更新版本，以及 Python 3.11 或更新版本。后者额外执行 Go 竞态检测。Go SDK 本身仅依赖标准库，Windows CLI 另用 `golang.org/x/sys/windows` 检查权限。离线构建前需在本机 Go 缓存中准备固定版本的模块。在完整源码仓库运行 `python3 -IBS package.py` 生成新的归档。Linux 网络命名空间验收步骤见[网关指南](GATEWAY.zh-CN.md)。

遵循 [Pathloom 非商业许可协议 1.0](LICENSE)。本扩展于 2027-01-02 增加，面向本人设备及组织内非商业用途。WireGuard 是 Jason A. Donenfeld 的注册商标，官方客户端需独立安装。归档不附私人分配、供应商账号或生产密钥。
