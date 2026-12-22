# Security and recovery · 安全与恢复

## 0.5 node boundary

Use a dedicated service account and a trusted host. The [node manager](docs/nodes.md) is optional. Node traffic is governed by the linked credential and node policy. The classic catalog, port restrictions and site readiness are separate. Review the default action and each intended recipient before enabling a credential. Keep the exposed surface limited to services you operate. Neither the license nor an upstream subscription automatically authorizes redistribution.

- **Protect the administrator.** Store the administrator key and authenticator independently. An authenticated administrator can retrieve usable client secrets. Do not share a console session or put a node credential in an administrator field. A reset of the administrator does not revoke device or API credentials.
- **Protect state and backups.** The hub uses AES-256-GCM for `nodes.v1.enc` with an independent external key. The exact `web.endpoint` and `nodes.devicePort` are authenticated along with the file. Preserve all three when restoring. Keep the key outside state and source control, preferably root-owned and readable only by the dedicated service group (0640). A service-owned 0600 file is also supported. Classic `auth.json`, `state.json` and certificate material need separate protection.
- **Protect delivery.** A node subscription URL authorizes retrieval of working credentials. A proxy URL contains a credential. Treat URLs, QR codes, clipboard contents, exported profiles and diagnostic traces as secrets. Do not collect request paths for `/subscriptions/` or credential-bearing headers in logs. Use private directories and files. A one-time link can be consumed before the client finishes saving it.
- **Respond to exposure.** Revoke a leaked subscription, then rotate or revoke every affected credential. Replace device files and integration settings. Reissue new links as necessary. Deleting local copies or invalidating the link alone leaves previously downloaded credentials usable. A provider password, a node secret and the external state key have different recovery procedures.
- **Understand transport coverage.** A verified TLS connection protects the device-to-hub hop. Continue to verify the origin certificate in the client. An IP-authorized HTTP or SOCKS5 assignment has no outer encryption on the upstream hop. Network observers there can see destination metadata and any application traffic sent in plaintext. Limit destinations and follow provider rules.
- **Recover deliberately.** Stop the service and back up the full, matching files before an upgrade. Keep protected copies of the key and the encrypted database separately. A missing node database starts empty. A mismatched key or endpoint can prevent startup. Do not regenerate the key over existing state. Review restored quotas, clock, subscriptions and revocations before reopening service. Persisted reservations can count as used after an abrupt stop.

For a private report, use the contact route in [LICENSE](LICENSE). Describe only the affected version, the sanitized failure category and reproduction using synthetic data. Keep real domains, raw requests, authorization URLs, credentials, private addresses and keys out of reports.

## 0.5 节点边界

[节点管理](docs/nodes.zh-CN.md)与经典站点授权分别执行。经典的域名列表、逻辑端口和站点就绪检查不会限制新节点。管理员可以再次导出有效客户端凭据。签发前请核对策略的默认动作、目标范围和接收人。

节点状态文件 `nodes.v1.enc` 使用独立外置密钥加密，并绑定完整的 `web.endpoint` 和 `nodes.devicePort`。推荐密钥由 root 持有、专用服务组可读、权限 0640，或由服务账户持有、权限 0600。另行保护经典状态和证书。停机备份全部匹配文件，密钥与加密状态分开保管。意外缺失数据库时会创建新的空状态。密钥或绑定信息不匹配可能阻止启动，不要直接覆盖旧密钥。恢复后先核对时钟、已用额度、吊销记录和对外授权。

节点订阅地址可以领取有效凭据，单服务代理地址直接含密钥。不要记录完整订阅路径、认证头、截图、剪贴板和原始调试信息。如果订阅泄露，应撤销链接，再更换或销毁其中每一份受影响的凭据。仅删除链接不会使已交付的配置失效。设备到服务器的 TLS 与服务器到上游的传输分别核验，IP 授权的 HTTP 和 SOCKS5 代理段没有外层加密。

## 经典控制台与通用维护

## 保护对象

当前为小规模自托管版本。每个控制台只有一个管理员。管理员密钥为 32 个随机字节的文本编码，以 Argon2id 验证。服务器同时要求动态验证码。管理会话只在内存中，Cookie 仅限 HTTPS，启用 HttpOnly、SameSite=Strict。空闲 20 分钟或总计 8 小时后失效，重启也会失效。页面写操作校验来源与会话防伪值。

登录尝试在内存中按来源和整体限速。应用直接终止 TLS，不信任浏览器提交的代理来源头。在服务前再加反向代理会改变地址识别、证书验证和限速行为，现有配置没有覆盖这种部署。宿主机、SSH 认证、防火墙、系统更新和物理访问仍需单独管理。

| 文件 | 敏感性与用途 |
| --- | --- |
| `auth.json` | 管理密钥的验证信息与可选动态口令种子。仅服务账户可读 |
| `state.json` | 策略、最近记录、授权摘要、计量、配对后的站点设备秘密。不得添加到源控或公共备份 |
| `tls.pem`、`acme/` | 局域网私钥，或公网证书、账户密钥和签发缓存 |
| `fetch.sock` | 仅限本机同一用户。持有访问权限的进程可选择已开放的逻辑位置 |
| `workload.sock` | 站点可选的单应用接入。拥有套接字的访问权就能使用当前选中的应用授权，请保持私有 |
| 客户端文件 | curl、Mihomo 和 Shadowrocket 文件含明文应用凭据。只能交由预期使用者读取，建议专用本地目录 0700、文件 0600 |
| 手机单次导入链接 | 链接中的短期令牌可领取配置。不得转发、记录在请求日志或经第三方预览服务打开 |
| 外部地址文件与网关摘要 | 只允许受信任的发布者写，文件模式 `0600` 或仅指定组可读的 `0640`。不要向服务开放其他文件 |
| 交接目录 | 明文初始管理密钥、可选验证器二维码或公开叶证书。核验后拆分保管并清理临时副本 |

持久化操作记录不含业务正文、原始登录密钥或完整访问 URL。运行时仍会处理连接来源、站点标识、服务名称和时间，短时单次交付还会在内存中暂存应用密钥。操作系统、DNS 服务、证书机构及自有后端可能各自保留记录。若有独立访问日志、错误跟踪或备份工具，避免收集含令牌的请求路径、授权头、配置下载内容和二维码。

## 代理使用者与管理者

HTTPS 的应用连接会暴露目标主机名、连接时间和流量大小给处理它的服务。代理不会验证加密通道内部的路径、请求方法或字段。对多租户站点，按请求主机名选择一个地址也不能证明加密连接内部的站点身份。使用可信客户端、核验目标证书，仅登记能接受这些限制的服务。应用持有人的 Cookie 和上传数据仍会到达目标站点。

服务器向外部 CONNECT 上游传递数字目标地址和端口。优先使用 `transport=tls`，它要求 TLS 1.3 并核对上游证书。**仅源 IP 授权的 `transport=ip` 不会加密代理握手，也不能验证上游身份。** 链路参与方能观察或干扰这段明文握手。两种方式都不能替代客户端对业务站点的证书验证。风险、审批与数据范围见[网络出口](docs/upstreams.md)。

应用凭据、站点配对、管理员会话必须分开保管。常规订阅更新在 HTTPS 上使用应用独立的 HTTP Basic 凭据。不要把密码放入网址。手机单次领取使用另一种短期令牌，应像密码一样保管。链接到期或重启服务无法收回已经下载的配置。详见[配置交付](docs/web.md)。

## 凭据或授权出现异常

| 情况 | 先限制影响 | 恢复前再确认 |
| --- | --- | --- |
| 链接被转发、手机遗失、配置进入共享目录 | 在签发端撤销该应用，或在仍可控时换密钥 | 旧凭据不能下载更新或建立新连接。移除终端旧文件和同步副本 |
| 站点配对凭据泄露 | 在服务器撤销设备授权，再解除站点绑定 | 检查其他位置、配对和应用授权，按需重新签发 |
| 上游地址或审批可疑 | 先停用出口。需要阻止该端口的某个域名时，再将其明确拒绝 | 已固定直连或其他出口的应用不会因单个出口停用而停止。核对全部相关选择后再启用 |
| 管理员密钥或验证码种子泄露 | 限制管理入口，停机重置管理员凭据 | 核对已签发的设备和应用、规则、上游审批、证书与备份。重置管理员不会撤销其他凭据 |

一份应用凭据只在签发它的实例上撤销。管理员退出登录、本机解除分配、删除下载文件都不能代替撤销。正在使用的连接会在复核时停止，已经送达的数据不能收回。

## 升级与备份

从 0.3 迁移、移除旧出口及恢复整套旧状态前，先阅读[升级与回退](docs/upgrade.md)。

1. 记录当前程序摘要、版本、配置和证书指纹。先在独立临时目录运行 `make check` 和 `make smoke`。
2. 停止角色服务。把配置、完整私有状态、对应可执行程序和服务单元放入加密备份，限制恢复权限。不要只复制一个 JSON 文件。旧状态可能包含已撤销凭据或较低的已用额度。
3. 用新程序的 `validate` 检查实际配置。替换前保留可回滚的旧程序，保持所有者和权限。启动后检查 HTTPS、匿名拒绝、授权请求、撤销及拒绝案例。
4. 版本不兼容时先恢复原程序和匹配状态。恢复陈旧授权前，应隔离外部访问并重新核对凭据、已使用额度和时钟。不能用自动删除状态解决错误。

## 恢复管理员与局域网证书

先停服务，以服务账户在其有权限的私有目录操作。以下是站点示例。服务器端路径不同，凭据重置过程相同。每次交接选一个全新目录。不要让服务进程和恢复程序同时写同一状态目录。

```sh
umask 077
state="$HOME/.local/share/pathloom/site"
cfg="$HOME/.config/pathloom/site.json"
systemctl --user stop pathloom-site
"$HOME/.local/bin/pathloom" reset-admin -state "$state" -config "$cfg" -bundle "$HOME/pathloom-reset"
systemctl --user start pathloom-site
```

`reset-admin` 轮换管理凭据，保留设备与应用授权。若怀疑整个服务账户受损，单独重置管理密钥不够，需要从可信环境重新发放设备凭据。

```sh
systemctl --user stop pathloom-site
"$HOME/.local/bin/pathloom" renew-local -state "$state" -config "$cfg" -bundle "$HOME/pathloom-renewal"
systemctl --user start pathloom-site
```

`renew-local` 只用于局域网或本地测试。它会生成新密钥对和新叶证书，保持原策略、额度、绑定与管理员验证信息不变。通过可信渠道重新分发新证书并核对指纹。公网使用 ACME 自动续期，仍需关注签发限制、DNS 和到期时间。

## 反馈问题

通过[许可文件](LICENSE)列出的维护者信息获取联系途径。公开内容仅包含自建演示环境的版本、去标识的错误类别和必要复现条件。不要粘贴管理密钥、二维码、真实服务名、私钥、状态文件、完整请求、可用配对码、手机单次地址、上游地址、应用配置或个人数据。
