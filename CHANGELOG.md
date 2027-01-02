# Changelog · 版本记录

## 0.7.0 · 2027-01-02

- Manage assigned ISP exits and explicit routing policies with a dedicated Oxylabs fixed-port editor. The server retains compatibility with the existing HTTPS exit state.
- Match credentials to the displayed host, handle pasted authenticator codes with spaces or full-width digits, and keep the server's one-use checks. Include mobile LAN and node examples with synthetic data.
- Add Pathloom IPv4 v0.1.0, a separate WireGuard device registry, shared or assigned dedicated IPv4 egress, time-limited service publication and Go and Node.js SDKs. New public services are closed until explicitly approved, published and applied.
- 新增固定 ISP 入口校验、双因素登录提示和手机管理示例。公网 IPv4 独立提供设备凭据、固定出口及限定协议、来源和时间的自有服务发布。没有自动添加公网地址或启用转发。

## 0.6.1 · 2026-12-30

- Serve a small console-only set of Simplified Chinese glyphs from the existing HTTPS origin. This improves legibility on WebKit installations without the expected CJK fonts. See [font provenance and license](third_party/console-han/README.md). Login credentials, policies, account assignments and protocol formats remain unchanged.
- 控制台从本域加载中文界面所需的开源字形。修复部分 iOS WebKit 环境下文字显示为方框的问题。未引入外部字体请求。

## 0.6.0 · 2026-12-30

- Add optional viewer and operator identities, independent MFA, explicit credential scopes, owner-only administration and mobile controls. Existing owners keep their credentials. Member access changes invalidate that member's sessions.
- Support up to 16 separately registered gateways through a typed, outbound-only management channel. Review saved and applied versions separately. A missed reply cannot automatically replay a write. The public release excludes site-specific gateway implementation and deployment data.
- Add isolated state-copy checks, WebKit-compatible same-origin requests, narrow-screen controls and end-to-end tests on disposable hubs.
- 支持独立的查看者、操作员、双因素登录和明确的节点授权范围。仅所有者可以管理已登记的家庭网关。新增手机端草案管理、版本冲突处理、发布确认和隔离副本检查。

## 0.5.2 · 2026-12-30

- Add a `routed-api` template for desktop and developer tools. Distinguish the local API router, its saved outbound proxy and a verified forwarded response. Existing HTTPS and remote desktop snapshots keep their original checks. This update changes the offline helper only.
- 新增本地 API 路由诊断。单独核对本机入口、已保存的出站依赖与实际转发响应。转发失败时保留既定出口。服务端、已有凭据和原有检查格式不变。

## 0.5.1 · 2026-12-29

- Ship [pathloom-check](compatibility/README.md) alongside the Linux hub. Generate exact, optional rules for remote assistance and regional developer services. Require a separate selection for candidate session endpoints. Exports for the classic HTTPS service reject unsupported protocols.
- Assess client, cable, gateway, resolver, forwarding process, upstream, application response and management status independently. A stale report cannot establish readiness. The offline helper has no network or route-changing operation.
- 新增[离线兼容性工具](compatibility/README.zh-CN.md)。可分别核对向日葵官网、登录、控制与会话，以及国内编程助手的精确主机和协议。诊断项覆盖线路、网关、上游、应用及独立管理入口，不自动回退或更换出口。原有服务不会自行导入任何例外。

## 0.5.0 · 2026-12-22

- Add the opt-in [node manager](docs/nodes.md) for OTP-protected web hubs, with English and Simplified Chinese controls. Enabling `nodes` moves the classic hub page to `/classic`. Without that option the previous home page remains in place.
- Keep device and API / MCP credentials separate from classic port-based grants. Add editable policies, graph and text views, rule-file import, CIDR matching, draft preview and one previous rule set.
- Register assigned upstreams in the console, check a selected route and keep its selection when it fails. Distinguish verified TLS from source-IP authorization. Only certain device UDP paths are supported.
- Add device TLS access, per-service HTTPS CONNECT, per-credential quotas, upload and download rates, concurrent connection limits, expiry, rotation and revocation. Deliver files, one-time links and recurring subscriptions. The optional [Request Proxy SDK](sdk/request-proxy/README.md) handles per-service HTTPS requests, JSON, SSE and MCP.
- Encrypt the separate node store under an external key. Preserve the key, exact endpoint, device port and matching state during upgrades. Existing classic device and application credentials keep their original scopes.

中文升级提示见[节点手册](docs/nodes.zh-CN.md)。新节点独立执行凭据策略。请单独审核目标范围和默认出口，保护外置密钥、订阅链接及下载文件。已有服务无需重复执行初始化。

## 0.4.1 · 2026-12-19

- 控制台在分流策略页明确标出当前边界：工作站仍使用主机内 IPsec 过渡网关；服务器普通转发与 Chain 显式应用流量分别处理。端口规则和 ISP 固定出口只描述后者，避免把主机内规则误认为交换机级或普通 Claude 流量的透明策略。

## 0.4.0 · 2026-12-19

- 服务器可登记受限的 [CONNECT 上游](docs/upstreams.md)，由管理员核对后启用。支持验证证书的 TLS，以及需明确接受元数据风险的 IP 授权。选定出口不可用时只返回本次连接错误，保留原选择。
- 服务器直接签发的应用可为完整域名固定出口。端口拒绝始终优先。撤销应用时取消该应用的固定选择。
- 新增 [Shadowrocket 试用配置与单次导入](docs/web.md)，保留 curl 和 Mihomo 导出、带认证的更新方式。手机配置未命中项默认直连。
- 两端可选读取[本机网关状态摘要](docs/gateway.md)，仅展示短时状态和累计计数，不改变授权或路径。
- 从 0.3 升级应保留原配置并进行停机备份。启用新功能后，旧版可能无法读取新增的状态字段和操作记录。详见[升级与回退](docs/upgrade.md)。

## 0.3.0 · 2026-12-19

- 提供可选的 HTTPS CONNECT，只允许已登记且获得授权的完整主机名和 TCP 443。支持本端处理与独立的站点、服务器双重校验。
- 引入应用凭据、限额、有效期、轮换与撤销，提供带认证的 curl、Mihomo 配置更新和可选的单应用 Unix 入口。
- 支持有时间戳的端口核对记录、外部就绪记录和不延长空闲登录的状态轮询。网页粘贴网址会在浏览器内提取主机名。
- 增加本地端到端验证。运行限制见[应用接入手册](docs/web.md)。0.2 配置未启用应用接入时沿用原行为。0.3 状态新增字段，升级前保留停机备份。

## 0.2.0 · 2026-12-19

- 站点端可为外部本机报告配置可选观察项目。管理员能选择项目，操作只写入固定的本地设置文件。
- 增加报告版本确认、并发修改保护、错误文件拒绝、失效状态提醒。未配置报告时无需启用此功能。
- 现有策略和设备授权格式保持兼容。向旧版回滚前，先恢复旧配置和旧版报告格式。

## 0.1.1 · 2026-12-19

- 服务器端增加一次性终端测试。单个受邀浏览器最多读取一份随机样本。测试不授予服务访问权。
- 增加临时会话、限速摘要和终端回执的定时内存清理。
- 扩展一次性使用、并发、回执校验和到期测试。

## 0.1.0 · 2026-12-19

- 局域网与服务器两个角色，单程序部署。
- 逻辑端口映射、批量应用、规则预览、文本导入导出与前序版本恢复。
- 受限的自有服务读取、一次性配对、独立授权、有效期、正文计量与撤销。
- 管理员密钥、服务器动态验证码、TLS、本地证书更新及最小操作记录。
- 部署模板、本机冒烟测试、单元测试、竞态检查和第三方许可清单。

本版本的执行范围限定为显式提交给 Pathloom 的服务读取，未控制整机流量或改写交换机。
