# Pathloom Chain

[English](README.md) · [节点上手指南](docs/nodes.zh-CN.md) · [单请求代理 SDK](sdk/request-proxy/README.zh-CN.md) · [安全与恢复](SECURITY.md)

Pathloom Chain 是个人和组织内部非商业使用的自托管网络管理工具。服务器可以单独运行，无需另购网关。用户可以为各台设备和每个 API 或 MCP 集成分别签发凭据，在服务器统一调整策略。经典站点功能继续保留。

## 离线诊断与分流兼容

0.6.1 包含[本域中文字形](third_party/console-han/README.md)，改进部分 iOS 环境的中文显示，无需第三方字体服务。

**0.6.0 新增** [成员与角色授权](docs/access.zh-CN.md)和[手机端网关管理](docs/lan.zh-CN.md)。电脑和手机均可通过自有域名登录。只有所有者可以管理完整策略和接入的家庭网关。公开版本含通用接口，实际端口接管仍需配套的本地适配器。

**使用本地 API 路由时**，即使本机代理没有活动连接，退出前也要检查应用保存的出站设置。0.5.2 新增[本地 API 路由检查](compatibility/README.zh-CN.md#本地-api-路由)。

在断网之前保留[离线检查和分流指南](compatibility/README.zh-CN.md)。运行 `make build` 后，可用 `bin/pathloom-check catalog` 查看精确主机和协议。官网、登录、设备在线和真实会话分别验收。用户可以独立选择一组或多组服务，导出客户端规则。诊断结果区分控制面与传输路径，报告失效或证据不足时也会保留用户当前选择。

## 0.5.0 的节点管理

在已有的单域名、双因素认证 Web 服务器中按[节点启用与备份说明](docs/nodes.zh-CN.md)配置 `nodes`，并为加密状态准备独立密钥。未配置时原有入口保持原样。新界面默认英文，登录页或侧栏可以切换简体中文。

![节点管理控制台中的可编辑分流策略，使用合成示例](docs/nodes-zh-CN.png)

| 需求 | 入口 | 关键行为 |
| --- | --- | --- |
| 维护出口和策略 | 启用节点的服务器 `/` 或 `/nodes` | 在“网络出口”登记获准的入口，在“分流策略”用节点图或文本编辑。手动检测不触发改道 |
| 让电脑或手机使用服务器 | “访问凭据”选择设备，在“配置交付”导出 | Trojan over TLS，独立 TCP 监听端口，示例为 8443。可导出 Clash Verge Rev / Mihomo、Shadowrocket 配置和纯节点订阅 |
| 为一个模型或远程 MCP 配置代理 | 签发 API / MCP 凭据，导出 HTTPS 代理地址 | 通过 HTTPS 入口的 HTTP/1.1 CONNECT 连接。可将该地址交给 [Request Proxy](sdk/request-proxy/README.zh-CN.md) 的可选 `proxy` 字段，业务密钥独立保存 |
| 继续使用原有站点与端口授权 | 已启用节点时访问 `/classic`，否则访问 `/` | 保留设备配对、受限服务读取、应用授权和原有 API |

**范围须分开审核。** 节点凭据使用独立策略。经典的 `web.domains`、端口策略和应用固定选择不约束新节点。仅需指定目标时，使用明确允许的规则和末条 `MATCH,REJECT`。对设备分发配置前，先在保留原配置的前提下验证设备的 DNS、UDP、局域网例外与其他业务。默认选择固定出口。不可用时当前连接可能失败，服务器不会擅自改用其他路径。

订阅链接和客户端配置含可用秘密。链接过期或撤销只能阻止再次下载。若旧副本也要失效，应暂停或销毁对应凭据，或更换密钥。程序不附带供应商账号或预置凭据，也不改变设备的系统网络设置。只有被交给 Chain 的连接受其管理。

## 经典站点和受限服务

Pathloom Chain 为个人和非商业内部团队提供一套自托管网络控制台。站点管理员决定哪些请求留在本地、哪些交给已绑定的服务器。服务器管理员管理授权、额度和指定的网络出口。两端分别检查各自的规则。

**0.4 功能** [受限上游与应用固定出口](docs/upstreams.md)、[手机单次导入](docs/web.md)和[网关状态摘要](docs/gateway.md)。正在运行 0.3 的实例，请从[升级与回退](docs/upgrade.md)开始，保留原状态。

> 只有明确交给 Chain 的服务读取和应用连接受这些策略管理。端口是管理员登记的逻辑位置，不能证明某个连接来自特定网口。Chain 不会写入交换机、修改主机默认路由或接管普通应用。选定的路径失败时，Chain 不会自动换出口。

![使用合成站点和规则的控制台示例](docs/console.png)

*界面示意。可用功能取决于运行角色、部署配置和当前授权。*

### 经典功能选择

| 我希望 | 如何使用 | 需要知道 |
| --- | --- | --- |
| 只读取一个自有服务的状态 | 为本机套接字登记固定服务，在允许的位置执行 `fetch` | 限内置状态或固定回环 HTTP GET，单次正文上限 1 MiB |
| 把特定应用交给站点或服务器 | 为一个位置、一组完整名称签发专用凭据 | 仅支持 CONNECT 到 TCP 443。检查目标名称，无法限制加密通道中的网址路径、方法或上传 |
| 把站点请求交给已登记服务器 | 在服务器签发设备授权，站点用一次性配对码兑换 | 两端各自执行规则、可用期限和额度，站点的可见用量可能滞后 |
| 为服务器增加可选出口 | 部署者登记端点和域名范围，管理员核对后启用 | 优先采用有证书验证的 TLS。仅靠 IP 授权的明文 CONNECT 会暴露连接元数据 |
| 让一台终端使用单独的出口 | 在服务器签发应用时为域名固定出口 | 端口拒绝始终优先。停用一个出口只影响最终选择它的连接 |
| 给自己的客户端交付配置 | 导出 curl、Mihomo 或试用版 Shadowrocket 配置 | 文件内含明文凭据。Mihomo 示例拒绝未命中项，Shadowrocket 示例让未命中项直连 |

在“分流策略”中可按精确域名、后缀和默认动作编排规则。支持拖动和按钮编辑、文本导入、跨位置批量保存及恢复前一版。保存不会自动扩大已登记的域名、服务或授权范围。

## 本地经典演示

使用 Go 1.26 或更高版本、Make、支持 HTTPS 代理的 curl、Python 3.10 以上和 Linux 或 macOS。完整竞态测试需要该平台支持 cgo 和竞态检测。首次构建会下载并校验依赖。前端随程序嵌入，无需 npm 或第三方 CDN。

```sh
git clone https://github.com/wxen/pathloom-chain.git
cd pathloom-chain
make test
make smoke
```

`make smoke` 使用临时目录和 `127.0.0.1:19443`，核对 TLS、未登录拒绝、授权读取、端口范围、未知服务和正常停机。另起一个临时回环实例，验证应用授权、会话防伪、配置订阅、旋转与撤销、到期、客户端环境变量影响和 Unix 套接字。测试不需要联通外部网站，不会修改交换机、宿主机网络或系统信任库。

### 打开示例界面

```sh
make build
umask 077
base="$HOME/.local/share/pathloom-demo"
mkdir -p "$base"
bin/pathloom init -config examples/local.json -state "$base/state" -bundle "$base/owner"
bin/pathloom serve -config examples/local.json -state "$base/state"
```

另开一个终端核验服务。`curl` 只对这次连接信任生成的服务器证书。

```sh
base="$HOME/.local/share/pathloom-demo"
curl -q --noproxy '*' --cacert "$base/owner/local.pem" https://127.0.0.1:19443/healthz
bin/pathloom fetch -state "$base/state" -site studio -port 3 -domain local.example.test
```

浏览器访问 `https://127.0.0.1:19443` 前，通过自己的浏览器或管理工具核验新证书。不要忽略证书错误。登录使用 `owner/admin.txt` 中的随机管理密钥。示例中已启用的位置可编辑，其他位置只读。关停后重启只需运行 `serve`。不要重复初始化或把交接文件放在服务目录里。

### 试用应用接入

用 [local-web.json](examples/local-web.json) 在全新的目录中启动第二个演示环境，地址为 `https://127.0.0.1:19444`。该示例只提供演示名称，完整步骤见[应用接入手册](docs/web.md)。可以试用授权、导出程序配置和单个工作负载入口。普通示例保持关闭这项能力。

## 部署与管理

节点服务器从[节点手册](docs/nodes.zh-CN.md)开始。下列文档描述经典功能及通用维护。

| 工作 | 文档 |
| --- | --- |
| 从旧版切换，识别会冻结授权的配置变更 | [升级与回退](docs/upgrade.md) · [版本记录](CHANGELOG.md) |
| 理解两端信任边界和用量口径 | [请求路径](docs/architecture.md) |
| 部署两台 Linux 主机并验证服务 | [部署手册](docs/deploy.md) |
| 编排规则、绑定站点、撤销设备、核对本机检查 | [策略与授权](docs/operator.md) |
| 签发、更新或撤销客户端配置 | [应用接入](docs/web.md) |
| 审查 TLS、IP 授权风险、上游范围和固定选择 | [网络出口](docs/upstreams.md) |
| 展示外部发布的聚合计数 | [网关状态摘要](docs/gateway.md) |
| 保护明文配置、恢复管理员、换证和反馈问题 | [安全与恢复](SECURITY.md) |
| 核对依赖版本、许可与来源 | [第三方声明](third_party/README.md) |

## 生成部署包

节点控制台可用普通用户账户在本机复验。准备 Node.js 22 以上、Google Chrome、Python 3.10 以上和 Go，首次运行前执行 `go mod download`。第一组检查使用合成数据，第二组在回环接口启动一次性 HTTPS 服务。两组都使用独立浏览器环境，无需真实账号或上游服务。

```sh
npm ci --prefix scripts --ignore-scripts --no-fund --no-audit
node scripts/nodes_ui.cjs
python3 -I -B -S scripts/nodes_ui_live.py
```

在干净的 Git 检出目录运行 `python3 scripts/package.py`，需要 Python 3.12 以上和当前 Go 工具链。脚本从已提交版本重新构建 Linux amd64 与 arm64，核对模块清单和第三方声明，输出两个部署包、单独的源码包和 `SHA256SUMS`。产物位于 `dist/`。使用 `--out` 可另选目录，脚本不会覆盖同名发布。相同工具链和提交可以重新生成相同的归档。摘要用于核对内容，发布者身份仍须独立验证。

## 发布范围和授权

本仓库包含双端控制台、受限服务读取、节点授权、CONNECT、客户端配置生成、Request Proxy SDK、测试、示例和 Linux 服务模板。实际部署配置、认证资料、第三方账户及外部状态采集程序由管理员自行管理。

这是**非商业源码可用**项目。允许个人自用、组织内部非商业使用、学习研究、二次开发和按原条款免费分享。商业使用、转售、对外提供网络或托管服务、收费或分摊成本须先取得权利人的书面许可。授权范围、联系信息及分享条件见 [Pathloom 非商业许可协议 1.0](LICENSE)。第三方作品保留各自条款。
