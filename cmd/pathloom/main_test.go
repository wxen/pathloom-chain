package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOperatorCommands(t *testing.T) {
	old := os.Args
	t.Cleanup(func() { os.Args = old })
	cfg := filepath.Join("..", "..", "examples", "local.json")
	root := t.TempDir()
	state := filepath.Join(root, "state")
	owner := filepath.Join(root, "owner")
	cases := []struct {
		args []string
		ok   bool
	}{
		{nil, false},
		{[]string{"validate", "-config", cfg}, true},
		{[]string{"validate", "-config", cfg, "unexpected"}, false},
		{[]string{"unknown", "-config", cfg}, false},
		{[]string{"init", "-config", cfg, "-state", state, "-bundle", owner}, true},
		{[]string{"init", "-config", cfg, "-state", state, "-bundle", owner}, false},
		{[]string{"renew-local", "-config", cfg, "-state", state, "-bundle", filepath.Join(root, "new-trust")}, true},
		{[]string{"reset-admin", "-config", cfg, "-state", state, "-bundle", filepath.Join(root, "new-owner")}, true},
		{[]string{"fetch", "-state", state, "-site", "studio", "-port", "3", "-domain", "local.example.test"}, false},
		{[]string{"serve", "-config", cfg, "-state", filepath.Join(root, "empty")}, false},
	}
	for _, tc := range cases {
		os.Args = append([]string{"pathloom"}, tc.args...)
		if err := run(); (err == nil) != tc.ok {
			t.Errorf("unexpected result for %v: %v", tc.args, err)
		}
	}
}
