package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"englishlisten/sdwan/internal/egress"
	"golang.org/x/sys/unix"
)

// Line names are controlled by the tenant; interface names and marks are local only.
type exitLine struct {
	Interface string `json:"interface"`
	Mark      int    `json:"mark"`
}

var exitIface = regexp.MustCompile("^[a-zA-Z0-9_.-]{1,15}$")

func lineReachable(ctx context.Context, line exitLine, ip string, port int) bool {
	if line.Mark < 0 || line.Mark > 2147483647 || !exitIface.MatchString(line.Interface) || line.Interface == "lo" {
		return false
	}
	d := net.Dialer{Timeout: 1200 * time.Millisecond, Control: func(_, _ string, c syscall.RawConn) error {
		var e error
		err := c.Control(func(fd uintptr) {
			e = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_MARK, line.Mark)
			if e == nil {
				e = unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, line.Interface)
			}
		})
		if err != nil {
			return err
		}
		return e
	}}
	conn, err := d.DialContext(ctx, "tcp4", fmt.Sprintf("%s:%d", ip, port))
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func resolveExit(ctx context.Context, target string, exclude map[string]bool) ([]string, error) {
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", target)
	if err != nil || len(addrs) == 0 || len(addrs) > 16 {
		return nil, fmt.Errorf("DNS unavailable or too many addresses")
	}
	seen := map[string]bool{}
	var ips []string
	for _, a := range addrs {
		ip := a.Unmap().String()
		if !egress.External(ip) || exclude[ip] {
			return nil, fmt.Errorf("reserved or transport address")
		}
		if !seen[ip] {
			ips = append(ips, ip)
			seen[ip] = true
		}
	}
	sort.Strings(ips)
	return ips, nil
}

func exitExclusions(ctx context.Context, cfg Config) (map[string]bool, error) {
	excluded := map[string]bool{}
	u, err := url.Parse(cfg.ControllerURL)
	if err != nil {
		return nil, err
	}
	hosts := map[string]bool{u.Hostname(): true}
	add := func(ep string) {
		if h, _, e := net.SplitHostPort(ep); e == nil {
			hosts[h] = true
		}
	}
	if m := cfg.LastNetmap; m != nil {
		for _, peer := range m.Peers {
			for _, ep := range peer.Endpoints {
				add(ep)
			}
		}
		if m.BootstrapPeer != nil {
			for _, ep := range m.BootstrapPeer.Endpoints {
				add(ep)
			}
		}
		for _, r := range m.RelayCandidates {
			add(r.Endpoint)
		}
	}
	for h := range hosts {
		ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", h)
		if e != nil {
			return nil, e
		}
		for _, ip := range ips {
			excluded[ip.Unmap().String()] = true
		}
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	for _, addr := range local {
		excluded[strings.Split(addr.String(), "/")[0]] = true
	}
	return excluded, nil
}

func applyEgress(ctx context.Context, cfg Config, p egress.Plan) (*egress.Report, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if p.Hub != cfg.DeviceID || !exitIface.MatchString(cfg.InterfaceName) {
		return nil, fmt.Errorf("unexpected egress hub")
	}
	lines := map[string]exitLine{}
	if data, e := os.ReadFile("/etc/sdwan/egress-lines.json"); e == nil {
		if err := json.Unmarshal(data, &lines); err != nil {
			lines = map[string]exitLine{}
		}
	}
	report := &egress.Report{Revision: p.Revision, Results: make([]egress.Result, len(p.Policies))}
	exclude, guardErr := exitExclusions(ctx, cfg)
	var wg sync.WaitGroup
	for i, r := range p.Policies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			result := &report.Results[i]
			ips, err := resolveExit(ctx, r.Target, exclude)
			if err != nil || guardErr != nil {
				result.Reason = "DNS or endpoint check failed"
				if p.Report != nil && p.Report.Revision == p.Revision && i < len(p.Report.Results) {
					result.IPs = p.Report.Results[i].IPs
				}
				return
			}
			result.IPs = ips
			for _, name := range []string{r.Primary, r.Backup} {
				line, ok := lines[name]
				if !ok || name == "" || line.Interface == cfg.InterfaceName {
					continue
				}
				healthy := true
				for _, ip := range ips {
					if !lineReachable(ctx, line, ip, r.Port) {
						healthy = false
						break
					}
				}
				if healthy {
					result.Line = name
					return
				}
			}
			result.Reason = "no healthy line"
		}()
	}
	wg.Wait()
	// Shared CDN addresses cannot be assigned two different policies.
	owner := map[string]int{}
	for i, row := range report.Results {
		for _, ip := range row.IPs {
			if j, found := owner[ip]; found {
				report.Results[j].Line = ""
				report.Results[j].Reason = "shared IP conflict"
				report.Results[i].Line = ""
				report.Results[i].Reason = "shared IP conflict"
			} else {
				owner[ip] = i
			}
		}
	}
	if readTrimmed("/proc/sys/net/ipv4/ip_forward") != "1" && len(p.Policies) > 0 {
		return nil, fmt.Errorf("enable IPv4 forwarding first")
	}
	if err := installExitRules(cfg.InterfaceName, p, report, lines); err != nil {
		return nil, err
	}
	return report, nil
}

func exitRules(wg string, p egress.Plan, r *egress.Report, lines map[string]exitLine) map[string][]string {
	rules := map[string][]string{}
	for i, result := range r.Results {
		for _, ip := range result.IPs {
			if !egress.External(ip) {
				continue
			}
			match := "-i " + wg + " -d " + ip + "/32"
			if result.Line != "" {
				line := lines[result.Line]
				for _, id := range p.Policies[i].Members {
					src, err := netip.ParseAddr(p.Sources[id])
					if err != nil || !src.Is4() {
						continue
					}
					from := match + " -s " + src.String() + "/32"
					marked := fmt.Sprintf(" -m mark --mark %d", line.Mark)
					rules["mangle"] = append(rules["mangle"], from+fmt.Sprintf(" -j MARK --set-mark %d", line.Mark))
					rules["filter"] = append(rules["filter"], from+" -o "+line.Interface+marked+" -j ACCEPT",
						"-i "+line.Interface+" -o "+wg+" -s "+ip+" -d "+src.String()+" -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT")
					rules["nat"] = append(rules["nat"], "-s "+src.String()+" -d "+ip+" -o "+line.Interface+marked+" -j MASQUERADE")
				}
			}
			rules["filter"] = append(rules["filter"], match+" -j DROP")
		}
	}
	return rules
}

func installExitRules(wg string, p egress.Plan, r *egress.Report, lines map[string]exitLine) error {
	rules := exitRules(wg, p, r, lines)
	// Replace only our dedicated chains. Keep a terminal deny per target even on permissive hosts.
	for _, table := range []string{"filter", "mangle", "nat"} {
		hook := map[string]string{"filter": "FORWARD", "mangle": "PREROUTING", "nat": "POSTROUTING"}[table]
		chain := "SDWAN_EXIT"
		var b strings.Builder
		fmt.Fprintf(&b, "*%s\n:%s - [0:0]\n-F %s\n", table, chain, chain)
		for _, rule := range rules[table] {
			fmt.Fprintf(&b, "-A %s %s\n", chain, rule)
		}
		if exec.Command("iptables", "-w", "3", "-t", table, "-C", hook, "-j", chain).Run() != nil {
			fmt.Fprintf(&b, "-I %s 1 -j %s\n", hook, chain)
		}
		b.WriteString("COMMIT\n")
		cmd := exec.Command("iptables-restore", "-w", "3", "--noflush")
		cmd.Stdin = strings.NewReader(b.String())
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %s: %w", table, out, err)
		}
	}
	return nil
}
