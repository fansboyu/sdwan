package agent

import (
	"englishlisten/sdwan/internal/egress"
	"strings"
	"testing"
)

func TestExitRules(t *testing.T) {
	p := egress.Plan{Policies: []egress.Policy{{Members: []string{"east"}}}, Sources: map[string]string{"east": "100.64.1.2", "west": "100.64.1.3"}}
	result := &egress.Report{Results: []egress.Result{{IPs: []string{"198.51.100.10"}}}}
	lines := map[string]exitLine{"wan": {Interface: "eth1", Mark: 173}}
	rules := exitRules("sdwan0", p, result, lines)
	if len(rules["nat"]) != 0 || len(rules["filter"]) != 1 || !strings.HasSuffix(rules["filter"][0], "DROP") {
		t.Fatal(rules)
	}
	result.Results[0].Line = "wan"
	rules = exitRules("sdwan0", p, result, lines)
	if len(rules["nat"]) != 1 || rules["nat"][0] != "-s 100.64.1.2 -d 198.51.100.10 -o eth1 -m mark --mark 173 -j MASQUERADE" || !strings.Contains(rules["mangle"][0], "--set-mark 173") || !strings.HasSuffix(rules["filter"][2], "DROP") {
		t.Fatal(rules)
	}
}
