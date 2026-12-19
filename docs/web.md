# 为应用开放指定 HTTPS 站点

应用接入采用 [HTTP CONNECT](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6)。示例里的测试服务器由你自己启动，使用临时证书和独立目录。正式部署前请先分清三个入口。

| 入口 | 凭据与授权范围 | 接受的连接 |
| --- | --- | --- |
| 站点 HTTPS | 为一个逻辑位置签发的应用凭据 | 只接受来源 IP 和实际连接的本机 IP 相同的请求。其他获准局域网地址仍能登录管理端，无法借此直接使用站点代理 |
| 站点 `workload.sock` | 管理员选定的一份应用授权。套接字本身授予能力 | 同一服务账户的本地程序。只接收 CONNECT 和工作负载就绪查询。请勿映射到开放的 TCP 端口 |
| 服务器 HTTPS | 一份终端应用凭据，或一个已配对站点的设备凭据 | 服务器独立检查位置、有效期、额度、域名和规则。浏览器管理凭据不可用作代理凭据 |

**边界**　只有受控客户端明确交付的连接受规则管理。选择应用授权不会自动修改操作系统。普通浏览器或客户端仍可能另有连接行为，需要分别核对。这里的站点标签表示权限范围，不证明请求实际来自某个硬件端口。

## 本机演示

在项目根目录执行以下命令，使用没有同名旧状态的目录。默认其他示例不会启动应用接入。

```sh
make build
umask 077
base="$HOME/.local/share/pathloom-web-demo"
mkdir -p "$base"
bin/pathloom validate -config examples/local-web.json
bin/pathloom init -config examples/local-web.json -state "$base/state" -bundle "$base/owner"
bin/pathloom serve -config examples/local-web.json -state "$base/state"
```

1. 在另一个终端用 `curl -q --cacert "$HOME/.local/share/pathloom-web-demo/owner/local.pem" --noproxy '*' https://127.0.0.1:19444/healthz` 核对临时站点的证书和健康状态。管理浏览器也需要单独建立对此站点的可信验证，不能忽略证书警告。
2. 登录临时控制台，选择“应用接入 → 新建应用授权”。选择示例 P3、一个精确名称、小额度和短期限。仅对自己控制的可信设备签发，下载的文件含明文凭据。
3. 管理员可把一份应用授权分配给 `workload.sock`，再在同一账户运行下面的就绪检查。它验证当前有可用的应用授权和本地许可，不向互联网发送业务内容，也不能证明某个外部站点可达。停用本机接入后，应返回 503。
4. 在临时环境里试用轮换与撤销。完整的离线集成回归可通过 `make smoke` 重复运行，脚本会新建并清理自己的目录。

```sh
base="$HOME/.local/share/pathloom-web-demo"
curl -q --noproxy '*' --unix-socket "$base/state/workload.sock" -i http://localhost/healthz
```

示例中的 `example.org`、`example.net` 和 `example.test` 只用于演示。没有真实上游配对。请勿把演示实例用作生产网关。

## 两端配置

在[站点配置](../examples/site.json)的顶层加入以下对象。替换示例主机名，管理地址与证书必须匹配。`domains` 限定 1 至 64 个相互不同、已经规范化的小写完整 DNS 名称。不能与固定服务、当前控制器或已登记的上游同名。

```json
{
  "web": {
    "domains": ["docs.example.org", "build.example.net"],
    "clients": true,
    "endpoint": "https://controller.local:9443",
    "workloadSocket": true
  }
}
```

在[服务器配置](../examples/hub.json)中单独决定哪些目标允许通过服务器。只接受已配对的站点时，`clients` 可设为 `false`。允许为终端签发凭据时设为 `true`。服务器不提供专用 Unix 工作负载入口。

```json
{
  "web": {
    "domains": ["build.example.net"],
    "clients": false,
    "endpoint": "https://hub.example.org"
  }
}
```

在初始化前逐端执行 `validate`。如果使用示例中的位置和 `primary` 服务器，可以在站点导入下列独立策略。保留需要的固定服务条目。服务器也要为同一角色和位置配置允许的动作。`DIRECT` 对于登记的 HTTPS 目标表示由这一端建立连接。

```text
DOMAIN,local.example.test,DIRECT
DOMAIN,status.example.test,primary
DOMAIN,docs.example.org,DIRECT
DOMAIN,build.example.net,primary
MATCH,REJECT
```

在服务器同一位置为 `build.example.net` 和获准的固定服务配置 `DIRECT`，其他目标拒绝。按[操作手册](operator.md)签发并兑换设备授权，勾选需经服务器访问的每个目标。最后在站点签发应用授权。站点和服务器各自核对规则及限额，上游结束授权后，站点不会自行改走直连。

## 导出、订阅与更新

- **首次签发或轮换**时可保存凭据。服务端只保存应用密钥的摘要。失去原配置后需轮换。旧应用密钥无法刷新或新建连接。轮换不改变限额和到期日。
- **订阅地址**不包含密钥。地址形如 `/profiles/<client-id>/curl.conf` 或 `/profiles/<client-id>/mihomo.yaml`。下载要求核验证书的 HTTPS 和同一份应用凭据的 [HTTP Basic](https://www.rfc-editor.org/rfc/rfc7617)。不要把密钥放在网址、浏览历史、脚本参数、截图或共享订阅服务里。无法分开填写访问凭据的客户端可使用本地文件。
- **修改授权**需重新核对客户端设置。服务端的收紧在后续鉴权时生效。客户端文件中的域名集合可能还是旧的。调整有效期按保存时间重新计算，不清空累计用量。已撤销或过期的授权不可重新激活。撤销已分配的凭据也会移除本机分配。
- **curl** 文件要求支持 HTTPS 代理，私有证书模式需要将经过独立核对的公开叶证书以 `proxy-ca.pem` 放在本次命令的工作目录。以 `curl -q --config ./pathloom-curl.conf https://docs.example.org/` 为调用形式，使用时替换为已授权的自有目标。`-q` 应是首选项，以免自动读取用户配置。导出内容将协议限制为 HTTPS，显式清空默认代理例外。后续参数或其他程序仍可改变调用行为。详见 [curl 手册](https://curl.se/docs/manpage.html#--noproxy)。
- **Mihomo** 仅向使用公开可信证书的服务器提供。采用[带 TLS 的 HTTP 代理](https://wiki.metacubex.one/en/config/proxies/http/)与[规则模式](https://wiki.metacubex.one/en/config/rules/)，精确主机名、TCP 和 443 同时符合才使用，未匹配项拒绝。导入已有配置前先查看软件是否合并或覆盖规则。已验证核心解析与单独运行的请求，桌面外壳、移动客户端和订阅更新工作流仍需分别验收。

## 运行时会发生什么

1. 外部代理入口使用 TLS 1.3 和 HTTP/1.1，要求 `CONNECT 主机名:443`。站点进入服务器的请求重新构建，不带浏览器管理会话或终端应用的代理凭据。
2. 由处理 `DIRECT` 的那一端通过系统解析器查询目标。检查每一个返回地址，遇到私网、回环、链路本地或列入排除表的答复则停止该次请求。通过后连接一个已核对的地址。指定服务器不可用或验证不通过时，请求失败。此机制本身不保证系统 DNS 传输加密或其他进程的解析行为。
3. 每个方向按已批准的字节计量，包含应用自己的 TLS 握手。站点应用与服务器设备授权使用各自独立的额度。按块先保存再写入，短写或断线时可能发生已批准而未送达的字节。禁止把这些数字用作精确流量账单。
4. 正在传输的连接每次批准新数据前、空闲连接通常每 500 毫秒复核。规则动作、设备绑定、授权状态或本地许可改变会导致后续操作停止。最多允许 32 条并发连接，读空闲上限约 90 秒。状态面板轮询只获取计数、许可和版本，不延长空闲登录。
5. CONNECT 不解析网站的明文内容。处理代理的服务能看到授权位置、请求主机、时间与用量。应用或目标站点仍可交换标识、Cookie、表单和上传内容。特别是共享主机，按名称和端口批准连接不足以校验隧道内的协议、证书、实际请求主机和具体路径。不要向不受信任的客户端授予这些能力。

## 可选的本地就绪信号

站点可在 `web.readiness` 指定本地权威判断文件的规范绝对路径。私有父目录模式 0700，普通文件 0600，属主均为站点服务用户，不允许链接或多重硬链接。每次以原子替换发布。文件不超过 512 字节，schema 为 1，checked 使用当前 Unix 秒。下面的旧时间只供格式演示，实际读取会判定为过期。

```json
{"schema":1,"ready":true,"checked":1700000000,"reason":"ok"}
```

未配置时没有这项外部检查。配置后，缺失、格式错误、未来时间、满 10 秒、文件状态异常或非就绪都会暂停应用外联和转交服务器的固定服务请求。管理端和本机固定读取留作恢复。“就绪”只表示这份记录有效。记录提供方需要独立验证实际授权条件并处理异常。

## 从 0.2 升级

升级前停止服务，分别保存程序、配置、状态和证书。沿用未配置 `web` 的旧配置时，旧固定目录继续使用。首次启用时不能把任何旧授权视为已批准的公网访问。分别核对服务器和站点的授权、配对和应用分配。

Web 设置写入后，端点、域名集合、签发能力、Unix 入口或就绪路径的改变会冻结不匹配的 Web 范围。恢复原配置，或在独立状态目录重新初始化、重新登记并签发。不要手工修改状态摘要。删除整个 `web` 配置同样不能用于跳过已经保留的远端读取限制。回退到 0.2 需要与之匹配的旧状态。核对期间已经撤销的权限、已用额度及证书，防止旧备份重新开放过期的授权。
