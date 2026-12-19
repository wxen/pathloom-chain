# Pathloom Chain

面向小规模自托管的双端网络控制台。站点选择端口与路径，服务器管理授权、有效期和流量限额。可读取预设的自有服务，或为指定应用开放一组精确登记的 HTTPS 站点。站点与服务器之间使用 TLS 1.3。

> **实际作用范围**
>
> 只有明确交给 Pathloom 的应用连接或服务读取才经过策略。TL-SG108E 的八个位置来自接线清单，系统没有写入交换机配置，也不能从互联网连接自动识别物理端口。本项目不修改主机默认路由，不提供任意目标的公网转发。

![使用合成设备与规则的控制台示例](docs/console.png)

*图中为演示站点。部署时以配置中明确启用的位置为准。*

## 能做什么

- 在八个位置间切换，按端口保存策略，或把同一份草稿批量应用到不同站点已授权的端口。一个目标不合规时拒绝整个批次。
- 拖动条件到目标节点或用按钮编辑。支持精确域名、后缀和默认动作，导入前检查规则覆盖与格式。保留上一个版本用于恢复。
- 让站点分别绑定多个已登记的服务器。配对码五分钟有效，只能兑换一次。管理密钥、会话和设备授权互相独立。
- 通过本机 Unix 套接字读取已登记的自有服务。目标可以是内置状态，也可以是部署者预设的回环 HTTP GET 路径。单次正文上限为 1 MiB。
- 为客户端单独签发、调整、轮换、撤销授权，导出 curl 和使用公开可信证书的 Mihomo 配置。更新地址需要专用凭据。可选择只授予某一个站点、端口和一组具体域名。
- 将已登记的 HTTPS 连接交给当前端，或经已配对的服务器处理。到期、撤销、规则改变、额度不足和可选的本机就绪检查均在运行中核对。
- 可选接入本机报告。站点管理员能调整部署时指定的观察子集。界面区分最新请求和采集器已确认的范围。该接口不能执行命令。
- 用五分钟内有效的一次性链接在手机上做一轮 HTTPS 样本读取，无需安装软件。动态验证码与测试二维码用途不同，不能互换。
- 在服务器上收紧、延长或撤销授权。目标不可用、没有配对、到期、超额、授权不足或证书不受信任时，当前请求停止。不会自动改走本机或其他服务器。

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
curl --noproxy '*' --cacert "$base/owner/local.pem" https://127.0.0.1:19443/healthz
bin/pathloom fetch -state "$base/state" -site studio -port 3 -domain local.example.test
```

浏览器访问 `https://127.0.0.1:19443` 前，通过自己的浏览器或管理工具核验新证书。不要忽略证书错误。登录使用 `owner/admin.txt` 中的随机管理密钥。示例中的 P3、P4 可编辑，其他位置只读。关停后重启只需运行 `serve`。不要重复初始化或把交接文件放在服务目录里。

### 试用应用接入

用 [local-web.json](examples/local-web.json) 在全新的目录中启动第二个演示环境，地址为 `https://127.0.0.1:19444`。该示例只提供演示名称，完整步骤见[应用接入手册](docs/web.md)。可以试用授权、导出程序配置和单个工作负载入口。普通示例保持关闭这项能力。

## 部署与运维

| 想完成的工作 | 文档 |
| --- | --- |
| 确认 HTTPS 代理、应用授权、订阅与计量边界 | [应用接入手册](docs/web.md) |
| 理解请求路径、信任范围与计量 | [架构与边界](docs/architecture.md) |
| 在两台 Linux 主机上部署、配对和验收 | [部署手册](docs/deploy.md) |
| 编辑节点、导入规则、验证和恢复 | [策略与授权操作](docs/operator.md) |
| 备份、换证、重置密钥、排错和安全报告 | [安全与恢复](SECURITY.md) |
| 查看依赖版本、许可与来源 | [第三方声明](third_party/README.md) |

## 生成部署包

在干净的 Git 检出目录运行 `python3 scripts/package.py`，需要 Python 3.12 以上和当前 Go 工具链。脚本从已提交版本重新构建 Linux amd64 与 arm64，核对模块清单和第三方声明，输出两个部署包、单独的源码包和 `SHA256SUMS`。产物位于 `dist/`。使用 `--out` 可另选目录，脚本不会覆盖同名发布。相同工具链和提交可以重新生成相同的归档。摘要用于核对内容，发布者身份仍须独立验证。

## 发布范围和授权

本仓库公开网络控制台、自有服务读取、按登记名单受限的 HTTPS 代理、开发测试、示例与 Linux 服务文件。设备专属配置、主机私有策略、研究资料和实际部署记录不在本仓库中。公开项目不包含主机专用防护、第三方出口账户、外部计费或厂商设备写入。

这是**非商业源码可用**项目。个人自用、非商业内部使用、研究、二次开发和按原条款免费分享均可。商业使用、转售、对外提供网络或托管服务、费用与成本分摊须先向 [wxen](https://github.com/wxen) 获取书面许可。详见 [Pathloom 非商业许可协议 1.0](LICENSE)。第三方作品保留各自条款。

**English summary.** Pathloom Chain is a self-hosted policy console and a read-only relay for your services, with opt-in HTTPS CONNECT to exact approved hosts on TCP 443. Port labels are operator-provided inventory. Only explicit Pathloom requests are governed. The source is available under a noncommercial license. Commercial use, third-party service operation and cost recovery require prior written permission.
