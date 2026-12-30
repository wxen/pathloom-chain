# 分流兼容性与离线检查

[English](README.md) · [Chain 项目介绍](../README.zh-CN.md) · [精确主机目录](catalog.json)

`pathloom-check` 是独立本地工具，按授权生成范围受限的分流模板，并评估单条既定路径的检查结果。它不会读取正在运行的客户端配置、连接网络、修改规则或启动监听。其他程序可使用 Go 包提供的 `Catalog`、`Export`、`Required`、`Decode` 和 `Assess`。

按[项目构建要求](../README.md)在仓库根目录执行一次以下命令。请在本机保留可执行文件和本说明。服务端主程序未内置此命令。

```sh
go build -trimpath -o bin/pathloom-check ./cmd/pathloom-check
bin/pathloom-check catalog
go test ./compatibility ./cmd/pathloom-check
```

## 先明确用户同意的连接范围

打开官网、登录成功、设备在线、建立会话、持续显示和输入分别验收。向日葵支持点对点连接与服务器转发，域名清单无法涵盖所有对端和转发节点。请向厂商核对客户端、版本、角色、系统和账户权益。遇到地区或权益限制，保留原出口并向厂商申请复核。[向日葵远程流畅度指南](https://service.oray.com/question/16055.html)

同意走本地出口后，目标可能看到本地公网来源。规则还会影响**所有使用相同主机名、协议和目标端口的应用**。需由设备使用人逐项确认。默认不选任何组。使用候选组前，需要独立核对所用版本的每个主机名和协议。

| 服务组 | 协议 | 可确认的范围 |
| --- | --- | --- |
| `sunlogin-site` | TCP 443 | 仅[向日葵官网](https://sunlogin.oray.com/) |
| `sunlogin-login` | TCP 443 | 厂商把 `client.oray.net` 列为登录排障目标。此项不能证明会话可用。[被控端登录常见问题](https://service.oray.com/question/831.html) |
| `sunlogin-control`、`sunlogin-biz` | TCP 443 | 两组独立的候选控制依赖。厂商 Windows 排障文章提及 `slapi.oray.net`，不足以证明各系统或所有协议都适用。[厂商排障说明](https://sunlogin.oray.com/news/53613.html) |
| `sunlogin-session-tcp`、`sunlogin-session-udp` | TCP 443 或 UDP 4118 | 不同版本可能使用不同会话节点。两组仅各自启用列出的协议，需分别核对主机和端口。 |

候选组供核对使用。上述厂商页面没有给出完整清单，也未逐项证实所有候选主机和端口。完整的精确名称见[目录](catalog.json)。不要从父域、共享地址或编号规律推导额外放行范围。导出器无需开放入站端口。

### 独立选择编程助手

以下六组只匹配精确主机的 TCP 443。地区标识描述适用的客户端版本。不同版本、地区、API 路径和其他应用可能共用同一主机。导出前请与使用人核对选中的主机。共用主机提示写入标准错误，重定向到文件的标准输出只含可导入内容。每组独立选择，不会自动加入关联产品。

| 服务组 | 精确主机 | 厂商依据 |
| --- | --- | --- |
| `workbuddy-cn` | `workbuddy.cn`、`www.workbuddy.cn` | [WorkBuddy 浏览器登录](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Installation-Win-Guide) |
| `tencent-copilot-cn` | `copilot.tencent.com`、`api.copilot.tencent.com`、`copilot-invite.tencent.com` | [腾讯企业服务](https://cloud.tencent.com/document/product/1831/134363)和 [CodeBuddy](https://www.codebuddy.cn/docs/ide/Getting-Started/Upgrade-5.0) 有共用接口。 |
| `trae-cn` | `trae.cn`、`www.trae.cn`、`api.trae.cn`、`lf-cdn.trae.com.cn` | [中国大陆版登录](https://docs.trae.cn/enterprise_login-failure?lang=zh)及[厂商技术支持说明](https://forum.trae.cn/t/topic/2564) |
| `deepseek-harness` | `platform.deepseek.com`、`harness.deepseek.com`、`api.deepseek.com` | [Harness 默认服务](https://github.com/deepseek-ai/deepseek-harness/blob/c66d0951286d8351e85186dc50d660ae2703ba4c/packages/account/deepseek-account/README.zh.md#L57-L78)包含[共用 API](https://api-docs.deepseek.com/zh-cn/)。 |
| `kimi-code-cn` | `api.kimi.com`、`auth.kimi.com`、`code.kimi.com` | [会员接口与认证](https://www.kimi.com/code/docs/kimi-code-cli/configuration/env-vars.html)、[桌面下载](https://www.kimi.com/help/kimi-code/desktop-getting-started)。认证和下载主机可能跨地区使用。 |
| `moonshot-metered-cn` | `api.moonshot.cn` | [按量开放平台](https://www.kimi.com/help/kimi-code/faq)与 Kimi Code 会员服务独立。 |

仅需要 Kimi Code 的 API 时，指定一个主机即可排除登录、下载及按量平台。

```sh
bin/pathloom-check export -format mihomo -groups kimi-code-cn -hosts api.kimi.com -allow-local
```

## 为局域网客户端导出规则

```sh
bin/pathloom-check export -format mihomo -groups sunlogin-login -allow-local
```

生成的是[现有 YAML 规则列表的条目](examples/login-only.mihomo.txt)。把条目插入 `rules:` 下，放在必须遵守的拒绝规则之后、宽泛匹配之前，保留最后的默认动作。每条用 `AND` 同时限定精确的 `DOMAIN`、`NETWORK` 和 `DST-PORT`。`DIRECT` 指客户端可用的网络，外部网关仍可继续分流。先核对安装的引擎是否支持逻辑匹配。[Mihomo 规则语法](https://wiki.metacubex.one/config/rules/)

只需要一个已确认的候选主机时，可用 `-hosts` 收窄服务组。请在核实主机、端口与方向后再提供第二项确认。

```sh
bin/pathloom-check export -format mihomo -groups sunlogin-control \
  -hosts slapi.oray.net -allow-local -confirm-candidates
```

组和主机名都用英文逗号分隔。省略 `-hosts` 会选中指定组内全部主机。空筛选、未知或重复名称、不支持的格式、组内没有任何匹配、缺少必要确认，均会拒绝整次导出。Mihomo 片段不附加默认出口或回退组。仅有数字地址、无法识别主机名的连接可能无法匹配。保留原动作并核对客户端行为，避免扩大放行范围。此片段不能单独作为完整配置安装。

### Classic 应用授权仅支持 TCP 443

以下两项配合使用，限于**新建的独立 Classic 站点策略**。[Classic 应用接入](../docs/web.md)只接受显式交付的 TCP 443 CONNECT 请求。把 JSON 数组用于 `web.domains`，应用授权也只授予这些名称。[完整示例策略](examples/login-only.classic.txt)以 `MATCH,REJECT` 结束。若覆盖已有共享策略，其他流量将被拒绝。请保留原有方案。两种 Classic 格式都拒绝 UDP。

```sh
bin/pathloom-check export -format domains -groups sunlogin-login -allow-local
bin/pathloom-check export -format classic -groups sunlogin-login -allow-local
```

Classic 站点由该站点建立匹配的连接。[节点管理器](../docs/nodes.zh-CN.md)的权限范围不同，`DIRECT` 在那里表示服务器直出，单独的 `DOMAIN` 也无法限制协议与端口。不要把此 Classic 输出用于节点策略。

变更客户端前，保留已验证的配置副本和独立本地管理入口，离线校验完整候选配置。在获得授权的测试中，分别核对目标主机、无关同级主机、其他端口和默认动作。建立新的受控会话并持续核对输入与画面。必要时手动恢复原副本。语法通过不等于远程访问通过。

## 控制面离线时核对原路径

```sh
bin/pathloom-check template -access gateway -exit provider -service sunlogin
bin/pathloom-check health -lang zh-CN < compatibility/examples/control-offline.json
```

模板中的 `checked` 初始为 0，所有检查初始均为未知。由可信本地采集端经标准输入提供新鲜结果。[历史样例](examples/control-offline.json)现在会按预期判断为过期，退出码为 1。不要重新标注旧观测的时间。此输入独立于 [gatewayReport](../docs/gateway.md) 与就绪许可。

单个 JSON 对象最多 4 KiB，`schema` 为 1。`checked` 为全部依据中**最早一项**的 Unix 秒时间戳。`checks` 各字段取 `pass`、`fail` 或 `unknown`，缺失也视为未知。未来时间或已满 15 秒的采样不能判定为健康。不要写入身份标识、地址、凭据、网址与会话内容。每条路径单独采集。

| 范围 | 需提供的检查项 |
| --- | --- |
| 全部路径 | `device` 终端供电与网卡，`link` 本地链路与网线，`carrier` 接入运营商上联，`daemon` 转发服务及其加载的版本，`dns` 获准解析，`control` 独立管理通道读取 |
| `access` 为 `gateway` 或 `client` | 经过独立网关时增加 `gateway`，核对实际转发能力 |
| `exit` 为 `local`、`hub` 或 `provider` | 经过服务器时增加 `hub`。交给指定上游时再增加 `provider`，核对实际分配的服务 |
| 全部业务 | `tcp` 连接，`tls` 证书与名称，`response` 预期应用响应，`source` 经原路径访问自有 HTTPS 测试端所核实的实际来源 |
| `service` 为 `https` 或 `sunlogin` | 向日葵增加 `entitlement` 权益、`login` 登录、`presence` 在线、`session` 建立会话与 `transfer` 持续交互。厂商明确拒绝时把权益检查记为失败，无法核实时保留未知 |

采集端需先取得检查授权，工具只评估收到的证据。只有 TCP 连接成功时，结果仍为未知。流量路径与管理通道独立判断。`healthy` 表示二者都通过，`degraded` 表示路径通过但管理受限，`failed` 表示路径检查失败，`unknown` 表示证据不足。某项检查失败本身无法证明根因。默认英文，`-lang zh-CN` 输出中文，`-lang json` 输出带双语建议的机器可读结果。退出码 0 表示健康，1 表示其他评估结果，2 表示输入或参数无效。

### 本地 API 路由

如果应用通过本地 API 路由，且目标按已确认的网关规则从家庭网络发出，可以用 `bin/pathloom-check template -access gateway -exit local -service routed-api` 生成空白模板。其他情况按实际接入方式和原出口填写。[示例](examples/router-unavailable.json)使用合成数据。工具不会读取其他应用配置或自行发送请求。

| 检查项 | 现场如何判断 |
| --- | --- |
| `localRouter` | 核对应用配置的本机入口能响应，且已选择预期供应商。路由软件的健康页只能验证这一段 |
| `outbound` | 核对应用、供应商及继承的代理设置。如指定了下一跳，确认监听归属与可用性。若已批准的方案直接使用系统网络，需核实该选择并排除残留的覆盖设置 |
| `forwarded` | 正常使用时确认一条新的、已获授权的请求经该路由成功到达预期供应商。绕开路由单独访问供应商无法证明此项。若验证会产生未经同意的调用或费用，请保留未知 |

代理转入待机前，即使没有活动连接，也要检查保存的依赖。本地路由模式和可选的出站代理是两项设置。即使本机入口和外网均正常，失效的出站地址仍可能造成 HTTP 502。修改共享设置前，先核对其他配置的依赖。不要重放用户提示词或静默换线。以上三项只记录判断结果，不保存原始 URL、密钥、提示、响应正文或请求日志。

### 手动恢复

1. 保留既定出口。链路失效可能导致超时，检查器不会轮换上游、回退到其他网络、更改规则或停止服务。
2. 管理面失联时，使用可信本地控制台，或直连显示器与键盘。核对终端和网关供电、原网线及端口、接入线路、转发服务和最后批准的版本。保留独立管理入口。
3. 分别核对服务器、实际使用的上游、授权、有效期和额度。通过原路径复核预期响应与公网来源。如确实需要更改公网来源，先取得使用人明确同意并关闭受影响的敏感应用。
4. 新建管理会话，再次执行应用检查。管理页恢复本身不足以证明转发可用。

## 扩展服务目录

在[目录](catalog.json)中按用途与协议分组。官网、登录、模型与会话分别管理。提供双语用途、精确主机名及可查的官方来源。未经确认的项标成候选。新增协议时同步完善校验、反例测试和使用说明。公开模板不含部署地址或设备标识。
