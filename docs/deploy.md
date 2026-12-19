# Linux 双端部署

以下命令以两台自主管理的新 Linux 主机为例。已有实例请使用[升级与回退](upgrade.md)，不要重复初始化。演示与真实部署应使用不同的状态目录和凭据。示例域名、地址和端口仅用于说明，使用前逐项替换。

## 1. 预检和构建

- 服务器需要一个真正由您控制的 DNS 名称。A 和已发布的 AAAA 记录都应指向能提供服务的主机。核对时间同步、带外恢复通道和现有监听服务。
- 服务器端需要 TCP 443 和 80。443 用于 TLS 1.3，80 仅处理 ACME 验证及跳转到固定 HTTPS 根地址。原有远程维护通道需要单独保留。不要覆盖现有 Web 服务或防火墙。
- 启用 `acme` 表示允许程序使用 Let's Encrypt 申请和续签证书并接受相应[订户协议](https://letsencrypt.org/repository/)。确认域名可公开出现在证书透明度日志中。证书缓存置于私有状态目录中。
- 局域网端使用可预测的私有 IPv4 地址。建议在自有 DHCP 服务上预留。端口和接线来自人工确认，先启用一个测试端口。
- 只读服务源必须由部署者控制。使用内置状态可以避免把其他本机服务意外共享出去。

在检出目录中构建。

```sh
make test
make smoke
make linux
go version -m bin/pathloom-linux-amd64
```

将适合目标架构的程序、服务模板、配置样例、[第三方说明](../third_party/README.md)与[许可](../LICENSE)通过已验证的通道传到相应主机。以下示例假设 Linux amd64，当前工作目录有这些文件。

部署示例 [site.json](../examples/site.json) 和 [hub.json](../examples/hub.json) 默认只读固定服务。不要用演示凭据、目录或未替换的示例域名配置实际工作站。

**在初始化之前决定是否启用应用接入。** 若需要，先审查[应用范围](web.md)和[服务器出口](upstreams.md)。服务器示例的默认动作是直连，站点示例的默认动作是转交 `primary`。添加业务域名时，检查并收紧这两处默认动作，先明确拒绝未匹配项，再逐条允许。每个位置可单独保存策略。仅需显示外部短时计数时可单独设置[网关摘要](gateway.md)。

## 2. 配置身份与目录

先在个人受限目录中复制并编辑样例，避免把实际配置提交到源码库。

```sh
umask 077
mkdir -p "$HOME/pathloom-setup"
cp examples/hub.json "$HOME/pathloom-setup/hub.json"
cp examples/site.json "$HOME/pathloom-setup/site.json"
```

| 位置 | 关键字段 |
| --- | --- |
| 两端 | `sites[].id` 使用相同标识，沿用示例的 `model` 值与 `labels` 项数。`enabled` 只包含授权位置。备注可以不同 |
| 服务器 | `hosts` 只填一个真实 ASCII 域名，`listen` 为 `:443`，`acme` 与 `requireOTP` 均为 true |
| 站点 | `listen` 优先绑定本机私有地址，示例使用端口 9443。`hosts` 是允许访问及证书应覆盖的主机名或私有 IPv4。`allowedLAN` 只允许规范私有 IPv4 网段，前缀至少为 /16，建议尽量窄 |
| 站点 | `peers` 中的 `baseURL` 只含 HTTPS 根源，例如 `https://hub.example.org`，不要带结尾斜线。每个 ID 唯一 |
| 两端 | `origins` 是允许共享的固定内容。`initialPlan` 仅在初始化时导入，后续由控制台管理 |

服务器可登记多个站点。每个站点实例只管理一份位置清单。若不同位置属于不同用户信任域，单独配置系统账户、状态目录、套接字和应用监听端口。默认模板不提供跨用户隔离。

## 3. 部署服务器端

以下命令只适合没有同名账户、文件或状态的专用主机。先执行验证。若账户或已有实例存在，先看[升级与回退](upgrade.md)，不要直接覆盖。

```sh
bin/pathloom-linux-amd64 validate -config "$HOME/pathloom-setup/hub.json"
sudo useradd --system --user-group --home-dir /var/lib/pathloom --shell /usr/sbin/nologin pathloom
sudo install -d -m 0755 /usr/local/libexec
sudo install -m 0755 bin/pathloom-linux-amd64 /usr/local/libexec/pathloom
sudo install -d -m 0750 -o root -g pathloom /etc/pathloom
sudo install -m 0640 -o root -g pathloom "$HOME/pathloom-setup/hub.json" /etc/pathloom/hub.json
sudo /usr/local/libexec/pathloom init -config /etc/pathloom/hub.json -state /var/lib/pathloom -bundle /root/pathloom-handover
sudo chown -R pathloom:pathloom /var/lib/pathloom
sudo install -m 0644 deploy/pathloom-hub.service /etc/systemd/system/pathloom-hub.service
sudo systemd-analyze verify /etc/systemd/system/pathloom-hub.service
sudo systemctl daemon-reload
sudo systemctl enable --now pathloom-hub.service
sudo systemctl is-active pathloom-hub.service
```

`/root/pathloom-handover` 仅属于操作者。用已认证的管理通道取出 `admin.txt` 和 `authenticator.png`。将随机密钥移入密码管理器，用验证器扫描二维码。它们应分别保管。确认两者可用并做好加密恢复备份后清理临时明文。不要公开二维码，它包含可持续生成验证码的秘密。

首次 TLS 握手可能需要等待证书签发。检查服务器时钟和 DNS，验证 自有服务器的 `/healthz` 返回 HTTP 200、证书链有效、未登录访问 `/api/state` 返回 401。若首次请求超时，先核对缓存中是否已有新证书，避免反复触发申请。不要关闭 TLS 验证。

## 4. 部署局域网端

在参与的普通用户下运行。确认填写了实际 LAN 范围、监听地址和已核验的服务器域名。将示例配置的管理名称替换为自有名称，下文以 `controller.example.org` 占位。确保证书包含所用名称，之后再向管理终端分发。示例模板不要求管理员权限。

```sh
umask 077
mkdir -p "$HOME/.local/bin" "$HOME/.config/pathloom" "$HOME/.config/systemd/user"
install -m 0700 bin/pathloom-linux-amd64 "$HOME/.local/bin/pathloom"
install -m 0600 "$HOME/pathloom-setup/site.json" "$HOME/.config/pathloom/site.json"
site="$HOME/.config/pathloom/site.json"
state="$HOME/.local/share/pathloom/site"
"$HOME/.local/bin/pathloom" validate -config "$site"
"$HOME/.local/bin/pathloom" init -config "$site" -state "$state" -bundle "$HOME/pathloom-handover"
install -m 0600 deploy/pathloom-site.service "$HOME/.config/systemd/user/"
systemctl --user daemon-reload
systemctl --user enable --now pathloom-site.service
systemctl --user is-active pathloom-site.service
```

服务跟随用户服务管理器运行。若需要无人登录也可用，优先建立专用服务账户并单独审查其启动环境。不要为现有个人账户盲目开启持久用户服务。

站点会生成有效期 180 天的独立服务器叶证书。通过可信渠道把 `local.pem` 交给管理者，只对相应地址核验。请勿将服务器私钥或整个状态目录复制给浏览器。若浏览器没有按站点限定证书信任的能力，先使用支持指定证书的客户端核验连接。不要使用跳过验证的参数。

```sh
openssl x509 -in "$HOME/pathloom-handover/local.pem" -noout -sha256 -fingerprint -dates
curl -q --noproxy '*' --cacert "$HOME/pathloom-handover/local.pem" https://controller.example.org:9443/healthz
```

## 5. 配对与验收

1. 通过服务器控制台签发一份仅含 `status.example.test` 的短期授权。
2. 在本地控制台用同一站点与端口兑换。详见[操作手册](operator.md)。
3. 使用部署样例的 `studio` 和 P4 调用已授权的自有服务。替换为自己的标识和授权位置。

```sh
state="$HOME/.local/share/pathloom/site"
"$HOME/.local/bin/pathloom" fetch -state "$state" -site studio -port 4 -domain local.example.test
"$HOME/.local/bin/pathloom" fetch -state "$state" -site studio -port 4 -domain status.example.test
```

第一项应返回 `role=site`，第二项应返回 `role=hub`。在服务器撤销试验授权，确认第二项停止且第一项仍可用。清除试验绑定后按实际需要重新签发。仅对自有服务进行故障演练。

### 启用应用或网关摘要时的附加验收

- 只对自有演示目标签发小额度、短期限的凭据。分别验证允许的名称、未授予的名称、明确拒绝的端口规则和撤销后的旧凭据。终端文件的实际规则要单独核对。
- 配置了上游时，先核对地址来源、证书及允许范围。使用服务器的“核验一次”验证自有健康端点。再用单独的测试授权核对端口规则、应用固定选择和出口停用后的失败结果。核验成功不代表任意目标可用。
- 启用了网关摘要时，在隔离环境暂停发布，等待过期后确认面板显示未知且规则没有变化。部署时若还要求站点就绪许可，单独验收许可失效会暂停相应连接。

## 6. 退回原状

先停服务，再确认监听消失。保留状态与凭据直到确认不再需要恢复。

```sh
systemctl --user disable --now pathloom-site.service
sudo systemctl disable --now pathloom-hub.service
```

两条命令分别在站点和服务器执行。原有路由、接线和交换机配置没有被这个项目修改。若另行修改了防火墙、DNS 或服务账户，应按部署时的独立记录处理。
