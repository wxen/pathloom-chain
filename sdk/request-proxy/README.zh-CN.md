# Request Proxy SDK 轻量网络接入

[English](README.md) · [传输设计](DESIGN.md) · [配置结构](service.schema.json)

每个模型服务或远程 MCP 服务可单独填写一个可选的 `proxy` 字段。代理地址由服务器控制台签发，模型地址和模型密钥保持各自原有用途。用户选定代理后，连接失败只返回错误，不会静默换成直连。

包名为 `@pathloom/request-proxy`，从当前源码或独立归档安装。适用于 Node.js 22.14 以上的本地后端、命令行和 Electron 主进程。采用 ESM，提供 TypeScript 声明。运行核心只依赖 Undici 和 eventsource-parser。不要在网页、渲染进程或远程提示中暴露这些凭据。

## 接入一个服务

在本目录执行下面的命令安装生产依赖。若已经交付带依赖的本机 SDK，可直接使用。

```sh
npm ci --omit=dev --ignore-scripts --no-fund --no-audit
```

```js
import { createProxyClient } from "./index.mjs"

const network = await createProxyClient({
  url: "https://api.example/v1/models",
  proxyFile: "./credentials/demo-model.proxy"
})
try {
  const result = await network.json({
    headers: { authorization: "Bearer " + modelApiKey },
    signal: AbortSignal.timeout(15_000)
  })
  useModels(result)
} finally {
  await network.close()
}
```

将演示 URL 换成获准的实际服务地址，模型密钥从应用自己的密钥存储读取。`useModels` 代表应用的后续处理。相对路径以进程工作目录为准。打包后的桌面应用请使用用户私有目录的绝对路径。

## 用户界面只需一个可选字段

对希望直接粘贴凭据的用户，配置形状如下。这里使用无效演示值。

```json
{
  "url": "https://api.example/v1/messages",
  "proxy": "https://demo:example_only@gateway.example:443"
}
```

| 字段 | 实际含义 |
| --- | --- |
| 不填写 `proxy` 或明确设为 `""` | SDK 不额外加应用代理，仍遵循系统已有路由、防火墙、DNS 和 VPN/TUN。 |
| `proxy` | 控制台颁发的完整 HTTPS 地址。凭据只使用英文字母、数字、连字符和下划线。建议首次粘贴后转入系统安全存储，界面只回显名称和状态。 |
| `proxyFile` | 单行 URL 文件，末尾可有一个换行。macOS 与 Linux 要求文件归当前用户、权限为 0600 或 0400、单硬链接、父目录私有，通常为 0700。Windows 使用环境变量或系统凭据库。 |
| `proxyEnv` | 记录保存完整代理 URL 的环境变量名称，例如 `"PATHLOOM_PROXY"`。名称以 `PATHLOOM_` 开头。 |
| `timeoutMs` | 连接到读完响应的总时限，默认 120,000 毫秒，最高 86,400,000 毫秒。长连接可单独设置。 |

三种代理来源最多选一种。文件缺失、环境变量为空、`proxy` 明确传入 `undefined`、证书错误、过期、撤销或超过配额均不会改走直连。应用不要用 `secret || ""` 吞掉凭据读取错误。独立代理不会修改系统全局网络，也不会绕开计算机本身已经存在的网络路由。服务器决定出口和规则，客户端不得自行指定上游代理账号。

## 本机授权文件

下表仅使用合成示例。检查命令使用本地文件名，去掉扩展名后的部分最多 48 个字符，以小写字母开头，允许小写字母、数字和连字符。文件本身属于敏感凭据，源码与发布包均不包含真实凭据或接收人信息。只复制名称无法建立连接。

| 备注 | 凭据路径 | 自愿执行的网络检查 |
| --- | --- | --- |
| `demo-model` | `credentials/demo-model.proxy` | `node examples/probe.mjs demo-model` |
| `demo-tools` | `credentials/demo-tools.proxy` | `node examples/probe.mjs demo-tools` |
| `demo-work` | `credentials/demo-work.proxy` | `node examples/probe.mjs demo-work` |

检查命令只用指定授权访问 `https://docs.python.org/3/`。服务端需要允许该目标。成功时显示备注、HTTP 状态与到达响应头的毫秒数，失败时只显示错误码和可用的状态码。它只能证明这一次访问。节点可用、长期授权有效、所有目的地可达和公网出口地址保持不变属于不同结论。

更换代理凭据后先关闭旧客户端，再用新凭据创建客户端。需要收回访问权时在控制台撤销，删除本地文件无法撤销其他副本。

## 模型 API、SSE 与 MCP

- `network.fetch(input?, init?)` 返回标准 Response。未传入地址时使用配置的服务 URL。只接受同一 HTTPS 来源。目标服务的 401 或 429 等状态按原样交付给应用，调用方要读取或取消正文。
- `network.json(init?)` 解析成功的 JSON 响应，解码后字节上限为 8 MiB。TypeScript 可写 `network.json<ExpectedShape>()`，业务数据结构仍由调用方校验。
- `network.events(init?)` 逐个提供 SSE 事件。解析器对尚未完成的事件最多缓冲 1,048,576 个字符。应用自行判断 `[DONE]` 等业务标记。[普通请求和流式请求](examples/api.mjs)均已提供。
- 用户取消时传入 `signal`。每个服务与授权组合复用一个连接池。断开服务时执行 `await network.close()`，终止剩余请求并释放连接。

远程 MCP 使用官方 TypeScript SDK 的 Streamable HTTP 传输。此处已在开发依赖里固定版本。运行 MCP 示例或完整测试时执行 `npm ci --ignore-scripts --no-fund --no-audit`，在其他项目内引入示例则需要该项目独立安装兼容的官方 SDK。

```js
import { listTools } from "./examples/mcp.mjs"

const catalog = await listTools({
  url: "https://tools.example/mcp",
  proxyEnv: "PATHLOOM_PROXY",
  timeoutMs: 180_000
}, mcpAccessToken, signal)
```

[MCP 适配示例](examples/mcp.mjs)将 `network.fetch` 传给 `StreamableHTTPClientTransport`。只列出工具并关闭会话，不调用工具。长期使用的桌面应用应在服务断开前保留 MCP 客户端和网络连接。当前验证官方 SDK 1.32.3、协议 2025-11-25。OAuth 的其他来源需独立审核并配置。标准输入输出型 MCP 进程及其自行发起的网络请求不经过该接口。

## 错误处理与交付

`ProxyClientError.describe("zh-CN")` 返回中文提示。开发界面仅记录安全的错误类别和状态码。API 响应、MCP 依赖抛出的异常和调试工具仍可能含有敏感数据，不要记录原始对象、授权 URL、响应正文和请求头。

| 错误类别 | 含义 |
| --- | --- |
| `CONFIG`、`CREDENTIAL` | 本地配置、密钥来源、文件权限不正确。 |
| `TARGET`、`REQUEST`、`REDIRECT` | 目标或请求选项不受支持。填写最终的 HTTPS 服务地址，不跟随跳转。 |
| `PROXY` | 检查代理状态，例如 407 身份认证、403 策略拒绝、429 限额或频率。 |
| `TLS`、`NETWORK` | 证书验证或网络失败。不要关闭证书验证。 |
| `TIMEOUT`、`ABORTED`、`CLOSED` | 已超时、用户取消或客户端已关闭。 |
| `HTTP`、`FORMAT`、`LIMIT` | 目标 HTTP 错误、响应格式错误或超过大小限制。 |

```sh
npm ci --ignore-scripts --no-fund --no-audit
npm run check
python3 -I -B -S package_sdk.py --output "$HOME/.local/share/pathloom/request-proxy-export"
```

测试使用临时本机 TLS 服务与合成凭据，需要支持 `req -addext` 的 OpenSSL，不会读取任何个人授权。Python 3.10 以上版本可按固定文件清单制作 `request-proxy-sdk.zip`，并核对 SHA-256 摘要。交付时只分享该压缩包，不要分享整个本机目录。第三方依赖通过锁定版本独立安装。[Pathloom 非商业许可](LICENSE)适用于项目原创内容，第三方依赖保留自己的许可。
