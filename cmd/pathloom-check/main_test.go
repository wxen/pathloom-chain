package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/wxen/pathloom-chain/compatibility"
)

func call(args, snapshot string, unix int64) (int, string, string) {
	var output, diagnostic bytes.Buffer
	status := run(strings.Fields(args), strings.NewReader(snapshot), &output, &diagnostic, func() time.Time { return time.Unix(unix, 0) })
	return status, output.String(), diagnostic.String()
}

func TestExportConsentAndBoundaries(t *testing.T) {
	for _, args := range []string{
		"export -format mihomo -groups sunlogin-login",
		"export -format mihomo -allow-local -groups sunlogin-control",
		"export -format classic -allow-local -groups sunlogin-session-udp -confirm-candidates",
		"export -format domains -allow-local -groups sunlogin-login -hosts=",
		"export -format domains -allow-local -groups sunlogin-login -hosts x -hosts client.oray.net",
		"export -format domains -allow-local -groups sunlogin-login --groups sunlogin-site",
		"export -format classic -allow-local -groups sunlogin-site -hosts=*.oray.com",
		"export -format mihomo -groups sunlogin-login -allow-local -unknown-argument",
	} {
		code, output, err := call(args, "", 0)
		if code != 2 || output != "" || err == "" {
			t.Fatal(args, code, output, err)
		}
	}
	code, output, err := call("export -format mihomo -allow-local -confirm-candidates -groups sunlogin-control -hosts slapi.oray.net", "", 0)
	if code != 0 || output != "  - 'AND,((DOMAIN,slapi.oray.net),(NETWORK,TCP),(DST-PORT,443)),DIRECT'\n" || err != "" {
		t.Fatal(code, output, err)
	}
	code, output, err = call("catalog", "", 0)
	var groups []compatibility.Group
	if code != 0 || err != "" || json.Unmarshal([]byte(output), &groups) != nil || len(groups) != len(compatibility.Catalog()) {
		t.Fatal(code, output, err)
	}
}

func TestSharedHostWarningStaysOutOfRules(t *testing.T) {
	code, out, err := call("export -format domains -groups kimi-code-cn -hosts api.kimi.com -allow-local", "", 0)
	if code != 0 || out != "[\"api.kimi.com\"]\n" || !strings.Contains(err, "across regions") || !strings.Contains(err, "跨地区") {
		t.Fatal(code, out, err)
	}
}

func TestTemplateHealthAndClock(t *testing.T) {
	code, blank, err := call("template -access client -exit local -service https", "", 0)
	if code != 0 || err != "" || strings.Contains(blank, `"pass"`) || strings.Contains(blank, `"gateway"`) ||
		strings.Contains(blank, `"provider"`) || !strings.Contains(blank, `"checked": 0`) {
		t.Fatal(code, blank, err)
	}
	if c, _, _ := call("health", blank, 0); c != 2 {
		t.Fatal("accepted blank evidence")
	}
	raw, readErr := os.ReadFile("../../compatibility/examples/control-offline.json")
	if readErr != nil {
		t.Fatal(readErr)
	}
	const now = 1700000000
	code, out, err := call("health -lang zh-CN", string(raw), now)
	if code != 1 || err != "" || !strings.Contains(out, "管理受限") || !strings.Contains(out, "独立本地管理通道") {
		t.Fatal(code, out, err)
	}
	code, out, err = call("health -lang json", string(raw), now)
	var report compatibility.Report
	if code != 1 || err != "" || json.Unmarshal([]byte(out), &report) != nil ||
		report.Path != "pass" || report.Control != "fail" || report.RouteAction != "retain" {
		t.Fatal(code, out, err)
	}
	recovered := strings.Replace(string(raw), `"control": "fail"`, `"control": "pass"`, 1)
	code, out, err = call("health", recovered, now)
	if code != 0 || err != "" || !strings.Contains(out, "healthy") {
		t.Fatal(code, out, err)
	}
	code, out, err = call("health", recovered, now+compatibility.MaxAge)
	if code != 1 || err != "" || !strings.Contains(out, "[stale]") {
		t.Fatal(code, out, err)
	}
	code, out, err = call("health", `{"extra":"do-not-echo"}`, now)
	if code != 2 || out != "" || strings.Contains(err, "do-not-echo") {
		t.Fatal(code, out, err)
	}
}

func TestLocalRouterWithoutOutbound(t *testing.T) {
	raw, e := os.ReadFile("../../compatibility/examples/router-unavailable.json")
	if e != nil {
		t.Fatal(e)
	}
	for _, lang := range []string{"en", "zh-CN", "json"} {
		code, out, diag := call("health -lang "+lang, string(raw), 1700000000)
		if code != 1 || diag != "" || !strings.Contains(out, "outbound") || !strings.Contains(out, "forwarded") {
			t.Fatal(code, out, diag)
		}
	}
	code, body, err := call("template -access gateway -exit local -service routed-api", "", 0)
	s, decodeErr := compatibility.Decode(strings.NewReader(body))
	if code != 0 || err != "" || decodeErr != nil || s.Checks["localRouter"] != "unknown" ||
		s.Checks["outbound"] != "unknown" || s.Checks["forwarded"] != "unknown" {
		t.Fatal(code, body, err)
	}
}
