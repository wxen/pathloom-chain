package compatibility

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) Snapshot {
	t.Helper()
	input, err := os.Open("examples/control-offline.json")
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	s, err := Decode(input)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestIndependentManagement(t *testing.T) {
	s := fixture(t)
	now := time.Unix(s.Checked, 0)
	r, err := Assess(s, now)
	if err != nil || r.Status != "degraded" || r.Path != "pass" || r.Control != "fail" || r.RouteAction != "retain" ||
		len(r.Findings) != 1 || r.Findings[0].Check != "control" {
		t.Fatal(r, err)
	}
	s.Checks["control"] = "pass"
	r, err = Assess(s, now)
	if err != nil || r.Status != "healthy" || len(r.Unknown) != 0 || len(r.Findings) != 0 {
		t.Fatal(r, err)
	}
	keys, err := Required(s.Access, s.Exit, s.Service)
	if err != nil || len(keys) != len(s.Checks) {
		t.Fatal(keys, err)
	}
	for _, check := range keys {
		s.Checks[check] = "fail"
		r, err := Assess(s, now)
		if err != nil || len(r.Findings) != 1 || r.Findings[0].Check != check ||
			r.Findings[0].Advice.EN == "" || r.Findings[0].Advice.ZH == "" || r.RouteAction != "retain" {
			t.Fatal(check, r, err)
		}
		if check != "control" && (r.Path != "fail" || r.Status != "failed" || r.Control != "pass") {
			t.Fatal(check, r)
		}
		delete(s.Checks, check)
		r, err = Assess(s, now)
		if err != nil || !slices.Equal(r.Unknown, []string{check}) || r.Status == "healthy" || r.RouteAction != "retain" {
			t.Fatal(check, r, err)
		}
		s.Checks[check] = "pass"
	}
}

func TestLocalRouterAndForwardingAreIndependent(t *testing.T) {
	for _, access := range []string{"client", "gateway"} {
		for _, exit := range []string{"local", "hub", "provider"} {
			keys, err := Required(access, exit, "routed-api")
			if err != nil {
				t.Fatal(err)
			}
			const at = 1700000000
			now := time.Unix(at, 0)
			s := Snapshot{Schema: 1, Checked: at, Access: access, Exit: exit, Service: "routed-api", Checks: map[string]string{}}
			for _, name := range keys {
				s.Checks[name] = "pass"
			}
			for _, key := range []string{"localRouter", "outbound", "forwarded"} {
				if !slices.Contains(keys, key) {
					t.Fatal(key)
				}
				delete(s.Checks, key)
				report, e := Assess(s, now)
				if e != nil || report.Path != "unknown" || report.Control != "pass" || report.RouteAction != "retain" {
					t.Fatal(key, report, e)
				}
				s.Checks[key] = "fail"
				report, e = Assess(s, now)
				if e != nil || report.Path != "fail" || report.Control != "pass" || report.RouteAction != "retain" ||
					len(report.Findings) != 1 || report.Findings[0].Check != key ||
					report.Findings[0].Advice.EN == "" || report.Findings[0].Advice.ZH == "" {
					t.Fatal(key, report, e)
				}
				s.Checks[key] = "pass"
			}
			r, e := Assess(s, now)
			if e != nil || r.Status != "healthy" || r.RouteAction != "retain" {
				t.Fatal(r, e)
			}
			s.Service = "https"
			if _, e = Assess(s, now); e != ErrSnapshot {
				t.Fatal("unrelated evidence accepted")
			}
		}
	}
}

func TestTCPAndPresenceCannotEstablishHealth(t *testing.T) {
	s := fixture(t)
	now := time.Unix(s.Checked, 0)
	s.Checks = map[string]string{"tcp": "pass", "presence": "pass", "control": "pass"}
	r, err := Assess(s, now)
	if err != nil || r.Status != "unknown" || r.Path != "unknown" || !slices.Contains(r.Unknown, "source") ||
		!slices.Contains(r.Unknown, "transfer") || !slices.Contains(r.Unknown, "response") {
		t.Fatal(r, err)
	}
	s.Checks["link"] = "fail"
	s.Checks["provider"] = "fail"
	r, err = Assess(s, now)
	if err != nil || r.Path != "fail" || len(r.Findings) != 2 || r.Findings[0].Check != "link" ||
		r.Findings[1].Check != "provider" || r.RouteAction != "retain" {
		t.Fatal(r, err)
	}
}

func TestInactiveStagesAndStaleEvidence(t *testing.T) {
	s := Snapshot{Schema: 1, Access: "client", Exit: "local", Service: "https", Checked: 1700000000, Checks: map[string]string{}}
	keys, err := Required(s.Access, s.Exit, s.Service)
	if err != nil || slices.Contains(keys, "hub") || slices.Contains(keys, "gateway") || slices.Contains(keys, "provider") || slices.Contains(keys, "login") {
		t.Fatal(keys, err)
	}
	for _, k := range keys {
		s.Checks[k] = "pass"
	}
	r, err := Assess(s, time.Unix(s.Checked+MaxAge-1, 0))
	if err != nil || r.Status != "healthy" {
		t.Fatal(r, err)
	}
	for seconds, reason := range map[int64]string{-1: "clock", MaxAge: "stale", 3600: "stale"} {
		r, err := Assess(s, time.Unix(s.Checked+seconds, 0))
		if err != nil || r.Status != "unknown" || r.Path != "unknown" || r.Control != "unknown" ||
			!slices.Equal(r.Unknown, keys) || len(r.Findings) != 2 || r.Findings[0].Check != reason || r.RouteAction != "retain" {
			t.Fatal(r, err)
		}
	}
	s.Checks["provider"] = "pass"
	if _, err := Assess(s, time.Unix(s.Checked, 0)); err != ErrSnapshot {
		t.Fatal("irrelevant check accepted")
	}
}

func TestMalformedEvidence(t *testing.T) {
	const example = `{"schema":1,"checked":1700000000,"exit":"hub","access":"gateway","service":"https","checks":{"tcp":"pass"}}`
	for _, invalid := range []string{
		"", example + example, example + "!", strings.Repeat(" ", 4096) + example,
		strings.Replace(example, "tcp", "TCP", 1), strings.Replace(example, "access", "Access", 1),
		strings.Replace(example, `"schema":1`, `"schema":1,"schema":1`, 1),
		strings.Replace(example, `"tcp":"pass"`, `"tcp":"fail","\u0074cp":"pass"`, 1),
		strings.Replace(example, `"tcp":"pass"`, `"secret":"pass"`, 1),
		strings.Replace(example, `"pass"`, `null`, 1), strings.Replace(example, `"pass"`, `"online"`, 1),
		strings.Replace(example, `"hub"`, `"automatic"`, 1),
		strings.Replace(example, `"checked":1700000000`, `"checked":0`, 1),
		strings.Replace(example, `"schema":1`, `"schema":1,"note":"extra"`, 1),
	} {
		s, err := Decode(strings.NewReader(invalid))
		if err == nil {
			_, err = Assess(s, time.Unix(1700000000, 0))
		}
		if err != ErrSnapshot {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
