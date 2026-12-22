package chain

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/wxen/pathloom-chain/internal/policy"
)

var (
	errNodeInput    = errors.New("Invalid node settings or unsupported request")
	errNodeConflict = errors.New("Settings changed. Refresh before saving")
	errNodeMissing  = errors.New("Item not found")
	errNodeInUse    = errors.New("Remove references before deleting this item")
	errNodeStorage  = errors.New("Secure storage unavailable")
	errNodeAccess   = errors.New("The requested credential or exit is unavailable")
)

func nodeAction(value string) string {
	switch strings.ToLower(value) {
	case "direct":
		return policy.Direct
	case "reject", "deny":
		return policy.Deny
	}
	return value
}

func parseNodePlan(source string) (policy.Plan, error) {
	var plan policy.Plan
	if len(source) > 32768 {
		return plan, errNodeInput
	}
	for index, line := range strings.Split(strings.TrimPrefix(source, "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		columns := strings.Split(line, ",")
		for pos := range columns {
			columns[pos] = strings.TrimSpace(columns[pos])
		}
		kind := strings.ToUpper(columns[0])
		if plan.Default != "" {
			return plan, fmt.Errorf("Line %d follows MATCH", index+1)
		}
		if len(columns) == 2 && kind == "MATCH" && columns[1] != "" {
			plan.Default = nodeAction(columns[1])
		} else if len(columns) == 3 && kind != "MATCH" {
			plan.Rules = append(plan.Rules, policy.Rule{Kind: kind, Value: columns[1], Action: nodeAction(columns[2])})
		} else {
			return plan, fmt.Errorf("Invalid line %d", index+1)
		}
	}
	return plan, nil
}

func (db *nodeDB) normalize(plan policy.Plan) (policy.Plan, error) {
	allowed := func(action string) bool {
		return action == policy.Direct || action == policy.Deny || db.Upstreams[action] != nil
	}
	if !allowed(plan.Default) || len(plan.Rules) > policy.MaxRules {
		return policy.Plan{}, errors.New("Set a valid default exit and use at most 128 rules")
	}
	output := policy.Plan{Rules: []policy.Rule{}, Default: plan.Default}
	for index, rule := range plan.Rules {
		bad := fmt.Errorf("Check rule %d for invalid destination, action or an earlier overlapping rule", index+1)
		if !allowed(rule.Action) {
			return policy.Plan{}, bad
		}
		switch rule.Kind {
		case "DOMAIN", "DOMAIN-SUFFIX":
			name, err := policy.Name(rule.Value)
			if err != nil {
				return policy.Plan{}, bad
			}
			rule.Value = name
			for _, prior := range output.Rules {
				if prior.Kind == "DOMAIN-SUFFIX" && (name == prior.Value || strings.HasSuffix(name, "."+prior.Value)) ||
					prior.Kind == "DOMAIN" && rule.Kind == "DOMAIN" && name == prior.Value {
					return policy.Plan{}, bad
				}
			}
		case "IP-CIDR", "IP-CIDR6":
			subnet, err := netip.ParsePrefix(rule.Value)
			if err != nil || subnet != subnet.Masked() || subnet.Addr().Is4In6() || subnet.Addr().Is4() != (rule.Kind == "IP-CIDR") {
				return policy.Plan{}, bad
			}
			rule.Value = subnet.String()
			for _, prior := range output.Rules {
				if prior.Kind != rule.Kind {
					continue
				}
				block, _ := netip.ParsePrefix(prior.Value)
				if block.Bits() <= subnet.Bits() && block.Contains(subnet.Addr()) {
					return policy.Plan{}, bad
				}
			}
		default:
			return policy.Plan{}, bad
		}
		output.Rules = append(output.Rules, rule)
	}
	return output, nil
}

func nodeDecision(plan policy.Plan, host string, ip netip.Addr) policy.Match {
	for index, rule := range plan.Rules {
		switch rule.Kind {
		case "DOMAIN", "DOMAIN-SUFFIX":
			if host == rule.Value || rule.Kind == "DOMAIN-SUFFIX" && strings.HasSuffix(host, "."+rule.Value) {
				return policy.Match{Index: index + 1, Action: rule.Action}
			}
		case "IP-CIDR", "IP-CIDR6":
			if network, err := netip.ParsePrefix(rule.Value); err == nil && network.Contains(ip) {
				return policy.Match{Index: index + 1, Action: rule.Action}
			}
		}
	}
	return policy.Match{Action: plan.Default}
}

func mentionsExit(plan policy.Plan, id string) bool {
	if plan.Default == id {
		return true
	}
	for _, rule := range plan.Rules {
		if rule.Action == id {
			return true
		}
	}
	return false
}

func previewNode(plan policy.Plan, request string) (map[string]any, error) {
	var host string
	address, err := netip.ParseAddr(request)
	if err != nil {
		host, err = policy.Name(request)
		if err != nil {
			return nil, errNodeInput
		}
	} else {
		address = address.Unmap()
	}
	result := nodeDecision(plan, host, address)
	pending := false
	for index, rule := range plan.Rules {
		if result.Index != 0 && result.Index <= index+1 {
			break
		}
		if !address.IsValid() && strings.HasPrefix(rule.Kind, "IP-CIDR") {
			pending = true
		}
	}
	return map[string]any{"ok": true, "action": result.Action, "index": result.Index, "needsAddress": pending}, nil
}
