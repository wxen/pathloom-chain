package chain

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRehearsal(t *testing.T) {
	tmpl, _ := nodeFixture(t)
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(root, "state")
	if e := Init(tmpl.cfg, dir, filepath.Join(root, "owner"), false); e != nil {
		t.Fatal(e)
	}
	prepareLAN(t, tmpl, dir)
	a, e := Open(tmpl.cfg, dir)
	if e != nil {
		t.Fatal(e)
	}
	issueTest(t, a.nodes, "Temporary", "device", "MATCH,REJECT", 5)
	a.Close()
	var output bytes.Buffer
	if CheckCopy(tmpl.cfg, dir, &output) == nil || output.Len() != 0 {
		t.Fatal("no copy marker")
	}
	if os.WriteFile(filepath.Join(dir, "rehearsal.flag"), []byte("offline-copy-v1\n"), 0600) != nil {
		t.Fatal("fixture")
	}
	if e := CheckCopy(tmpl.cfg, dir, &output); e != nil {
		t.Fatal(e)
	}
	var report map[string]any
	if json.Unmarshal(output.Bytes(), &report) != nil || report["nodes"] != float64(1) || report["gateways"] != float64(3) ||
		report["rehearsal"] != true || report["members"] != float64(0) || len(report) != 10 {
		t.Fatal(report)
	}
	if os.WriteFile(filepath.Join(dir, "lan.v1.json"), []byte("{}"), 0600) != nil {
		t.Fatal("fixture")
	}
	if CheckCopy(tmpl.cfg, dir, &output) == nil {
		t.Fatal("unreadable registration")
	}
	a, e = Open(tmpl.cfg, dir)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if a.lanAvailable() || a.nodes == nil || len(a.nodes.db.Credentials) != 1 {
		t.Fatal("optional adapter must fail independently")
	}
}
