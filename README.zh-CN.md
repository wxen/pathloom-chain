# Pathloom Chain

[English](README.md) · [下载 0.7.0](https://github.com/wxen/pathloom-chain/releases/tag/v0.7.0) · [部署](docs/nodes.zh-CN.md) · [开发者接入](#开发者接入) · [授权方案](LICENSING.md)

**为每台设备和每个应用独立分配网络策略。** 在 Linux 服务器上管理可编辑规则、出口、授权、订阅和用量。每份凭据可独立设置有效期、带宽、并发和流量上限。只有一台电脑或手机，也能直接使用服务器。

![桌面控制台中的节点式策略编辑器](docs/screens/policy-desktop-zh.png)

## 在手机上管理

访问自己的 HTTPS 域名下的 `/nodes`。使用对应服务器的管理员密钥和验证器当期六位码登录，每个动态码只能使用一次。打开 `/lan` 查看已登记的局域网。家庭网关主动向外连接，家中无需开放管理端口。发布前可以在手机上核对端口、规则差异和版本。

<p align="center">
  <img src="docs/screens/overview-phone-zh.png" width="31%" alt="手机端节点用量和出口概览">
  <img src="docs/screens/lan-phone-zh.png" width="31%" alt="手机端局域网网关与活动端口">
  <img src="docs/screens/lan-review-phone-zh.png" width="31%" alt="发布前复核多端口变更">
</p>

*采用合成数据，手机视口为 393 × 852 CSS 像素。[更多中英文界面](docs/screens/README.md)。*

## 选择使用范围

| 需求 | 使用入口 | 配置要点 |
| --- | --- | --- |
| 只让某个 API 或远程 MCP 使用指定线路 | [请求代理 SDK](sdk/request-proxy/README.zh-CN.md) | 单独填写 HTTPS 代理 URL，与业务密钥分离 |
| 电脑或手机接入 | [设备授权](docs/nodes.zh-CN.md) | 每台设备单独签发，导出 Mihomo、Shadowrocket 或节点列表 |
| 管理多种出口 | [网络出口](docs/upstreams.md) · [固定 ISP](docs/oxylabs.zh-CN.md) | 可选择服务器直出、Proxy-Seller、Webshare、Oxylabs 或其他支持的 HTTPS 服务 |
| 设备使用固定公网 IPv4 | [Pathloom IPv4](ipv4/README.zh-CN.md) | 通过 WireGuard 使用服务器地址。若要每台设备独占公网地址，需要供应商实际分配更多 IP |
| 限时发布自己的服务 | [网关说明](ipv4/GATEWAY.zh-CN.md) | 先批准设备、协议、端口和来源，再明确开放时段。默认关闭 |
| 使用现有有线网络 | [Pathloom Guard](https://github.com/wxen/pathloom-guard) · [远程管理](docs/lan.zh-CN.md) | 先配对本地控制台，再登记策略。保存草案后另行发布 |

## 下载及部署

| 文件 | 内容 |
| --- | --- |
| Linux 服务器 [x86-64](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/pathloom-chain-v0.7.0-linux-amd64.tar.gz) · [ARM64](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/pathloom-chain-v0.7.0-linux-arm64.tar.gz) | 服务程序、离线诊断、内嵌网页、部署工具、配置示例、中英文文档和许可 |
| [IPv4 工具与 SDK](https://github.com/wxen/pathloom-chain/releases/tag/v0.7.0) | Linux、macOS、Windows 各提供 x86-64、ARM64 包。手机使用 WireGuard 官方客户端 |
| [SHA-256 清单](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/SHA256SUMS) | 下载后从可信来源核对文件摘要 |

1. 用普通用户在空的私有目录解压。先阅读[部署步骤](docs/nodes.zh-CN.md)。
2. 准备 HTTPS 域名、独立设备端口、低权限服务账户、管理员资料和受保护的节点存储。凭据放在仓库之外。
3. 建立出口并检查自有目标。可以使用图形界面或文本规则。只允许少数服务时使用明确的允许项，最后写 `MATCH,REJECT`。
4. 为每台设备或应用分别签发凭据并私下交付。撤销订阅只会阻止以后下载。要停用已导入的配置，需暂停或撤销对应凭据。

指定路径不可用时，服务端保留规则。客户端自己的 DNS、局域网例外及未交给客户端的流量需要单独核对。可查看[所有者、操作员和只读成员](docs/access.zh-CN.md)的权限差异。涉及大文件时建议先读[流量口径](docs/transfer-cost.md#核对实际转发成本)。

## 开发者接入

| 方向 | 接口 |
| --- | --- |
| 可选代理、JSON、流式响应、远程 MCP | [Node.js 和 TypeScript](sdk/request-proxy/README.zh-CN.md) · [npm 安装包](https://github.com/wxen/pathloom-chain/releases/download/v0.7.0/pathloom-request-proxy-0.1.0.tgz) |
| 公网 IPv4 设备登记、撤回与网关配置 | [Go SDK](ipv4/SDK.md) · [Node.js 和 TypeScript SDK](ipv4/sdk/README.zh-CN.md) |
| 从远程站点读取状态和复核端口策略 | [消息结构](lanlink/protocol.go) · [局域网登记](docs/lan.zh-CN.md) |
| 诊断残留代理设置、线路和本地服务依赖 | [离线工具](compatibility/README.md) |

公网 IPv4 使用单独的本地命令行和设备登记表。网页控制台管理代理凭据。IPv4 工具不代购地址，不默认开启 VPN 或公开应用端口。请阅读[安全边界](SECURITY.md)及[升级与回退](docs/upgrade.md)。

## 源码构建

```sh
go mod download
make build
make test
python3 -IBS scripts/package.py
```

建议 Go 1.26 或更新版本，打包使用 Python 3.12 或更新版本。需要已提交且干净的工作树以及未使用的输出目录。[开发说明](docs/developer-start.zh-CN.md)包含经典管理端、回环演练与构建流程。

## 授权

[Pathloom 非商业许可 1.0](LICENSE)允许个人自用、非商业内部使用、二次开发与按条款免费分享。商用、转售、对外运营、收费或分摊运营成本须事先取得 [wxen](https://github.com/wxen) 的书面授权。[详细方案](LICENSING.md) · [第三方许可](third_party/README.md) · [版本记录](CHANGELOG.md)
