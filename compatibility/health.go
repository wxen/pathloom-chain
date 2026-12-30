package compatibility

import (
	"errors"
	"time"
)

// MaxAge is the freshness limit for this diagnostic report, in seconds.
const MaxAge int64 = 15

// Snapshot is one observation of one explicitly selected path. Checked is the
// oldest time of any contributing observation, in Unix seconds.
type Snapshot struct {
	Schema  int               `json:"schema"`
	Checked int64             `json:"checked"`
	Access  string            `json:"access"`
	Exit    string            `json:"exit"`
	Service string            `json:"service"`
	Checks  map[string]string `json:"checks"`
}

type Finding struct {
	Check  string `json:"check"`
	Advice Text   `json:"advice"`
}

// Report separates data path availability from management availability. It
// contains neither identifiers nor an alternative route to apply.
type Report struct {
	Status      string    `json:"status"`
	Path        string    `json:"path"`
	Control     string    `json:"control"`
	RouteAction string    `json:"routeAction"`
	Findings    []Finding `json:"findings"`
	Unknown     []string  `json:"unknown"`
}

var ErrSnapshot = errors.New("invalid health snapshot")

var advice = map[string]Text{
	"stale":       {"Collect new evidence on the same path. Do not refresh an old timestamp.", "请在原路径重新采集，勿更新旧样本的时间戳。"},
	"clock":       {"Verify the observer and reader clocks, then repeat the checks.", "核对采集端和读取端时钟，再重新检查。"},
	"device":      {"Check endpoint power, sleep state and its network adapter locally.", "在现场检查终端电源、休眠状态和网卡。"},
	"link":        {"Check both link indicators, the cable and the assigned port. Keep the original wiring plan.", "检查两端链路指示灯、网线和分配的端口，保留原接线方案。"},
	"gateway":     {"Use an independent local console to check gateway power, interfaces and forwarding.", "通过独立本地控制台核对网关供电、接口和转发状态。"},
	"carrier":     {"Check the local router's WAN status and confirm service with the access provider.", "核对主路由上联状态，并向接入运营商确认线路。"},
	"daemon":      {"Check the forwarding service and loaded policy revision locally. Preserve the current configuration.", "本地核对转发服务及实际加载的策略版本，保留当前配置。"},
	"dns":         {"Check resolution of the approved test name using the assigned resolver.", "用既定解析器检查获准测试名称的解析结果。"},
	"hub":         {"Check the assigned hub's service status and authorization via its trusted console.", "通过可信管理入口核对指定服务器的服务与授权状态。"},
	"provider":    {"Review the assigned upstream, authorization, expiry and quota. Keep this exit selected.", "核对指定上游、授权、有效期与额度，保持原出口选择。"},
	"tcp":         {"Check connectivity to the approved test service on the selected path.", "核对指定路径到获准测试服务的连接。"},
	"tls":         {"Check the certificate, expected server name and clock. Keep certificate verification enabled.", "核对证书、预期服务名称和时钟，保持证书校验开启。"},
	"response":    {"Check the expected application response at the approved test service. A TCP connection alone is insufficient.", "核对获准测试服务的应用响应。仅 TCP 连通不能确认服务可用。"},
	"localRouter": {"Check the application's local API router and selected provider. Keep the existing model and credentials.", "核对应用的本地 API 路由和当前供应商，保留模型与原凭据。"},
	"outbound":    {"Check the router's saved outbound proxy and the approved next hop. A saved dependency can exist with zero open connections. Do not point it at its own input.", "检查路由软件保存的出站代理和获准的下一跳。当前连接数为零也可能仍有依赖。不要把出站指回路由软件自己的入口。"},
	"forwarded":   {"Verify a fresh response through the intended router. A local health check or a separate provider request cannot confirm forwarding. Do not replay an earlier user request.", "通过指定路由核对一次新请求的响应。本地健康页或单独访问供应商均不能证明转发正常。不要重放原业务请求。"},
	"source":      {"Verify the observed source against the approved exit at an owner-controlled endpoint. Review the current policy before resuming sensitive work.", "在自有测试端核对来源是否符合既定出口，恢复敏感业务前复核当前策略。"},
	"login":       {"Check sign-in on the intended client and edition. Website access alone does not confirm login.", "检查目标客户端及版本的实际登录结果。官网可用不能证明登录成功。"},
	"presence":    {"Confirm the remote device is online and authorized for this operator.", "确认被控设备在线，并已授权当前操作人。"},
	"session":     {"Start an authorized test session and check the vendor's message before changing any rules.", "建立经授权的测试会话，修改规则前核对厂商提示。"},
	"transfer":    {"Verify sustained input and display in a consented test session. Check the session type in the client.", "在已获同意的测试会话中验证持续输入和画面，核对客户端显示的会话类型。"},
	"entitlement": {"Confirm product, region and account rights with the vendor. Do not retry through a different exit.", "请向厂商核对产品、地区和账户权益，不要改换出口重试。"},
	"control":     {"Use an independent local admin channel or a directly attached screen and keyboard. Keep the saved plan, check power and services, then verify a fresh management session and the same exit before manual recovery.", "使用独立本地管理通道或直连显示器和键盘。保留已保存的方案，核对供电与服务，新建管理会话并确认原出口后再手动恢复。"},
}

// Required returns check names for a single observation. A pure client does
// not require a hardware gateway and a direct exit has no upstream hop.
func Required(access, exit, service string) ([]string, error) {
	if (access != "gateway" && access != "client") ||
		(exit != "local" && exit != "hub" && exit != "provider") ||
		(service != "https" && service != "sunlogin" && service != "routed-api") {
		return nil, ErrSnapshot
	}
	keys := []string{"device", "link"}
	if service == "routed-api" {
		keys = append(keys, "localRouter", "outbound")
	}
	if access == "gateway" {
		keys = append(keys, "gateway")
	}
	keys = append(keys, "carrier", "daemon", "dns")
	if exit != "local" {
		keys = append(keys, "hub")
	}
	if exit == "provider" {
		keys = append(keys, "provider")
	}
	keys = append(keys, "tcp", "tls", "response", "source")
	if service == "sunlogin" {
		keys = append(keys, "entitlement", "login", "presence", "session", "transfer")
	}
	if service == "routed-api" {
		keys = append(keys, "forwarded")
	}
	return append(keys, "control"), nil
}

// Assess evaluates evidence only. Failure findings describe observations, not
// a root cause. A broken management plane does not imply a broken data plane.
func Assess(s Snapshot, now time.Time) (Report, error) {
	keys, err := Required(s.Access, s.Exit, s.Service)
	if err != nil || s.Schema != 1 || s.Checked < 1 || s.Checks == nil {
		return Report{}, ErrSnapshot
	}
	known := make(map[string]bool, len(keys))
	for _, key := range keys {
		known[key] = true
	}
	for name, value := range s.Checks {
		if !known[name] || (value != "pass" && value != "fail" && value != "unknown") {
			return Report{}, ErrSnapshot
		}
	}
	r := Report{Status: "unknown", Path: "unknown", Control: "unknown", RouteAction: "retain", Findings: []Finding{}, Unknown: []string{}}
	add := func(key string) { r.Findings = append(r.Findings, Finding{key, advice[key]}) }
	if s.Checked > now.Unix() || now.Unix()-s.Checked >= MaxAge {
		if s.Checked > now.Unix() {
			add("clock")
		} else {
			add("stale")
		}
		r.Unknown = keys
		add("control")
		return r, nil
	}
	r.Path = "pass"
	for _, key := range keys {
		state := s.Checks[key]
		if state == "" || state == "unknown" {
			state = "unknown"
			r.Unknown = append(r.Unknown, key)
		}
		if key == "control" {
			r.Control = state
			if state != "pass" {
				add(key)
			}
			continue
		}
		if state == "fail" {
			r.Path = "fail"
			add(key)
		} else if state == "unknown" && r.Path == "pass" {
			r.Path = "unknown"
		}
	}
	switch {
	case r.Path == "fail":
		r.Status = "failed"
	case r.Path == "unknown":
		r.Status = "unknown"
	case r.Control != "pass":
		r.Status = "degraded"
	default:
		r.Status = "healthy"
	}
	return r, nil
}
