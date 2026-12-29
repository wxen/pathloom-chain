// Package compatibility provides offline route templates and health assessments.
// It performs no network I/O and has no authority to apply a configuration.
package compatibility

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/wxen/pathloom-chain/internal/policy"
)

//go:embed catalog.json
var catalog []byte

// Text contains interface copy for English and Simplified Chinese clients.
type Text struct {
	EN string `json:"en"`
	ZH string `json:"zh"`
}

// Group describes a single optional purpose and transport. Candidate endpoints
// require independent verification for the installed edition and version.
type Group struct {
	ID        string   `json:"id"`
	Purpose   Text     `json:"purpose"`
	Hosts     []string `json:"hosts"`
	Network   string   `json:"network"`
	Port      int      `json:"port"`
	Candidate bool     `json:"candidate,omitempty"`
	Sources   []string `json:"sources,omitempty"`
	Notice    *Text    `json:"notice,omitempty"`
}

// Catalog returns independent data on every call so an editor cannot mutate
// the exporter's trusted choices by changing a previously returned slice.
func Catalog() []Group {
	var groups []Group
	if err := json.Unmarshal(catalog, &groups); err != nil {
		panic("invalid embedded compatibility catalog")
	}
	return groups
}

type Selection struct {
	Groups []string
	// Hosts narrows the selected groups. Only nil includes all their hosts.
	Hosts               []string
	AllowLocal          bool
	ConfirmedCandidates bool
}

var (
	ErrSelection = errors.New("choose known groups and exact hosts without duplicates")
	ErrConsent   = errors.New("explicit local egress consent required")
	ErrCandidate = errors.New("confirm candidate hosts and transport for this version first")
	ErrTransport = errors.New("classic web grants only support TCP 443")
	ErrFormat    = errors.New("choose mihomo, classic or domains")
)

func distinct(values []string) (map[string]bool, error) {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		if v == "" || set[v] {
			return nil, ErrSelection
		}
		set[v] = true
	}
	return set, nil
}

// Export returns a Mihomo rules sequence, a complete isolated classic policy,
// or the matching classic web.domains array. It never modifies an active plan.
func Export(format string, selection Selection) (string, error) {
	if !selection.AllowLocal {
		return "", ErrConsent
	}
	if format != "mihomo" && format != "classic" && format != "domains" {
		return "", ErrFormat
	}
	wanted, err := distinct(selection.Groups)
	if err != nil || len(wanted) == 0 {
		return "", ErrSelection
	}
	only, err := distinct(selection.Hosts)
	if err != nil || selection.Hosts != nil && len(only) == 0 {
		return "", ErrSelection
	}

	var output strings.Builder
	var names []string
	includedHosts := make(map[string]bool, len(only))
	for _, group := range Catalog() {
		if !wanted[group.ID] {
			continue
		}
		delete(wanted, group.ID)
		if group.Candidate && !selection.ConfirmedCandidates {
			return "", ErrCandidate
		}
		if format != "mihomo" && (group.Network != "tcp" || group.Port != 443) {
			return "", ErrTransport
		}
		included := false
		for _, host := range group.Hosts {
			if len(only) > 0 && !only[host] {
				continue
			}
			includedHosts[host] = true
			included = true
			names = append(names, host)
			switch format {
			case "mihomo":
				fmt.Fprintf(&output, "  - 'AND,((DOMAIN,%s),(NETWORK,%s),(DST-PORT,%d)),DIRECT'\n", host, strings.ToUpper(group.Network), group.Port)
			case "classic":
				fmt.Fprintf(&output, "DOMAIN,%s,DIRECT\n", host)
			}
		}
		if !included {
			return "", ErrSelection
		}
	}
	if len(wanted) > 0 || len(only) > 0 && len(includedHosts) != len(only) {
		return "", ErrSelection
	}
	switch format {
	case "classic":
		output.WriteString("MATCH,REJECT\n")
		// Validate against the same parser as the classic editor.
		if _, err := policy.Parse(output.String(), map[string]bool{policy.Direct: true, policy.Deny: true}); err != nil {
			return "", ErrSelection
		}
	case "domains":
		data, err := json.Marshal(names)
		if err != nil {
			return "", err
		}
		return string(data) + "\n", nil
	}
	return output.String(), nil
}
