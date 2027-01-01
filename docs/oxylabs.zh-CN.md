# Oxylabs 固定 ISP 接入

[English](oxylabs.md) · [设备和服务器指南](nodes.zh-CN.md)

在包含此选项的服务器上打开「网络出口 → 添加出口 → Oxylabs ISP」。使用厂商代理列表中实际分配的主机名和固定端口。独享自助产品的入口为 `disp.oxylabs.io`，普通 ISP 入口为 `isp.oxylabs.io`。端口 8000 属于轮换入口，固定模式会拒绝。8001 仅是示例，套餐调整后需重新核对映射。[厂商代理列表说明](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/proxy-list)

1. 在[来源授权](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/whitelisting-ips)中只登记由本人独占并控制的服务器公网来源。采用这种方式时，面板用户名和密码留空。同一台服务器上的其他可出网程序也可能消耗额度。
2. 填写出口名称和唯一 ID，采用完整 HTTPS 入口，保留证书校验。[厂商协议说明](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/protocols)列出了明文和加密方式。该选项仅支持经验证的 HTTPS 代理。保存出口不会操作厂商订单。
3. 启用后手动检查自有站点，单独核对实际分配的国家和地址。健康页通过只证明该目标当时可达。
4. 新建独立分流策略。例如出口 ID 为 `office-isp` 时，最终规则可用 `MATCH,office-isp`。分别给每台设备签发凭据。HTTPS 出口只承担受支持的 TCP，客户端需要明确处理不支持的 UDP，服务端不会改选其他出口。
5. 暂停节点不影响供应商计费。请另行核对[按日计费](https://developers.oxylabs.io/dashboard/managing-ip-products)和[目标限制](https://developers.oxylabs.io/products/proxies/dedicated-isp-proxies/self-service/restricted-targets)。

## 存储兼容

API 接受 `provider=oxylabs` 配合 `transport=tls`，持久化沿用原有通用 HTTPS 表示。新编辑器按精确的域名和固定端口识别，旧版仍显示「其他服务商」。不强制迁移旧数据。入口中不能附带账号、路径、查询或轮换端口。语法检查不能代替供应商分配核对，也无法保证永久持有某个 IP。

离线测试覆盖地址校验、读取旧数据、在隔离面板保存后重新编辑、单次上游失败和不改线路。测试仅使用模拟凭据。
