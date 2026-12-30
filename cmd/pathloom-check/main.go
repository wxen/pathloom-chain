// Command pathloom-check reads from standard input and writes to standard
// output only. It never contacts a running console, vendor or network device.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/wxen/pathloom-chain/compatibility"
)

const usage = `pathloom-check catalog
pathloom-check export -format mihomo|classic|domains -groups ID[,ID] [-hosts NAME[,NAME]] -allow-local [-confirm-candidates]
pathloom-check template -access gateway|client -exit local|hub|provider -service https|sunlogin|routed-api
pathloom-check health [-lang en|zh-CN|json] < snapshot.json

Local export sends matching traffic through the local network if installed.
Review every host and transport before granting access.
在本地安装导出规则后，匹配的流量将使用本地网络。请逐项确认主机名及协议。
`

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, time.Now)) }

func run(args []string, input io.Reader, out, errout io.Writer, now func() time.Time) int {
	invalid := func() int { fmt.Fprint(errout, usage); return 2 }
	if len(args) == 0 {
		return invalid()
	}
	flags := flag.NewFlagSet("pathloom-check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	// A repeated filter must not silently override an earlier restriction.
	seen := map[string]bool{}
	for _, arg := range args[1:] {
		if strings.HasPrefix(arg, "-") {
			name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
			if seen[name] {
				return invalid()
			}
			seen[name] = true
		}
	}
	switch args[0] {
	case "help", "-help", "--help", "-h":
		fmt.Fprint(out, usage)
	case "catalog":
		if len(args) != 1 {
			return invalid()
		}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if encoder.Encode(compatibility.Catalog()) != nil {
			return 2
		}
	case "export":
		format := flags.String("format", "", "")
		groups := flags.String("groups", "", "")
		hosts := flags.String("hosts", "", "")
		local := flags.Bool("allow-local", false, "")
		confirmed := flags.Bool("confirm-candidates", false, "")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
			return invalid()
		}
		selection := compatibility.Selection{Groups: strings.Split(*groups, ","), AllowLocal: *local, ConfirmedCandidates: *confirmed}
		// Explicitly passing -hosts="" must never broaden an export.
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "hosts" {
				selection.Hosts = strings.Split(*hosts, ",")
			}
		})
		data, err := compatibility.Export(*format, selection)
		if err != nil {
			zh := map[error]string{
				compatibility.ErrFormat:    "请选择支持的导出格式",
				compatibility.ErrSelection: "请检查服务组和精确主机名，不能重复或为空",
				compatibility.ErrConsent:   "需要明确同意本地出口",
				compatibility.ErrCandidate: "请先核对所用版本的候选主机和协议",
				compatibility.ErrTransport: "经典版应用授权仅支持 TCP 443",
			}
			fmt.Fprintln(errout, err, "·", zh[err])
			return 2
		}
		for _, group := range compatibility.Catalog() {
			if group.Notice != nil && slices.Contains(selection.Groups, group.ID) {
				fmt.Fprintf(errout, "[%s] %s %s\n", group.ID, group.Notice.EN, group.Notice.ZH)
			}
		}
		if _, err = io.WriteString(out, data); err != nil {
			return 2
		}
	case "template":
		access := flags.String("access", "", "")
		exit := flags.String("exit", "", "")
		service := flags.String("service", "", "")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
			return invalid()
		}
		keys, err := compatibility.Required(*access, *exit, *service)
		if err != nil {
			return invalid()
		}
		blank := compatibility.Snapshot{Schema: 1, Access: *access, Exit: *exit, Service: *service, Checks: map[string]string{}}
		for _, key := range keys {
			blank.Checks[key] = "unknown"
		}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if encoder.Encode(blank) != nil {
			return 2
		}
	case "health":
		lang := flags.String("lang", "en", "")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 || (*lang != "en" && *lang != "zh-CN" && *lang != "json") {
			return invalid()
		}
		snapshot, err := compatibility.Decode(input)
		report, assessErr := compatibility.Assess(snapshot, now())
		if err != nil || assessErr != nil {
			fmt.Fprintln(errout, "Invalid snapshot. Check the schema and signal names. 请核对快照格式和检查项名称。")
			return 2
		}
		if *lang == "json" {
			if json.NewEncoder(out).Encode(report) != nil {
				return 2
			}
		} else {
			describe(out, report, *lang == "zh-CN")
		}
		if report.Status != "healthy" {
			return 1
		}
	default:
		return invalid()
	}
	return 0
}

func describe(out io.Writer, report compatibility.Report, zh bool) {
	if zh {
		names := map[string]string{"healthy": "正常", "degraded": "管理受限", "failed": "检查失败", "unknown": "待核对", "pass": "通过", "fail": "失败"}
		fmt.Fprintf(out, "结果 %s · 流量路径 %s · 管理通道 %s · 保留原出口\n", names[report.Status], names[report.Path], names[report.Control])
	} else {
		fmt.Fprintf(out, "Result %s · data path %s · management %s · retain selected exit\n", report.Status, report.Path, report.Control)
	}
	for _, issue := range report.Findings {
		message := issue.Advice.EN
		if zh {
			message = issue.Advice.ZH
		}
		fmt.Fprintf(out, "[%s] %s\n", issue.Check, message)
	}
	if len(report.Unknown) > 0 {
		prefix := "Unverified"
		if zh {
			prefix = "待核对"
		}
		fmt.Fprintln(out, prefix, strings.Join(report.Unknown, ", "))
	}
}
