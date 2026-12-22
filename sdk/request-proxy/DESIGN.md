# Request Proxy transport

[English guide](README.md) · [中文接入](README.zh-CN.md) · [Configuration schema](service.schema.json)

## Decision

The `proxy` field is a secret HTTPS proxy URL. This leverages the existing [HTTP CONNECT method](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6) and [HTTP Basic authentication](https://www.rfc-editor.org/rfc/rfc7617.html). Basic encoding supplies no confidentiality on its own. This SDK requires a verified outer TLS connection and a separate verified inner TLS connection.

```text
Trusted local application
   │  verified HTTPS, CONNECT host:port, Proxy-Authorization
   ▼
Pathloom node  ── authenticate client, apply grant and egress policy
   │  TCP stream with the service's end-to-end TLS connection
   ▼
HTTPS service  ── application API key or MCP access token
```

A single field keeps configuration small. Separate clients sharing the same process can have different routes without changing global environment or the system proxy. The operator controls the node's downstream decisions. The SDK does not interpret a credential label as an upstream selector.

### Where the boundaries lie

1. Resolve and authenticate the proxy, then send CONNECT. The proxy can see the target hostname, port, client address, timing and volume. The application passes the target hostname to CONNECT. Other processes, OS networking and user-supplied libraries are outside this scope.
2. After proxy acceptance, verify the service certificate against the *service* host. Only the application origin receives application headers and body. Do not import a proxy CA into the service trust store. For private test servers, the library accepts separate trusted PEM strings in code via `proxyCA` and `originCA`. The UI schema excludes these advanced inputs. Production public certificates normally require neither.
3. The application sets one HTTPS origin at construction. Requests can use other paths on that origin. A service spanning multiple accounts or tenants on the same hostname still needs application-side authorization. All standard HTTP redirects are refused. Cross-origin authentication and OAuth discovery require a separately approved client.
4. The HTTP proxy mode supports TCP. The current Pathloom API grant expects a supported HTTPS destination, normally a DNS hostname on port 443. A custom port in a URL does not imply server permission. This transport does not handle arbitrary UDP, a browser's ambient traffic, local stdio or VPN routing.
5. The SDK does not change the OS route or another process's proxy settings. OS VPN/TUN rules still govern the connection to the node. For direct mode the SDK connects over the existing OS route. A configured proxy never selects direct mode after any error. The SDK does not initiate retries to alternate routes. Libraries layered on top may have their own same-route retry and reconnection behavior. Do not replay state-changing requests automatically.
6. Secrets remain in memory for as long as required by the HTTP implementation. Never enable raw HTTP tracing, memory dumps or unrestricted request serialization around user credentials. Distinguish per-client limits and expiry at the console from application timeouts. A failed request costs no additional direct attempt, but partially transferred data can count against the grant.

## Integration contract

| Input | Accepted value |
| --- | --- |
| Destination | Trusted HTTPS URL supplied by the provider configuration |
| Proxy | `https://CLIENT_ID:CLIENT_SECRET@gateway.example:443` or one local secret reference |
| Credentials | Both tokens must use the Pathloom base64url-safe alphabet. The formatted Basic value is bounded to meet the existing proxy header size. URL escaping and free-form user/password schemes are outside this profile. |
| Scope | A new client and isolated pool per configured service and grant, at most eight active origin connections for each pool |
| Deadline | Total per request including body. Earlier user cancellation and lower-layer socket deadlines may end it sooner. |
| Session | Call `close()` when the integration is disabled, its address or credential changes or the application exits. |
| API key | Provider-specific header on the inner request. No model secrets in proxy settings or URLs. |
| Error reporting | Only allowlisted `code` and optional numeric `status` at the SDK boundary. Distinguish proxy denials from origin denials. |

File references and environment variable names come only from the local owner or the trusted settings process. Do not accept them as parameters from a remote tool or model. Store user-entered URLs behind an OS-backed secret reference when possible. Do not copy them into browser storage, webviews, sync settings or support bundles. Directory permissions do not replace a trusted host, secure backups or review of inherited ACLs.

Transport implementation uses [Node fetch with its own dispatcher](https://nodejs.org/api/globals.html#custom-dispatcher) and [Undici ProxyAgent](https://github.com/nodejs/undici/blob/v7.30.5/docs/docs/api/ProxyAgent.md). A small pool adapter ensures the CONNECT authority and Host match including the port and exposes the numeric rejection status. [eventsource-parser](https://github.com/rexxars/eventsource-parser) handles streamed text framing. For [MCP Streamable HTTP](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports) the official TypeScript SDK retains its protocol and session handling.

An application written in another language can use a maintained HTTPS proxy transport such as [Go net/http](https://pkg.go.dev/net/http#Transport) configured per client. Preserve both certificate checks, separate application and proxy authentication, refuse credential-bearing redirects and check the upstream route on a fixture before deployment. Other languages are not covered by this package's executable tests.

## Chinese implementation notes

在模型 URL、模型密钥和 MCP 服务地址旁增加一个可空的“代理”字段。输入控件用密码样式，保存后只显示凭据备注和状态。桌面界面把秘密交给可信本地进程，云端同步和日志只保留引用。用户主动清空才恢复不额外使用代理的方式。读取失败时保留原有选择并提示检查。

- 目标 URL 对应模型或 MCP 服务。代理字段对应控制台签发的 HTTPS 代理地址，每个凭据的出口方式、期限、配额和速率由服务器决定。
- 外层 TLS 验证代理，再发送 CONNECT 与代理授权。内层 TLS 由原应用再验证最终网站。代理知道连接目标、端口、时间和用量。不要在代理地址里放模型密钥。
- 每个服务加凭据单独创建客户端。只允许同一 HTTPS 来源，拒绝跳转。若登录服务和业务服务跨来源，需要单独审核。文件和环境变量名称只能由可信本地程序选择。
- 关闭客户端、终止 MCP 会话、撤销服务器凭据和删除本地文件是不同操作。测试结束后默认只关闭网络会话，不撤销持久授权。需要收回凭据时由有权的管理员在服务器执行。
- 现有系统 VPN、TUN 或防火墙依然有效。该字段只作用于被显式交给此客户端的 HTTP 请求，无法约束其他进程。与外层应用整合时，失败不可改为直接重发，尤其要避免重复提交计费请求。
- SDK 封装的错误可以使用 `code`、`status` 和 `describe("zh-CN")`。若直接使用 `fetch` 读取响应流，业务正文、响应头、底层流异常和其他 SDK 的异常仍应按敏感内容处理。
