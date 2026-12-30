package agent

import (
	"context"
	"encoding/json"
	"englishlisten/sdwan/internal/safefile"
	"englishlisten/sdwan/internal/version"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"time"
)

type Diagnostic struct {
	SyncState            string         `json:"sync_state"`
	Version              string         `json:"version"`
	OS                   string         `json:"os"`
	CreatedAt            time.Time      `json:"created_at"`
	Control              string         `json:"control"`
	LastSyncAt           *time.Time     `json:"last_sync_at,omitempty"`
	LastApplyAt          *time.Time     `json:"last_apply_at,omitempty"`
	TunnelPresent        bool           `json:"tunnel_present"`
	NetmapVersion        int64          `json:"netmap_version"`
	AppliedConfigVersion *int64         `json:"applied_config_version,omitempty"`
	Route                string         `json:"route"`
	Service              string         `json:"service"`
	Gateways             []GatewayCheck `json:"gateways,omitempty"`
}
type GatewayCheck struct {
	TargetReachable  bool `json:"target_reachable"`
	Enabled          bool `json:"enabled"`
	InterfaceMatches bool `json:"interface_matches"`
	ServiceProbes    int  `json:"service_probes"`
}

func Diagnose(ctx context.Context, path, target string) (Diagnostic, error) {
	cfg, err := LoadConfig(path)
	if err != nil {
		return Diagnostic{}, fmt.Errorf("unable to read local enrollment config")
	}
	result := Diagnostic{Version: version.Version, OS: runtime.GOOS, CreatedAt: time.Now().UTC(), LastSyncAt: cfg.LastSyncAt, LastApplyAt: cfg.LastApplyAt, NetmapVersion: cfg.NetmapVersion, Control: "unreachable", Route: "not_tested", Service: "not_tested"}
	if cfg.LastApplyAt != nil && cfg.LastNetmap != nil {
		v := cfg.LastNetmap.Version
		result.AppliedConfigVersion = &v
	}
	result.SyncState = cfg.SyncState
	if result.SyncState == "" {
		result.SyncState = "not_synced"
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var ready struct{ Status string }
	if err := NewAPIClient(cfg.ControllerURL).doJSON(probeCtx, "GET", "/readyz", "", nil, &ready); err == nil && ready.Status == "ready" {
		result.Control = "ready"
	}
	if _, err := net.InterfaceByName(cfg.InterfaceName); err == nil {
		result.TunnelPresent = true
	}
	for _, g := range cfg.SubnetGateways {
		if g.BusinessEgress {
			continue
		}
		status, err := CheckSubnetGatewayStatus(g)
		result.Gateways = append(result.Gateways, GatewayCheck{Enabled: err == nil && status.Enabled, InterfaceMatches: status.RouteMatchesOutInterface, TargetReachable: status.LANTargetReachable, ServiceProbes: len(status.ServiceProbes)})
	}
	if target != "" {
		addr, err := netip.ParseAddrPort(target)
		if err != nil || addr.Port() == 0 || !addr.Addr().Is4() {
			return result, fmt.Errorf("expected IPv4:port")
		}
		allowed := false
		for _, r := range cfg.LastRoutes {
			if p, e := netip.ParsePrefix(r); e == nil && p.Contains(addr.Addr()) {
				allowed = true
			}
		}
		if !allowed {
			result.Route = "outside_applied_routes"
			return result, nil
		}
		if !targetUsesTunnel(probeCtx, cfg.InterfaceName, addr.Addr().String()) {
			result.Route = "not_via_tunnel"
			return result, nil
		}
		result.Route = "via_tunnel"
		c, e := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(probeCtx, "tcp4", addr.String())
		result.Service = "unreachable"
		if e == nil {
			c.Close()
			result.Service = "reachable"
		}
	}
	return result, nil
}
func WriteDiagnostic(ctx context.Context, config, target, out string) error {
	report, err := Diagnose(ctx, config, target)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return safefile.Write(out, data, 0600)
}

type Resource struct {
	Name   string `json:"name"`
	Target string `json:"target"`
}

func ReadResources(ctx context.Context, config string) ([]Resource, error) {
	cfg, err := LoadConfig(config)
	if err != nil {
		return nil, err
	}
	var result struct {
		Resources []Resource `json:"resources"`
	}
	err = NewAPIClient(cfg.ControllerURL).doJSON(ctx, "GET", "/api/v1/resources", cfg.DeviceToken, nil, &result)
	return result.Resources, err
}
