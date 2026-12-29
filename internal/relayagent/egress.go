package relayagent

import (
	"context"
	"englishlisten/sdwan/internal/egress"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
)

// Dedicated policy table: never route the relay host's own traffic into a tenant.
func syncExitRoutes(ctx context.Context, iface string, routes []string) error {
	ip := func(args ...string) (string, error) {
		b, e := exec.CommandContext(ctx, "ip", append([]string{"-4"}, args...)...).CombinedOutput()
		if e != nil {
			return "", fmt.Errorf("relay egress: %s %w", b, e)
		}
		return string(b), nil
	}
	const table = "51879"
	rules, err := ip("rule", "show", "priority", "13079")
	if err != nil {
		return err
	}
	if rules == "" && len(routes) == 0 {
		return nil
	}
	if rules != "" && (!strings.Contains(rules, "iif "+iface+" ") || !strings.Contains(rules, "lookup "+table)) {
		return fmt.Errorf("relay egress rule priority occupied")
	}
	desired := map[string]bool{}
	for _, cidr := range routes {
		p, e := netip.ParsePrefix(cidr)
		if e != nil || p.Bits() != 32 || !egress.External(p.Addr().String()) {
			return fmt.Errorf("invalid relay destination %s", cidr)
		}
		desired[p.Addr().String()] = true
	}
	current, err := ip("route", "show", "table", table, "dev", iface, "proto", "197")
	if err != nil && !strings.Contains(err.Error(), "FIB table does not exist") {
		return err
	}
	for _, row := range strings.Split(current, "\n") {
		fields := strings.Fields(row)
		if len(fields) == 0 || !egress.External(fields[0]) {
			continue
		}
		if desired[fields[0]] {
			delete(desired, fields[0])
			continue
		}
		if _, e := ip("route", "del", fields[0]+"/32", "table", table, "dev", iface, "proto", "197"); e != nil {
			return e
		}
	}
	for addr := range desired {
		if _, e := ip("route", "add", addr+"/32", "table", table, "dev", iface, "proto", "197"); e != nil {
			return e
		}
	}
	if rules == "" {
		_, err = ip("rule", "add", "priority", "13079", "iif", iface, "lookup", table)
	} else if len(routes) == 0 {
		_, err = ip("rule", "del", "priority", "13079", "iif", iface, "lookup", table)
	}
	return err
}
