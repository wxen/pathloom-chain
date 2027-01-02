# First boot · 首次部署

This package includes a precompiled Linux hub, the offline diagnostic program, systemd examples, a configuration generator and operator guides. Use a fresh host or follow the [upgrade procedure](../docs/upgrade.md). No site is enrolled by this archive. Never run initialization over an existing state directory.

1. Check the release SHA-256 against a trusted copy before extraction. As a regular user, enter the extracted folder. Use `sha256sum -c BINARY.sha256` to check the executables.
2. Prepare a private folder that does not exist yet. Replace the example hostname with your own DNS name first.

```sh
umask 077
python3 -IBS deploy/prepare.py --host hub.example.org --out "$HOME/pathloom-setup"
bin/pathloom-linux-amd64 validate -config "$HOME/pathloom-setup/hub.json"
```

Use `bin/pathloom-linux-arm64` on ARM64. The generator leaves a documentation-only placeholder in the required classic inventory. No classic destination is granted. Review this list before using classic clients. The generator does not start a listener, change a firewall or issue credentials. Review the configuration, DNS and the ACME subscriber agreement. Continue with [node installation](../docs/nodes.md), skipping the source compilation step. Keep an independent administrative session available while reviewing changes.

**中文。** 先核对下载摘要并在私有目录解压。上面的准备命令只生成新目录下的配置和服务单元，不能覆盖现有目录。把示例域名换成本人管理的域名，ARM64 使用对应架构的程序。请先核实 DNS、证书申请及服务条款，然后按[中文部署手册](../docs/nodes.zh-CN.md)继续，使用随附程序，跳过源码编译。已有站点请走[升级流程](../docs/upgrade.md)，不要重新初始化。公网 IPv4 和按应用接入工具各有自己的安装包。
