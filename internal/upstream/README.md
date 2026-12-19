# 受限的 HTTPS 上游客户端

默认接口为已经获准的开发服务建立一条经验证的 HTTPS 代理连接。它不监听端口、不接受目标 URL，也不管理代理账户。由调用端先核对操作者、设备、逻辑端口、域名、许可期限和余量，选择一个经过核验的目标 IP 和一个已批准的上游。目标端口固定为 TCP 443。

## 默认 TLS 接口的集成约定

| 接口 | 输入和结果 |
| --- | --- |
| `Config{Provider, Endpoint}` | 非密配置。`Provider` 取 `ProxySeller`、`Webshare` 或 `Generic`，对应 `proxy-seller`、`webshare` 和 `generic`。`Endpoint` 仅接受 HTTPS 源地址，主机为小写 ASCII 完整域名或规范公网 IP，可指定端口，默认 443。不可夹带路径、认证信息、查询或片段。 |
| `Config.Validate()` | 仅检查格式和地址字面量。不会进行解析、联网或凭据验证。 |
| `Credentials{Username, Password}` | 两个值均为空时，适用于已明确批准、无需发送代理凭据的方式。使用账号时两项都要提供，分别为 1 至 256 个可见 ASCII 字符，用户名不含冒号。调用端从受限的私有凭据存储取值，再显式构造该对象。 |
| `Credentials.Validate()` | 检查完整性和字符范围。意外缺失的密码必须在调用端按配置的认证模式拒绝。凭据字段不参与 JSON 输出，对此类型直接执行 JSON 反序列化会报错，以防静默变为空凭据。 |
| `AllowedDestination(ip)` | 检查 IP 地址类别。仅此检查无法证明服务归属和访问授权。 |
| `Dial(ctx, cfg, creds, target)` | `target` 是调用端已经核验的 `netip.Addr`。成功返回 `net.Conn`，失败返回固定错误类别，不提供备用连接。 |
| `Probe(ctx, cfg, target)` | 限用于已明确批准的自有服务。沿用同一套验证，永不携带认证头。若 CONNECT 被接受，立即关闭，不发送业务数据。会产生实际的连接请求并向上游披露目标 IP。不能据此证明目标证书有效、业务响应正常、服务商账单状态或出口稳定性。 |

**提供方名称只标识配置格式。** 在默认接口中，三个标签遵循同一份协议，不携带默认地址、端口清单、账户或自动选择逻辑。需要运营者确认所用端点允许该服务用途，并实际提供加密到代理的 TLS 连接、可信证书和数字目标的 CONNECT。只能用明文 HTTP 连接的端点会被拒绝，即使没有填写口令也不会自动切换传输方式。

核对时，[Proxy-Seller 的产品说明](https://proxy-seller.com/static-residential-proxies/)和 [Webshare 的连接说明](https://apidocs.webshare.io/proxy-connection)列出认证方式。两者的公开示例中都能看到用 HTTP 代理访问 HTTPS 目标的情形。[Proxy-Seller 的协议说明](https://proxy-seller.com/blog/what-is-an-http-proxy-http-proxy-meaning-and-functions/)描述了 CONNECT 后的端到端加密。仅凭“支持 HTTPS”字样无法确认到代理的那一段是否先做 TLS。[Webshare 的错误分类](https://help.webshare.io/en/articles/8570214-what-are-the-configuration-errors)还记录了按目标和代理类型施加的连接限制。**本包的合成测试不能证明具体产品或端口的互通性。**

## 默认接口的连接决策

1. 拒绝无效的配置、非安全协议、不完整凭据以及不能作为公开目标的地址。端点为域名时，只做一次上游主机名解析，检查返回的全部地址。任意一个不合规即拒绝。合法集合内按地址顺序固定选一个，向这个数字地址发起一次建连。DNS 答案后续发生变化时，新连接可能选择不同的地址，不能把这种选择当成固定出口承诺。
2. 地址判断以 Go 的 [netip 地址语义](https://pkg.go.dev/net/netip#Addr.IsGlobalUnicast) 为基础，附加限制依据 [IANA 的 IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/iana-ipv4-special-registry.xhtml)、[IPv6 特殊用途登记表](https://www.iana.org/assignments/iana-ipv6-special-registry/iana-ipv6-special-registry.xhtml)与 [IPv6 地址空间](https://www.iana.org/assignments/ipv6-address-space/ipv6-address-space.xhtml)。范围较保守。调用端仍须校验完整目标解析集合并锁定获准服务，不能把任意外部输入变成可拨号地址。
3. 对上游要求 TLS 1.3，使用系统信任根和配置中给出的真实主机验证证书。域名按本名设置 SNI，IP 按地址证书验证。[Go TLS 文档](https://pkg.go.dev/crypto/tls#Config)说明了二者差别。没有替代名称或跳过校验选项。
4. 只有代理 TLS 握手成功后，才构造新的 HTTP/1.1 CONNECT。仅在明确提供凭据时发送代理专用的 Basic 认证头。客户端 Cookie、业务认证、浏览器信息、业务 URL 和原始请求头均不参与构造。参见 [RFC 7617](https://datatracker.ietf.org/doc/html/rfc7617) 和 [RFC 9110 的 CONNECT 语义](https://datatracker.ietf.org/doc/html/rfc9110#section-9.3.6)。
5. 连接建立共用 10 秒预算，调用端可指定更早的取消或截止时间。解析的响应头最多 16 KiB 和 64 行，单行至多 8 KiB。只接受 HTTP/1.1 的 200，拒绝矛盾的长度字段、升级、重定向和关闭指示。与成功响应同时到达的首批隧道数据会保留给调用者。认证失败、超时或不兼容时不重新发送，不改走其他端点，也不直接连接目标。
6. 调用者接管连接后负责读写时限、撤销、额度、停机回收和业务端独立 TLS 身份验证。上游 CONNECT 成功不能证明隧道内具体站点和路径已获授权。宿主必须另外核对自有服务归属，并在业务端执行权限检查。不要向未受控客户端开放共享后端。

## 单独的来源地址授权接口

[DialIPAuthorized](ip_authorized.go) 只用于事先登记并获授权的只读技术资料服务。默认的 `Config.Validate`、`Dial` 和 `Probe` 都不会调用它。TLS 入口失败时，调用方不能把该接口作为候选重试路径。

```go
func DialIPAuthorized(ctx context.Context, provider string, endpoint netip.AddrPort, acknowledged bool, target netip.Addr) (net.Conn, error)
```

- 调用端需要在受信的管理配置中确认服务商、唯一固定端点、资料服务、用途、有效期、设备权限和针对该端点的明确风险确认。若端点或用途变化，需重新确认。不得从普通业务请求接收这些权限设置。函数签名本身不能判断账户所有权、端点属于谁或是否完成了用户授权。
- `acknowledged` 默认值为 false，缺少确认返回 `ErrInsecure`。提供方仅接受 `ProxySeller` 与 `Webshare`。端点限明确的公网 IPv4 和非零端口。目标限获准的公网数字地址，端口始终为 443。两者均拒绝特殊用途地址与已绑定到本机接口的地址。连接前在进程内比对，不存储地址列表，接口查询失败则拒绝。仅靠接口信息无法确定未绑定在本机的 NAT 公网映射，管理端也须排除这类自引用地址。
- 只尝试一次，不接受代理用户名、口令、认证头、域名或 URL。代理要求额外认证时返回 `ErrAuth` 并停止。此接口没有自动检测、备用地址或认证重试。
- 仅当此接口明确选择 Webshare 时，兼容带空行且无任何头字段的 HTTP/1.0 200 响应。附加头字段、其他状态码或未经选择的传输方式不能使用这个分支。[协议兼容性测试](compatible_test.go)同时覆盖了拒绝案例。该兼容范围不改变目标 TLS 证书校验。
- **外层传输未加密，也无法认证代理身份。** 路径上的观察者可以看见目标 IP、端口、时间和流量规模，并可能篡改连接协商。后续业务 TLS 的握手还可能暴露服务名称。200 只证明返回了接受连接的响应。上层必须在发送任何业务数据前，使用原始已批准的服务名独立建立并验证 HTTPS。调用者还要固定允许读取的资源和方法，禁止跳转扩大访问范围。不要把字节流交给缺少上述约束的任意程序。
- [合成用例](ip_authorized_test.go)仅使用内存管道和模拟的接口地址，验证拒绝条件、单次连接、无认证头、取消和由上层完成 TLS 身份校验的固定资料读取。这组单元测试不接触真实服务商。此项单独运行可使用 `GOPROXY=off go test -run '^TestIPAuthorized' ./internal/upstream`。

## 固定自检

[CheckOwnService](own_service.go) 只检查当前管理服务自身的 HTTPS 健康页。它会发起真实连接，应由有权操作该部署的管理员明确触发，禁止将它作为自动探测、选路或重试逻辑。

```go
func CheckOwnService(ctx context.Context, cfg Config, ipMode bool, acknowledged bool, owner string) error
```

- `owner` 只能来自受信管理部署中登记的公开 DNS 主机名。普通请求不得自行填写名称、端口或路径。所有解析结果都必须为允许的公网地址，且实际绑定到当前服务可见的本机接口。NAT 映射、独立前端或共享入口可能无法满足这个条件，无法核实时拒绝。
- `ipMode` 为 false 时沿用默认 HTTPS 代理语法。为 true 时，端点必须是规范的公网 IPv4 和显式非零端口组成的地址，不带协议前缀。此时必须提供对应端点的元数据风险确认。两种模式都不接收或发送认证信息。
- 自检仅选择一个已核对的本机目标地址，以 443 为唯一目标端口。成功建立代理连接后，使用原始服务名进行 TLS 1.3 证书验证与 SNI，向服务发出一次 HTTP/1.1 的 `GET /healthz`。目标响应头和正文共限 8192 字节，须为 200、长度确定的 JSON，正文精确为 `{"ok":true}`，允许末尾一个换行。不接收跳转、不尝试备用连接。检查完成后关闭连接，调用者只能取得成功或固定的错误类别。
- 自检与普通转发分离。通过仅代表本次自有健康页可达，不能证明任何其他服务可用，也不会放宽普通接口的本机地址限制。[自检用例](own_service_test.go)仅用模拟接口、合成解析结果、临时证书和内存管道验证两种模式。

## 失败分类

| 错误 | 处理 |
| --- | --- |
| `ErrConfig`、`ErrInsecure`、`ErrTarget`、`ErrCredentials` | 本地拒绝，检查受信配置、地址或认证方式。 |
| `ErrTLS`、`ErrProtocol` | 对端身份、TLS 或协议不符合要求。保持拒绝，核对端点和证书用途。 |
| `ErrAuth`、`ErrDenied`、`ErrQuota` | 上游拒绝认证、拒绝目标或返回频率与额度限制。不能据此判定本地用户的管理登录失效，也不能据此推断实际剩余额度。 |
| `ErrTimeout`、`context.Canceled`、`ErrUnavailable` | 到达时限、调用方取消或连接不可用。错误不带网络地址、代理口令或上游返回的诊断文本。 |

调用端应按错误类别记录最少信息，避免打印原始配置、凭据、连接对象、请求头或完整地址。即使连接对象的读写错误已做脱敏，标准 `net.Conn` 地址接口仍能提供网络地址。

## 本地测试

在仓库根目录运行。测试为临时证书创建短暂的本机回环 TLS 端点。域名解析使用合成替身，数字目标只作为测试数据传递，测试端不会转发任何目标连接。生产路径不接受临时测试信任池或拨号替身。

```sh
GOPROXY=off go test -count=1 -cover ./internal/upstream
GOPROXY=off go test -race -shuffle=on ./internal/upstream
GOPROXY=off go vet ./internal/upstream
```

[配置测试](config_test.go)覆盖格式、地址范围、凭据脱敏、混合解析结果和单次选择。[连接测试](client_test.go)覆盖三种标签、IPv4 与 IPv6 目标格式、验证失败时不发送凭据、无认证检查、缓冲数据保留、取消与超时、错误分类及响应边界。
