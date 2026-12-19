package chain

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// Optional local integration: a trusted collector reads a fixed, private
// settings file. The controller cannot run a collector or supply user code.
type observationSettings struct {
	Schema   int      `json:"schema"`
	Revision uint64   `json:"revision"`
	Disabled []string `json:"disabled"`
}
type observationView struct {
	Options  []choice            `json:"options"`
	Settings observationSettings `json:"settings"`
	Ready    bool                `json:"ready"`
	Applied  bool                `json:"applied"`
}

func (c *Config) validOptions() bool {
	if len(c.OptionalChecks) == 0 {
		return true
	}
	if c.Role != Site || !filepath.IsAbs(c.Report) || filepath.Clean(c.Report) != c.Report ||
		filepath.Base(c.Report) == "check-options.json" || len(c.OptionalChecks) > 48 {
		return false
	}
	ids := map[string]bool{}
	for _, q := range c.OptionalChecks {
		if !checkID.MatchString(q.ID) || !validLabel(q.Label, 42) || ids[q.ID] {
			return false
		}
		ids[q.ID] = true
	}
	return true
}
func (a *App) optionsPath() (string, error) {
	if a.cfg.Role != Site || len(a.cfg.OptionalChecks) == 0 || !a.cfg.validOptions() {
		return "", errScope
	}
	dir := filepath.Dir(a.cfg.Report)
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errInternal
	}
	return filepath.Join(dir, "check-options.json"), nil
}
func (a *App) validSelection(ids []string) bool {
	if ids == nil || len(ids) > len(a.cfg.OptionalChecks) {
		return false
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) || !slices.ContainsFunc(a.cfg.OptionalChecks, func(c choice) bool { return c.ID == id }) {
			return false
		}
	}
	return true
}
func (a *App) loadSelection(path string) (observationSettings, error) {
	initial := observationSettings{Schema: 1, Disabled: []string{}}
	info, e := os.Lstat(path)
	if errors.Is(e, os.ErrNotExist) {
		return initial, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return initial, errInternal
	}
	data, e := readLimited(path, 8192)
	var stored observationSettings
	if e != nil || decode(data, &stored) != nil || stored.Schema != 1 || stored.Revision > 1<<52 ||
		!a.validSelection(stored.Disabled) {
		return initial, errInternal
	}
	return stored, nil
}
func (a *App) observationView(applied uint64, available bool) *observationView {
	if a.cfg.Role != Site || len(a.cfg.OptionalChecks) == 0 {
		return nil
	}
	a.observationMu.Lock()
	defer a.observationMu.Unlock()
	out := &observationView{Options: a.cfg.OptionalChecks}
	path, e := a.optionsPath()
	if e != nil {
		return out
	}
	state, e := a.loadSelection(path)
	if e != nil {
		return out
	}
	out.Settings = state
	out.Ready = true
	out.Applied = available && state.Revision == applied
	return out
}
func (a *App) selectChecks(version uint64, ids []string) error {
	a.observationMu.Lock()
	defer a.observationMu.Unlock()
	path, e := a.optionsPath()
	if e != nil {
		return e
	}
	current, e := a.loadSelection(path)
	if e != nil {
		return e
	}
	if current.Revision != version || version >= 1<<52 {
		return errConflict
	}
	if !a.validSelection(ids) {
		return errInvalid
	}
	next := observationSettings{Schema: 1, Revision: version + 1, Disabled: slices.Clone(ids)}
	slices.Sort(next.Disabled)
	raw, e := json.Marshal(next)
	if e != nil {
		return errInternal
	}
	if e = atomicFile(path, raw); e != nil {
		if errors.Is(e, errSync) {
			return e
		}
		return errInternal
	}
	return nil
}
