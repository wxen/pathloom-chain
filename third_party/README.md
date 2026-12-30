# Third-party notices · 第三方许可与声明

[Pathloom Console Han](console-han/README.md) is an embedded subset of Noto Sans CJK. The font is licensed separately under the [SIL Open Font License](console-han/LICENSE).

Ship this directory with the Go source or binaries. The [module inventory](modules.tsv) tracks seven linked Go modules, including `golang.org/x/time/rate` v0.15.0 for per-credential upload and download limits. The [archived Go terms](go/LICENSE) and [patent notice](go/PATENTS) match the corresponding files in that module. Check [SHA256SUMS](SHA256SUMS) and the dependency set before distributing a build.

The optional [Request Proxy SDK](../sdk/request-proxy/README.md) ships as source with its own [npm lockfile](../sdk/request-proxy/package-lock.json). Its two runtime packages are [Undici 7.30.5](https://github.com/nodejs/undici/blob/v7.30.5/LICENSE) and [eventsource-parser 4.1.3](https://github.com/rexxars/eventsource-parser/blob/v4.1.3/LICENSE), both MIT. The [MCP TypeScript SDK](https://github.com/modelcontextprotocol/typescript-sdk) is a development dependency for the example and tests. Node packages are installed separately and do not become part of the Go binary. If bundling npm packages, include their applicable license files and notices, including transitive dependencies. Upstream licenses remain in force independently of the [project license](../LICENSE).

归档核对日期为 2026-12-22。发行 Pathloom Chain 源码或二进制时，请一并附上本目录。上游作品按各自的许可授权。[项目自有许可](../LICENSE)只适用于其注明的原创内容。独立的 Request Proxy SDK 使用 npm 锁文件，两个运行依赖均为 MIT 许可。随应用打包这些内容前需另行核对并保留其许可和其他适用声明。

## Go 模块

下表以 [go.mod](../go.mod) 的版本和 [go.sum](../go.sum) 中模块内容的 `h1:` 为依据。[modules.tsv](modules.tsv) 列出七个模块、版本、主许可、归档目录与内容校验值。测试依赖和仅含 `/go.mod` 校验值的条目不计入发布程序。

| 模块 | 版本 | 相关包或用途 | 主许可与上游原文 | 本地原文 |
| --- | --- | --- | --- | --- |
| github.com/boombuler/barcode | `v1.0.1-0.20190219062509-6c824513bacc` | 验证器和临时测试链接使用的二维码、条码及工具包 | [MIT · Florian Sundermann](https://github.com/boombuler/barcode/blob/6c824513bacc/LICENSE) | [LICENSE](boombuler-barcode/LICENSE) |
| github.com/pquerna/otp | `v1.5.0` | 一次性口令及其辅助包 | [Apache-2.0](https://github.com/pquerna/otp/blob/v1.5.0/LICENSE) · [Paul Querna 的声明](https://github.com/pquerna/otp/blob/v1.5.0/NOTICE) | [LICENSE](pquerna-otp/LICENSE) · [NOTICE](pquerna-otp/NOTICE) |
| golang.org/x/crypto | `v0.62.0` | argon2、blake2b、acme、acme/autocert | [BSD-3-Clause](https://github.com/golang/crypto/blob/v0.62.0/LICENSE) · [PATENTS](https://github.com/golang/crypto/blob/v0.62.0/PATENTS) | [LICENSE](go/LICENSE) · [PATENTS](go/PATENTS) |
| golang.org/x/net | `v0.65.0` | idna、proxy | [BSD-3-Clause](https://github.com/golang/net/blob/v0.65.0/LICENSE) · [PATENTS](https://github.com/golang/net/blob/v0.65.0/PATENTS) | [LICENSE](go/LICENSE) · [PATENTS](go/PATENTS) |
| golang.org/x/sys | `v0.51.0` | unix、cpu，按构建目标选择 | [BSD-3-Clause](https://github.com/golang/sys/blob/v0.51.0/LICENSE) · [PATENTS](https://github.com/golang/sys/blob/v0.51.0/PATENTS) | [LICENSE](go/LICENSE) · [PATENTS](go/PATENTS) |
| golang.org/x/text | `v0.45.0` | transform、secure/bidirule、unicode/bidi、unicode/norm | [BSD-3-Clause](https://github.com/golang/text/blob/v0.45.0/LICENSE) · [PATENTS](https://github.com/golang/text/blob/v0.45.0/PATENTS) | [LICENSE](go/LICENSE) · [PATENTS](go/PATENTS) |
| golang.org/x/time | `v0.15.0` | [rate](https://pkg.go.dev/golang.org/x/time@v0.15.0/rate)，按凭据分别控制上传和下载速率 | [BSD-3-Clause](https://github.com/golang/time/blob/v0.15.0/LICENSE) · [PATENTS](https://github.com/golang/time/blob/v0.15.0/PATENTS) | [LICENSE](go/LICENSE) · [PATENTS](go/PATENTS) |

## Go 运行时、标准库和嵌套声明

- 归档核对使用 Go 1.27.5。五个 `golang.org/x` 模块的 LICENSE 和 PATENTS 分别与该工具链的 [LICENSE](https://github.com/golang/go/blob/go1.27.5/LICENSE) 和 [PATENTS](https://github.com/golang/go/blob/go1.27.5/PATENTS) 逐字节相同，署名为 The Go Authors。各保留一份，见 [go/LICENSE](go/LICENSE) 和 [go/PATENTS](go/PATENTS)。标准库内随附的相应模块也核对过这两份文本。项目 `go.mod` 声明的最低 Go 版本和某次编译实际使用的版本可以不同。
- [go/NOTICES](go/NOTICES) 另存所查工具链源码里的九段归属与许可注释，包含 Lucent Technologies、Vita Nuova、Sun Microsystems、Stephen L. Moshier、SLEEF 相关原始声明、Rijndael 参考实现作者与 fiat-crypto 作者。每段标题给出 [Go 1.27.5 源码树](https://github.com/golang/go/tree/go1.27.5/src)中的文件名和行号，路径从工具链根目录开始。重复文本保留一份，不含实现。
- `x/net/idna` 与 `x/text` 使用 Unicode 派生表。核对的 Go 1.27.5 构建条件选择 [Unicode 17.0.0 数据](https://www.unicode.org/Public/17.0.0/ucd/ReadMe.txt)对应的表。`unicode/bidi` 中的两个文件还注明参考了 [Unicode 双向算法参考实现](https://www.unicode.org/Public/PROGRAMS/BidiReferenceJava/ReadMe.txt)。根据[使用条款](https://www.unicode.org/terms_of_use.html)一并保留 [Unicode License v3](unicode/LICENSE)，对应 [Unicode 官方原文](https://www.unicode.org/license.txt)的 1991–2026 版权声明。该项属于数据及参考软件归属，不增加 Go 模块。
- 本次用 Go 的依赖列表核对 otp、otp/totp、argon2、acme/autocert、idna 与 unix 入口（Windows 仅比较不依赖 unix 的包），关闭 cgo 且不指定额外实验选项。Linux amd64、Linux arm64、macOS arm64 和 Windows amd64 的导入集合并不完全相同。例如 `x/sys/cpu` 在本次 amd64 组合中出现。全模块缓存还包括没有进入这些组合的测试数据、工具和其他平台实现。本清单不覆盖整套 Go SDK 或任意额外组件的再分发。

## 复核方法

在完整检出目录的根目录运行以下步骤。需要已缓存所列模块的 Go 环境、POSIX shell 及 `shasum` 或 `sha256sum`。命令按归档中的模块路径核对当前选择的版本、模块内容校验值及上游文本，不运行模块程序。缓存缺失或文本变更时先核实原因。

```sh
(
  set -eu
  export GOWORK=off GOPROXY=off GOTOOLCHAIN=local
  go mod verify
  cache=$(go env GOMODCACHE)
  root=$(go env GOROOT)
  cmp "$root/LICENSE" third_party/go/LICENSE
  cmp "$root/PATENTS" third_party/go/PATENTS
  while read -r module version license directory digest
  do
    if [ "$module" = module ]; then continue; fi
    selected=$(go list -mod=readonly -m -f '{{if not .Replace}}{{.Version}}{{end}}' "$module")
    test "$selected" = "$version"
    grep -Fqx "$module $version $digest" go.sum
    for name in LICENSE PATENTS NOTICE
    do
      source_file="$cache/$module@$version/$name"
      archived="third_party/$directory/$name"
      if [ -f "$source_file" ] || [ -f "$archived" ]; then
        cmp "$source_file" "$archived"
      fi
    done
  done < third_party/modules.tsv
  cd third_party
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c SHA256SUMS
  else
    shasum -a 256 -c SHA256SUMS
  fi
)
```

[SHA256SUMS](SHA256SUMS)覆盖许可文件、声明和模块清单。它能发现文件与记录不符，无法独立证明发行者身份。`go/NOTICES` 中的注释可按标题里的行号与同版本 `GOROOT` 逐段比较。Unicode 官网可能更新年份，复核时先核对归档日期和文件摘要。

**每次发布还要检查新增依赖。** 对比 `go mod edit -json` 的 Require 与 Replace、目标平台的 `go list -mod=readonly -deps ./...` 和实际二进制的 `go version -m` 输出。上述循环只遍历已登记模块。若出现新包、替换来源、额外嵌入资源、不同工具链、构建标签、cgo 或特殊加密后端，应重新检查适用的许可及嵌套声明，随后更新清单与摘要。详见 [Go 模块校验说明](https://go.dev/ref/mod#go-mod-verify)和 [Go 命令参考](https://pkg.go.dev/cmd/go#hdr-Print_Go_version)。
