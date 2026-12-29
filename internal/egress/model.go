package egress

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

type Policy struct {
	Group   string   `json:"group"`
	Members []string `json:"members"`
	Target  string   `json:"target"`
	Port    int      `json:"port"`
	Primary string   `json:"primary"`
	Backup  string   `json:"backup"`
}
type Plan struct {
	Hub        string            `json:"hub"`
	Revision   int64             `json:"revision"`
	Policies   []Policy          `json:"policies"`
	Sources    map[string]string `json:"sources,omitempty"`
	Report     *Report           `json:"report,omitempty"`
	ReportedAt *time.Time        `json:"reported_at,omitempty"`
}
type Report struct {
	Revision int64    `json:"revision"`
	Results  []Result `json:"results"`
}
type Result struct {
	IPs    []string `json:"ips"`
	Line   string   `json:"line"`
	Reason string   `json:"reason"`
}

var label = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$")
var domain = regexp.MustCompile("^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?[.])+[a-z][a-z0-9-]{0,62}$")

func External(s string) bool {
	ip, err := netip.ParseAddr(s)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	b := ip.As4()
	return b[0] != 0 && b[0] < 224 && !(b[0] == 100 && b[1] >= 64 && b[1] <= 127) && !(b[0] == 198 && (b[1] == 18 || b[1] == 19)) && !(b[0] == 192 && b[1] == 0 && b[2] == 0)
}

func Validate(policies []Policy, sources map[string]string) error {
	if len(policies) > 16 {
		return fmt.Errorf("最多 16 条策略")
	}
	seen := map[string]bool{}
	for i, r := range policies {
		if strings.TrimSpace(r.Group) == "" || len(r.Group) > 96 || len(r.Members) == 0 || len(r.Members) > 254 || r.Port < 1 || r.Port > 65535 || !label.MatchString(r.Primary) || r.Backup == r.Primary || (r.Backup != "" && !label.MatchString(r.Backup)) {
			return fmt.Errorf("策略 %d：请检查组名、成员、端口与线路", i+1)
		}
		if seen[r.Target] || len(r.Target) > 253 || (!External(r.Target) && !domain.MatchString(r.Target)) {
			return fmt.Errorf("策略 %d：目标重复或不是有效外部 IPv4 / 域名", i+1)
		}
		seen[r.Target] = true
		members := map[string]bool{}
		for _, id := range r.Members {
			if sources[id] == "" || members[id] {
				return fmt.Errorf("成员无效或重复")
			}
			members[id] = true
		}
	}
	return nil
}
func (p Plan) Routes(device string) []string {
	if p.Report == nil || p.Report.Revision != p.Revision || len(p.Report.Results) != len(p.Policies) {
		return nil
	}
	var routes []string
	seen := map[string]bool{}
	for i, r := range p.Policies {
		for _, id := range r.Members {
			if device == "" || device == id {
				for _, ip := range p.Report.Results[i].IPs {
					if !seen[ip] && External(ip) {
						routes = append(routes, ip+"/32")
						seen[ip] = true
					}
				}
				break
			}
		}
	}
	return routes
}
