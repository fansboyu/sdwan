package agent

import (
	"context"
	"encoding/json"
	"os/exec"
)

func targetUsesTunnel(ctx context.Context, iface, ip string) bool {
	b, e := exec.CommandContext(ctx, "ip", "-j", "-4", "route", "get", ip).Output()
	var routes []struct {
		Dev string `json:"dev"`
	}
	return e == nil && json.Unmarshal(b, &routes) == nil && len(routes) == 1 && routes[0].Dev == iface
}
