# Pathloom Chain

Pathloom Chain 为个人和非商业内部团队提供一套自托管网络控制台。站点管理员决定哪些请求留在本地、哪些交给已绑定的服务器。服务器管理员管理授权、额度和指定的网络出口。两端分别检查各自的规则。

**0.4 新增** [受限上游与应用固定出口](docs/upstreams.md)、[手机单次导入](docs/web.md)和[网关状态摘要](docs/gateway.md)。正在运行 0.3 的实例，请从[升级与回退](docs/upgrade.md)开始，保留原状态。

> 只有明确交给 Chain 的服务读取和应用连接受这些策略管理。端口是管理员登记的逻辑位置，不能证明某个连接来自特定网口。Chain 不会写入交换机、修改主机默认路由或接管普通应用。选定的路径失败时，Chain 不会自动换出口。

![使用合成站点和规则的控制台示例](docs/console.png)

*界面示意。可用功能取决于运行角色、部署配置和当前授权。*

## 从要解决的问题开始

| 我希望 | 如何使用 | 需要知道 |
| --- | --- | --- |
| 只读取一个自有服务的状态 | 为本机套接字登记固定服务，在允许的位置执行 `fetch` | 限内置状态或固定回环 HTTP GET，单次正文上限 1 MiB |
| 把特定应用交给站点或服务器 | 为一个位置、一组完整名称签发专用凭据 | 仅支持 CONNECT 到 TCP 443。检查目标名称，无法限制加密通道中的网址路径、方法或上传 |
| 把站点请求交给已登记服务器 | 在服务器签发设备授权，站点用一次性配对码兑换 | 两端各自执行规则、可用期限和额度，站点的可见用量可能滞后 |
| 为服务器增加可选出口 | 部署者登记端点和域名范围，管理员核对后启用 | 优先采用有证书验证的 TLS。仅靠 IP 授权的明文 CONNECT 会暴露连接元数据 |
| 让一台终端使用单独的出口 | 在服务器签发应用时为域名固定出口 | 端口拒绝始终优先。停用一个出口只影响最终选择它的连接 |
| 给自己的客户端交付配置 | 导出 curl、Mihomo 或试用版 Shadowrocket 配置 | 文件内含明文凭据。Mihomo 示例拒绝未命中项，Shadowrocket 示例让未命中项直连 |

在“分流策略”中可按精确域名、后缀和默认动作编排规则。支持拖动和按钮编辑、文本导入、跨位置批量保存及恢复前一版。保存不会自动扩大已登记的域名、服务或授权范围。

## 先在本机试用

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

在干净的 Git 检出目录运行 `python3 scripts/package.py`，需要 Python 3.12 以上和当前 Go 工具链。脚本从已提交版本重新构建 Linux amd64 与 arm64，核对模块清单和第三方声明，输出两个部署包、单独的源码包和 `SHA256SUMS`。产物位于 `dist/`。使用 `--out` 可另选目录，脚本不会覆盖同名发布。相同工具链和提交可以重新生成相同的归档。摘要用于核对内容，发布者身份仍须独立验证。

## 发布范围和授权

本仓库包含双端控制台、受限服务读取与 CONNECT、客户端配置生成、测试、示例和 Linux 服务模板。实际部署配置、认证资料、第三方账户及外部状态采集程序由管理员自行管理。

这是**非商业源码可用**项目。允许个人自用、组织内部非商业使用、学习研究、二次开发和按原条款免费分享。商业使用、转售、对外提供网络或托管服务、收费或分摊成本须先取得权利人的书面许可。授权范围、联系信息及分享条件见 [Pathloom 非商业许可协议 1.0](LICENSE)。第三方作品保留各自条款。

**English summary.** Pathloom Chain governs explicit service reads and authenticated HTTPS CONNECT requests to approved hosts on TCP 443. Site and hub policies apply independently. Port labels are operator-supplied. The hub can select one approved upstream per route or directly issued client and hostname. A denied port rule always wins. Chain never retries through another route. The optional Shadowrocket profile sends unmatched traffic directly. Commercial use, third-party service operation and cost recovery require prior written permission.
