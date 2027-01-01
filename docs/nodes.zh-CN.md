# Pathloom 服务器节点管理

[English](nodes.md) · [中文首页](../README.zh-CN.md) · [安全与恢复](../SECURITY.md) · [Request Proxy 客户端](../sdk/request-proxy/README.zh-CN.md) · [Oxylabs 固定 ISP](oxylabs.zh-CN.md)

0.5.0 可以在服务器独立运行节点管理。安装客户端的电脑、手机和单个 API 或 MCP 集成都可单独接入，无需另购本地网关。只使用自有或明确获准的目的地和服务。请先核对上游产品的允许范围。未经权利人书面许可，不得使用本项目向第三方提供网络服务。

## 1. 先区分授权范围

| 入口 | 使用的凭据 | 生效范围 |
| --- | --- | --- |
| 节点控制台 `/`、`/nodes` | 管理密钥和六位动态验证码 | 管理会话、请求来源、防伪值和节点配置版本 |
| 设备入口，示例为 TCP 8443 | 设备凭据，Trojan over TLS 1.3，正确的服务主机名和 SNI | 该凭据的节点策略与额度 |
| 单服务代理，通常与控制台共用 TCP 443 | TLS 1.3 上的 HTTP/1.1 CONNECT，使用独立的代理 Basic 认证 | API / MCP 凭据仅使用此入口，设备凭据也可导出单条代理地址 |
| 经典应用与已配对站点 | 经典的应用或站点授权 | 原逻辑端口、服务目录、目标范围和策略规则 |

**节点有独立的策略库。** 经典的 `web.domains`、逻辑端口规则、应用固定选择和站点就绪检查不会限制新节点。仅允许一个服务时，先写明确的允许项，再以 `MATCH,REJECT` 收尾。把默认动作设成某个公网出口将允许更广的合规目标。即使域名匹配正确，也无法据此限制加密请求里的路径、正文和方法。

## 2. 启用节点

### 准备服务器

沿用 [Linux 服务器服务单元](../deploy/pathloom-hub.service)，以专用账户 `pathloom` 运行。公网部署需要有权管理的独立域名、指向服务器的 DNS 记录、ACME、动态验证码，TCP 80 用于域名验证，TCP 443 用于 HTTPS。设备入口另选未使用的 TCP 端口，范围为 1024–65535，本例用 8443。设备连接复用服务器证书，无需额外开放公网 UDP 监听。

**已有服务器。** 停机后加密备份匹配的程序、部署配置、服务单元、地址文件、证书和完整状态目录。保留现有站点、服务清单和 `web` 设置。若已有单域名双因素 Web 服务器且 `web.clients` 已启用，只需在原有配置里添加 `nodes`。不要再次执行 `init`。修改旧的 `web` 范围或 `clients` 可能冻结原有授权，参见[经典版本迁移说明](upgrade.md)。未配置 `nodes` 的实例继续使用旧首页。

**首次部署。** 按[部署手册](deploy.md)准备服务器，将下例作为 `/etc/pathloom/hub.json` 的起点。发布前替换示例域名。共享配置格式仍需保留经典的逻辑位置清单。这里的演示位置不代表实体设备或节点权限。本例无经典服务来源，经典默认策略拒绝。

```json
{
  "role": "hub",
  "title": "Example hub",
  "listen": ":443",
  "hosts": ["hub.example.org"],
  "acme": true,
  "requireOTP": true,
  "sites": [{
    "id": "studio",
    "label": "Example inventory",
    "model": "TL-SG108E",
    "labels": ["1", "2", "3", "4", "5", "6", "7", "8"],
    "enabled": [4]
  }],
  "origins": [],
  "initialPlan": {"rules": [], "default": "deny"},
  "web": {
    "clients": true,
    "endpoint": "https://hub.example.org",
    "domains": ["docs.example.org"]
  },
  "nodes": {
    "keyFile": "/etc/pathloom/nodes.key",
    "devicePort": 8443
  }
}
```

如在全新的 systemd 主机上安装，先将复核后的配置保存为 `$HOME/pathloom-setup/hub.json`。以下使用 Linux amd64 为例，arm64 改用 `pathloom-linux-arm64`。在仓库根目录执行，要求没有同名服务账户或旧安装。已有服务器跳过这些安装命令。

```sh
make linux
bin/pathloom-linux-amd64 validate -config "$HOME/pathloom-setup/hub.json"
sudo useradd --system --user-group --home-dir /var/lib/pathloom --shell /usr/sbin/nologin pathloom
sudo install -d -m 0755 /usr/local/libexec
sudo install -m 0755 bin/pathloom-linux-amd64 /usr/local/libexec/pathloom
sudo install -d -m 0750 -o root -g pathloom /etc/pathloom
sudo install -m 0640 -o root -g pathloom "$HOME/pathloom-setup/hub.json" /etc/pathloom/hub.json
```

### 只在首次部署时生成外置状态密钥

先创建服务账户，以及由 root 持有、组为 `pathloom`、权限 0750 的 `/etc/pathloom` 目录并安装配置文件。以下命令只供首次建立节点状态使用。已有加密状态时应保留原密钥，覆盖会导致旧状态无法读取。

```sh
sudo sh -eu <<'PATHLOOM'
umask 077
key=/etc/pathloom/nodes.key
test ! -e "$key"
test ! -L "$key"
set -C
openssl rand -hex 32 > "$key"
chown root:pathloom "$key"
chmod 0640 "$key"
PATHLOOM
sudo -u pathloom test -r /etc/pathloom/nodes.key
sudo -u pathloom /usr/local/libexec/pathloom validate -config /etc/pathloom/hub.json
```

密钥文件保存 32 个随机字节的十六进制编码，即 64 个字符，末尾可有一个 LF 换行。推荐使用 `root:pathloom` 和 0640，服务组只授予可信成员。服务账户自行持有时可用 0600。若由 root 持有且权限为 0600，普通服务账户将无法读取。使用绝对路径、普通单硬链接文件和可信父目录，禁止符号链接。密钥的受保护恢复副本与数据库分开保管。

`validate` 核对配置。服务启动时才实际读取独立密钥、解密节点状态并绑定监听。**以下初始化命令只适用于新实例。** 使用空的状态位置和新的私有交接目录。启动前核对服务器时钟、管理恢复方式和入站规则。

```sh
sudo /usr/local/libexec/pathloom init -config /etc/pathloom/hub.json -state /var/lib/pathloom -bundle /root/pathloom-handover
sudo chown -R pathloom:pathloom /var/lib/pathloom
sudo install -m 0644 deploy/pathloom-hub.service /etc/systemd/system/pathloom-hub.service
sudo systemd-analyze verify /etc/systemd/system/pathloom-hub.service
sudo systemctl daemon-reload
sudo systemctl enable --now pathloom-hub.service
```

用私密且经过身份验证的方式接收交接目录中的 `admin.txt` 与 `authenticator.png`，分开保存管理密钥和验证器，保护恢复备份，核验后清理初始明文副本。已经部署的实例备份后切换程序并重启，沿用已有管理凭据。将下面的占位域名换成自己的域名再检查。

```sh
sudo systemctl is-active pathloom-hub.service
base=https://hub.example.org
curl -q --silent --show-error --max-time 15 "$base/healthz"
curl -q --silent --show-error --max-time 15 --output /dev/null --write-out '%{http_code}\n' "$base/api/nodes"
```

健康检查应成功，未登录读取节点状态应返回 401。进入 `/nodes`，点击“中文”，使用管理密钥和动态验证码登录。确认“概览”正常，再从“传统控制台”打开 `/classic`。若未启用节点，原控制台仍在 `/`。健康检查成功只能证明该请求成功。

## 3. 登记供应商分配的出口

打开“网络出口 → 添加出口”，填写供应商分配的具体入口。出口 ID 最多 32 个字符，以小写字母开头，仅使用小写字母、数字与连字符。`direct`、`deny` 和 `reject` 为保留名称。规则中引用稳定的 ID，页面显示名可以另起。

| 页面传输方式 | 填写内容 | 服务器到上游的保护范围 |
| --- | --- | --- |
| HTTPS 代理 · TLS | 例如 `https://proxy.example.org:443`，去掉路径、账户和查询。用户名与密码分栏填写，或两者都留空 | 采用 TLS 1.2 或更高版本并验证上游证书。只有这一种方式允许使用上游账号与密码 |
| HTTP 代理 · IP 授权 | Proxy-Seller 或 Webshare 分配的公网 IPv4 地址和端口 | 先在供应商侧授权服务器的公网来源 IP。此段连接会暴露目标元数据，不传用户名和密码 |
| SOCKS5 · IP 授权 | 供应商分配的公网 IPv4 地址与 SOCKS5 端口 | 同样依赖来源 IP 授权，需明确接受此段未加密的风险，不传用户名和密码 |

选择供应商不会购买套餐或自动同步订单。将分配的入口逐项录入。供应商标注支持访问 HTTPS 网站，也不保证代理入口本身接受 TLS。已部署的可用地址可继承到节点列表。先核对再启用。编辑继承值会建立仅对节点生效的覆盖项，移除覆盖后恢复原部署值。原入口变化或缺失时重新核实。经典目录与审批仍独立维护。

启用后点击“检测”。服务器通过对应出口请求自己的 HTTPS `/healthz`，验证证书与响应。该检查会消耗少量上游流量。检查用域名必须解析到本机拥有且符合要求的地址。检查结果只在内存中保留，失败不换出口。显示的时长包含服务器侧建立连接和接收响应所用的时间，无法直接代表设备到服务器的网络延迟。

## 4. 三种出口都使用可编辑策略

进入“分流策略 → 新建策略”，填写唯一名称。可以使用“节点图”或“规则文本”。下表的三个示例各保存为独立策略，先在出口列表登记对应 ID。名称不带特殊行为。

| 策略示例名 | 完整的单行规则 | 提交给该策略的获准连接 |
| --- | --- | --- |
| 服务器直出 | `MATCH,DIRECT` | 从服务器自身网络发出 |
| 供应商 A | `MATCH,isp-a` | 经 ID 为 `isp-a` 的 Proxy-Seller 分配 |
| 供应商 B | `MATCH,isp-b` | 经 ID 为 `isp-b` 的 Webshare 分配 |

上游超时、拒绝或停用时，服务器不会改到另一个上游或自身直出。客户端自身的例外需单独核对。供应商更换分配时，应分别确认登记入口和实际观测到的公网来源。

只需要特定访问范围时，优先采用较窄的允许清单。使用以下合成规则试验编辑流程。

```text
DOMAIN,docs.example.org,DIRECT
DOMAIN-SUFFIX,assets.example.org,isp-a
IP-CIDR,192.0.2.0/24,REJECT
IP-CIDR6,2001:db8::/32,REJECT
MATCH,REJECT
```

- 按顺序取第一个匹配。后缀包含根名称及子域名。只有数字地址时无法匹配域名。服务器收到域名会解析后进行地址过滤和网段匹配，可用时优先 IPv4。交给上游的是数字目标地址。
- “预览”使用草稿，不查 DNS，也不建立业务连接。粘贴网址时在本地提取主机名。排在前面的网段规则可能使实际解析后的结果不同。私有、特殊用途、服务器自身地址和部分敏感端口始终受到独立限制。
- “导入”支持 UTF-8 纯文本和仅含规则的有限 YAML 列表。文件最多 32 KiB，最多 128 个条件，最后一条必须是 `MATCH`。使用规范的网络前缀。不能执行脚本、引用远端规则或导入带密码的完整客户端配置。保存会规范化规则，“导出规则”可保留草稿。
- “保存策略”会影响所有绑定的凭据。只想改变一台设备时，先复制策略再调整绑定。有效规则、相关出口或凭据设置变化可能中断关联的活动连接。“恢复上一版规则”交换当前和前一个规则集。删除自定义出口前应清理两版中的引用。遇到版本冲突，应先保留草稿，再刷新复核。

## 5. 签发、编辑与回收凭据

进入“访问凭据 → 签发凭据”。每个独立管理的接收者按需要使用单独凭据。例如两台设备各需要三种可选择的策略，就签发六份设备凭据。单个 API 服务还可以另发一份独立凭据，无需绑定物理端口。共享一份凭据也会共享额度和撤销范围。

| 设置 | 单位与效果 |
| --- | --- |
| 累计流量额度 | 上传下载合计，页面用 MiB，0 表示不限。更改策略保留原用量 |
| 上传、下载限速 | 两个方向分别按 KiB/s 设置。同一凭据的连接共同使用相应方向的速率，0 表示不限，短时可能有突发 |
| 并发连接 | 每份凭据 1–256，节点服务还共用 768 个活动接入的上限 |
| 到期时间 | 页面使用浏览器本地时间，服务器核对实际时钟。留空为长期有效，建议按需设置有效期 |

转发数据在交付前计量，短写或连接中断也可能计入额度。有限额度每份最多提前预留 1 MiB，异常退出后按保守方式计算未结余额。不限额计数可能损失最近的增量。统计仅包含经过该服务器的业务，与厂商账单可能不同，不提供跨服务器共享总账。

“暂停”会停止当前使用，在额度与期限内可重新启用。“更换密钥”使旧密钥失效，并删除包含该凭据的订阅链接。“销毁凭据”会删除该凭据与相关链接。仅撤销订阅链接只能阻止之后的下载。管理员可以再次导出有效凭据，应像保护密钥库一样保护管理账号。

## 6. 交付设备配置或单个服务地址

**设备。** 在“配置交付”点“导出”，选择 1–32 份有效、已启用且剩余额度足够的设备凭据。配置中的节点显示名来自策略名称。使用不同的名称有助于在客户端区分。

| 格式 | 内容 |
| --- | --- |
| Clash Verge Rev · Mihomo | 规则模式 YAML，`Pathloom` 组手动选择。服务器域名、本地名称及指定内网和链路本地网段直连，末条匹配所选组 |
| Shadowrocket | 手动选择组及 `FINAL,Pathloom`，包括系统、服务器和本地例外 |
| 仅节点 · Base64 | Trojan URI 列表。交给服务器的流量由接收端原有规则决定。Base64 可以还原原文 |

测试新配置前备份原配置，保留可用的管理路径。导出配置不会配置系统 TUN，不能保证 DNS 接管或保留原有所有例外。多凭据配置中任一成员已停用或失效，可能导致整份配置无法再次下载。DNS、UDP 和局域网例外需要在实际客户端版本分别验收。

**订阅。** 在“生成链接”中默认勾选“两分钟内限领一次”。取消勾选可生成允许后续更新的订阅，并设置可选到期时间。完整 HTTPS 地址仅在创建时显示一次。取得该地址的人可能领取配置。单次下载可能在传输完成前已消耗令牌。不要预览、转给订阅转换服务或记录完整请求路径。已下载的配置按其中各份凭据的权限执行。

**API / MCP。** 为一份凭据导出“HTTPS 代理地址”。将完整内容作为秘密保存到应用的可选 `proxy` 字段，服务本身的地址与 API 密钥分开管理。客户端需支持 HTTPS 代理及 HTTP/1.1 CONNECT，独立验证业务目标的 TLS。[Request Proxy 客户端](../sdk/request-proxy/README.zh-CN.md)也支持私有文件引用。仅显式调用该客户端的请求经过这条路径。

## 7. 协议限制、验收与恢复

- HTTPS 代理使用 TCP CONNECT。设备 UDP 在客户端到服务器的 TLS 连接内传输。服务器自身 UDP 出口还取决于目的权限和实际网络。对接外部出口的 UDP 仅实现 Proxy-Seller SOCKS5 下符合条件的 IPv4 目标，仍受[厂商限制](https://docs.proxy-seller.com/api-v2/http-3-and-udp)。[Webshare](https://help.webshare.io/en/articles/8570214-what-are-the-configuration-errors) 的这两类代理接口仅支持 TCP。客户端配置里的 UDP 选项无法增加上游能力。
- 服务器拒绝私网、特殊用途地址及部分敏感端口。各客户端可能以不同方式处理不支持的 UDP，参见 [Mihomo 匹配说明](https://wiki.metacubex.one/en/config/rules/)。对业务目标仍须验证 HTTPS 证书。设备隧道只保护到服务器的一段，无法替明文业务加密出站段。
- 分别用每份凭据访问自有服务，在目的端核对来源。使用短时测试授权验证拒绝、额度、限速、暂停和撤销，确认其他凭据仍能工作。HTTPS CONNECT 407 表示身份无效或凭据不可用，403 表示请求未获准，429 涉及额度、速率或并发，502 表示选定路径暂不可用。隧道建立后目标服务器返回的 HTTP 状态另行判断。
- 重启后重新核对。服务器以 0600 权限保存 `nodes.v1.enc`，节点状态受外置密钥、完整的 `web.endpoint` 与 `nodes.devicePort` 绑定。修改这些值可能导致旧状态无法打开。数据库缺失会创建新的空状态，若意外缺失先停机检查。恢复匹配的密钥、配置与备份，重新核对旧授权和用量，再恢复服务。不要用删除加密文件或重建密钥来排查故障。

管理快照为 `GET /api/nodes`。节点管理使用带版本号、同源检查和管理会话的 `POST /api/nodes/<operation>`。终端凭据只交给设备或 CONNECT 入口。原有 `/api/state`、`/api/live`、`/profiles/`、`/handoff/` 和站点配对接口仍分别保留。
