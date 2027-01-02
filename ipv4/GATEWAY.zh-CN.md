# Linux 网关操作指南

[English](GATEWAY.md) · [客户端](README.zh-CN.md) · [开发接口](SDK.md)

只在自己管理的 Linux 主机上使用独立接口。参考控制器要求主机已有一个 `inet` 表，其中 `input`、`forward` 两条基础链类型均为 filter、优先级均为 0、默认策略均为 `drop`。附带的 systemd 单元还依赖负责恢复主机防火墙的 `pathloom-filter.service`。先核对现有防火墙、独立管理通道和恢复方式。其他防火墙布局可先使用离线规划器，另行审核接入方案。

## 先做隔离验收

需一台可弃用的 Linux 测试机，准备内核 WireGuard 支持、`wireguard-tools`、`iproute2`、`nftables`、`util-linux`、Bash、Python 3.11 或更新版本，以及创建网络命名空间的管理权限。部分 Ubuntu 的 AppArmor 限制 `wg` 只能读取 `/etc/wireguard` 下的文件。保持安全策略不变，确认该目录可信且存在。脚本会在其下创建 0700 私有临时目录。

从核验过的 Linux 压缩包目录，或已执行 `make build` 的源码目录，分别运行以下命令。

```sh
sudo env TMPDIR=/etc/wireguard sh tests/check-linux.sh ./bin/pathloom-ipv4
sudo env TMPDIR=/etc/wireguard bash tests/traffic-linux.sh ./bin/pathloom-ipv4
sudo bash tests/controller-linux.sh ./bin/pathloom-ipv4
```

第一项检查 nftables 语法、重复应用和公钥导入。第二项新建隔离网关、两台设备和外部请求端，验证两种出口、TCP/UDP 审批、已建立连接到期、撤回发布、同伴隔离和设备管理。第三项核对控制器的所有权、重复启动、拒绝旧版本，以及原防火墙规则恢复。演练只用临时密钥和 [TEST-NET 文档地址](https://www.iana.org/assignments/iana-ipv4-special-registry/)，无需公网流量或供应商账号。演练不能证明真实 WAN 分配有效。

## 准备独立安装

以下命令假定在已授权的 Linux 管理员终端执行，安装文件经过核验，目标路径尚未占用。不要覆盖既有安装。systemd 单元为可选项，复制后不会自行启用。

```sh
install -m 0755 bin/pathloom-ipv4 /usr/local/bin/pathloom-ipv4
install -d -m 0755 /usr/local/libexec/pathloom-ipv4
install -m 0755 gateway-linux.py sync-peers.sh /usr/local/libexec/pathloom-ipv4/
install -m 0644 pathloom-ipv4.service /etc/systemd/system/pathloom-ipv4.service
umask 077
mkdir -m 0700 /etc/wireguard/pathloom-ipv4
cd /etc/wireguard/pathloom-ipv4
set -C
wg genkey > gateway.key
wg pubkey < gateway.key > gateway.pub
```

只在全新目录生成一次网关密钥。设备私钥始终留在设备上。公钥文件仅含 `wg pubkey` 产生的单行内容。将网关公钥填入下面的 `publicKey`。状态、审核包、密钥和备份都应保存在源码仓库外。不要把私钥正文放入命令行或环境变量。

按以下格式创建私有 `gateway.json`。示例故意使用占位符和文档专用地址。正式接入时，环境填 `assigned`，并替换为自己已获分配的地址及公钥。

```json
{
  "schema": 1,
  "environment": "example",
  "publicKey": "REPLACE_WITH_GATEWAY_PUBLIC_KEY",
  "endpoint": "192.0.2.10:51820",
  "subnet": "10.71.0.0/24",
  "capacity": 16,
  "wan": "eth0",
  "hostTable": "pathloom_host",
  "reservedTCP": [22, 80, 443, 8443],
  "reservedUDP": [],
  "sharedIPv4": "192.0.2.10"
}
```

- **端点和出口。** 只接受字面 IPv4 地址。端点用于 WireGuard UDP 监听，可与共享出口共用地址。只有确实获得额外地址才添加 `"dedicatedIPv4": ["192.0.2.11"]`。供应商做一对一 NAT 时，可用 `"mapping": [{"publicIPv4":"192.0.2.10","localIPv4":"172.20.1.10"}]` 指明 WAN 实际持有的独立私网地址。供应商还须正确路由并保留必要端口。控制器只验证本机地址，无法确认上游映射。
- **容量。** 选择没有重叠的 RFC 1918 私网，使用对齐的 /16 至 /30 子网。第一个主机地址归网关，另保留网络地址和广播地址。有效设备与暂停设备合计最多 1024 台，同时受可用地址数限制。单个登记簿累计最多签发 8192 次，且受子网大小限制。服务审批最多 128 条。这些上限无法推算实际带宽和并发能力。
- **保留端口。** 把必须保护的现有监听端口列全。WireGuard 自身的 UDP 端口总会保留。请另行检查云防火墙、主机端口占用及地址授权。控制器不会改供应商安全组，也不会探测其他服务。
- **转发。** 主机须已有 IPv4 转发能力。控制器不修改 sysctl。[Linux 内核文档](https://docs.kernel.org/networking/ip-sysctl.html)说明切换此项可能重置其他参数。涉及其他路由业务的主机应由原管理员统筹审核。

## 登记和审核

设备 ID 和服务名称以小写字母开头，后接最多 39 个小写字母、数字或连字符。保留原始网关配置及对应密钥，不要覆盖已有状态。

```sh
pathloom-ipv4 init -state state -config gateway.json
pathloom-ipv4 issue -state state -id laptop -public laptop.pub -mode shared
pathloom-ipv4 export -state state -id laptop -out laptop.grant.json
pathloom-ipv4 gateway -state state -out current
pathloom-ipv4 status -state state
```

如有专用地址，签发新设备时可将共享模式改为 `-mode dedicated -ip 192.0.2.11`。仅交付该设备的授权文件，不要发送整个登记簿或网关审核包。

| 审核文件 | 用途 |
| --- | --- |
| `summary.json` | 修订号、网关公钥、本机地址、设备状态、服务及来源 |
| `peers.txt` | 仅供核对的公钥清单，禁止作为完整配置交给 WireGuard |
| `attach.nft` | 首次创建专属链并在原有主机过滤链顶部挂接 |
| `rules.nft` | 在单个事务中替换本工具所属链的规则 |
| `disable.nft` | 拒绝经过专用接口的转发并阻断指定 WAN 地址上的隧道端点 |

`wg syncconf` 使用的完整文件必须包含网关私钥。只交付公钥清单有可能清除运行中的网关身份。控制器调用 `sync-peers.sh`，后者以 `gateway-profile` 核对公私钥和当前版本的全部文件，在本机生成 0600 临时完整配置。它只同步 `plwg0`，随后比对网关公钥和所有对端的独立 /32 地址并清理临时文件。单独运行 CLI 不会应用任何网络改动。

## 应用和回滚

审核 `current` 后进行检查。该步骤读取主机配置，并在私有临时目录验证本机身份，不改变网络。

```sh
controller=/usr/local/libexec/pathloom-ipv4/gateway-linux.py
python3 -IBS "$controller" check
```

请选择单一生命周期管理方式。直接管理时由管理员执行 `python3 -IBS "$controller" start` 激活已审核的出口。若主机符合 systemd 依赖，可加载并明确启动所附单元。更新前应考虑现有会话受影响的范围。

```sh
systemctl daemon-reload
systemctl start pathloom-ipv4.service
systemctl is-active pathloom-ipv4.service
wg show plwg0 public-key
```

需要开机启动时再单独执行 `systemctl enable pathloom-ipv4.service`。单元依赖 `pathloom-filter.service`，等待主机防火墙和网络就绪。普通启动和重载会拒绝仍在发布时段内的版本。此时出口也不会自行恢复。应先关闭发布、导出并应用新的出口版本。连接后从各设备访问自己控制的目标，核对服务端看到的源 IP、DNS、IPv6、返回流量和断开操作。

每次变更均需新目录。例如暂停、恢复或撤销后，执行 `pathloom-ipv4 gateway -state state -out next`，再执行 `python3 -IBS "$controller" check --bundle next`。确认没有其他管理员并发写入后，把旧的 `current` 改名为未占用的备份名，把已审核的 `next` 改名为 `current`，然后用相应的直接启动命令或 `systemctl reload pathloom-ipv4.service`。不要使用符号链接，不得靠恢复旧版本来撤销吊销记录。

控制器会检查主机默认拒绝策略、专用接口所有权、公钥、WAN 实际地址和路由重叠，在通用已建立会话规则之前挂接自己的过滤链。隧道设备不能访问网关本地服务、其他设备或特殊与私网目标。每个对端单独绑定 /32 并明确指定 SNAT。变更期间会短暂关闭该接口转发。预检失败时原版本仍可能有效。若无法应用撤销，**请先停用网关**。

systemd 管理时执行 `systemctl stop pathloom-ipv4.service`，直接管理时执行 `python3 -IBS "$controller" stop`。停止操作依据所有权凭据移除受管接口、已核验的挂接和专用表，保留私有目录和登记状态。若现有出口版本仍然有效，重新启动无需重新签发。移除开机集成前先停止并核验，再禁用单元。仅删除自己安装的文件。登记簿和密钥按恢复策略分别保管。所有权不匹配时须人工核查，不要清空现有防火墙规则。

## 按需发布一项已批准服务

只发布本人控制且已做好身份验证和传输保护的服务。目标只能是已登记设备的隧道地址。应用必须能在该地址接收请求。位于 NAT 后的空闲设备可能需要 `-keepalive`。优先指定来源 /32，每条审批允许 1 至 16 个互不重叠、对齐的公网 IPv4 前缀，范围为 /24 至 /32。下例为文档地址。

```sh
pathloom-ipv4 approve -state state -id laptop -name web -proto tcp -listen 18443 -port 443 -source 198.51.100.7/32
pathloom-ipv4 publish -state state -name web -ttl 1h
pathloom-ipv4 gateway -state state -out reviewed-window
python3 -IBS "$controller" check --bundle reviewed-window
```

单独审批不会开放端口。核对 `summary.json` 中的设备、来源、协议、对外端口、目标端口和 UTC 到期时间。在受管出口已经运行且审核通过后，再明确应用发布版本。

```sh
python3 -IBS "$controller" apply-published --bundle reviewed-window
```

每次时长为整秒，最短 1 秒、最长 24 小时。网关在 DNAT 和双向转发链检查绝对 Unix 时间，已建立的会话也受约束，无需依赖定时任务。网关时钟必须准确，错误时间或时钟回拨会影响限时保证。这些流量不能启用绕过过滤链的硬件或软件流量卸载。

提前关闭使用 `unpublish -state state -name web`，彻底删除审批可使用 `forget`。设备管理使用 `pause`、`resume` 或 `revoke`，参数为 `-state state -id laptop`。每次都要立即导出、审核并**应用**新版本。确保 `current` 为最新的已审核出口版本，以供将来启动。紧急隔离时使用停止命令。

[WireGuard 网络命名空间](https://www.wireguard.com/netns/) · [WireGuard 工具](https://www.wireguard.com/quickstart/) · [Netfilter 手册](https://netfilter.org/projects/nftables/manpage.html) · [Ubuntu AppArmor](https://ubuntu.com/server/docs/how-to/security/apparmor/) · [systemd 依赖关系](https://www.freedesktop.org/software/systemd/man/latest/systemd.unit.html)
