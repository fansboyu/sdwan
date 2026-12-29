package agent

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

// SyncCycleOptions contains the platform-specific parts of one controller
// synchronization cycle. Platform runners keep ownership of WireGuard and
// route configuration while sharing the controller and netmap lifecycle.
type SyncCycleOptions struct {
	OnUnauthorized        func()
	ConfigPath            string
	WGPath                string
	ClientVersion         string
	Detector              EndpointDetector
	PeerStats             []PeerStat
	SubnetGatewayStatuses []SubnetGatewayStatus
	IncludeSubnetGateways bool
	ForceApply            bool
	IsStarted             func() bool
	ApplyNetmap           func(context.Context, *Config, Netmap) error
}

// RunSyncCycle polls the controller, applies a changed netmap when needed,
// and persists the resulting local state. It returns the controller's next
// polling interval (or 15 seconds when the response omits one).
func RunSyncCycle(ctx context.Context, opts SyncCycleOptions) (time.Duration, error) {
	requestedWGPath := opts.WGPath
	if opts.ConfigPath == "" {
		opts.ConfigPath = DefaultConfigPath
	}
	if opts.WGPath == "" {
		opts.WGPath = DefaultWireGuardConfigPath
	}
	if opts.ApplyNetmap == nil {
		opts.ApplyNetmap = func(ctx context.Context, cfg *Config, netmap Netmap) error {
			return applyNetmap(ctx, DaemonOptions{WGPath: opts.WGPath, Apply: true}, cfg, netmap)
		}
	}
	if opts.IsStarted == nil {
		opts.IsStarted = func() bool { return true }
	}

	cfg, err := LoadConfig(opts.ConfigPath)
	if err != nil {
		return 0, err
	}
	if cfg.LastConfigPath == "" && requestedWGPath != "" {
		cfg.LastConfigPath = requestedWGPath
	}
	if opts.ClientVersion != "" {
		cfg.ClientVersion = opts.ClientVersion
	}

	client := NewAPIClient(cfg.ControllerURL)
	detector := opts.Detector
	if detector.Timeout <= 0 {
		detector.Timeout = 3 * time.Second
	}
	endpoints := detector.Detect(ctx, cfg)
	peerStats := opts.PeerStats
	if peerStats == nil {
		peerStats, _ = CollectPeerStats(cfg.InterfaceName)
	}
	cfg.PathQualities = RefreshPathQualitiesFromStats(cfg.PathQualities, peerStats)

	subnetGateways := opts.SubnetGatewayStatuses
	if opts.IncludeSubnetGateways {
		subnetGateways = collectSubnetGatewayStatuses(cfg)
	}
	pollResp, err := client.Poll(ctx, cfg.DeviceToken, PollRequest{
		EgressReport:         cfg.EgressReport,
		CurrentNetmapVersion: cfg.NetmapVersion,
		ClientVersion:        cfg.ClientVersion,
		OSVersion:            cfg.OSVersion,
		Endpoints:            endpoints,
		AdvertiseRoutes:      cfg.AdvertiseRoutes,
		SubnetGateways:       subnetGateways,
		PeerStats:            peerStats,
		PathQuality:          PathQualityReports(cfg.PathQualities),
		AppliedPaths:         cfg.AppliedPaths,
	})
	if err != nil {
		state := "controller_unreachable"
		var apiErr *APIError
		if errors.As(err, &apiErr) && (apiErr.Status == 401 || apiErr.Status == 403) {
			state = "revoked"
			if opts.OnUnauthorized != nil {
				opts.OnUnauthorized()
			} else if downErr := DownWireGuardTunnel(cfg.InterfaceName); downErr != nil {
				log.Printf("device disabled; tunnel cleanup requires attention")
			}
		}
		_ = UpdateConfig(opts.ConfigPath, func(c *Config) error { c.SyncState = state; return nil })
		return 0, err
	}
	if pollResp.Upgrade.Required {
		return 30 * time.Second, fmt.Errorf("client upgrade required; preserving last applied configuration")
	}
	if opts.IncludeSubnetGateways && pollResp.Egress != nil {
		if report, e := applyEgress(ctx, cfg, *pollResp.Egress); e != nil {
			log.Printf("business egress: %v", e)
			cfg.EgressReport = nil
		} else {
			cfg.EgressReport = report
		}
	}
	interval := time.Duration(pollResp.PollIntervalSeconds) * time.Second
	now := time.Now().UTC()
	cfg.LastSyncAt = &now
	cfg.SyncState = "synced"
	if interval <= 0 {
		interval = 15 * time.Second
	}

	if !pollResp.NetmapChanged && !opts.ForceApply && opts.IsStarted() {
		if cfg.LastNetmap != nil {
			cfg.AppliedPaths = AppliedPathReports(ctx, *cfg.LastNetmap, cfg.InterfaceName)
		}
		if err := saveSyncResult(opts.ConfigPath, cfg); err != nil {
			return interval, err
		}
		log.Printf("poll ok: status=%s version=%d endpoints=%d", pollResp.DeviceStatus, pollResp.NetmapVersion, len(endpoints))
		return interval, nil
	}

	netmap, err := client.Netmap(ctx, cfg.DeviceToken)
	if err != nil {
		return interval, err
	}
	cfg.PathQualities = UpdatePathQualitiesFromNetmap(netmap, peerStats, cfg.PathQualities)
	if err := opts.ApplyNetmap(ctx, &cfg, netmap); err != nil {
		_ = UpdateConfig(opts.ConfigPath, func(c *Config) error { c.SyncState = "apply_failed"; return nil })
		return interval, err
	}
	cfg.LastNetmap = &netmap
	cfg.LastApplyAt = &now
	cfg.NetmapVersion = netmap.Version
	cfg.AppliedPaths = AppliedPathReports(ctx, netmap, cfg.InterfaceName)
	if err := saveSyncResult(opts.ConfigPath, cfg); err != nil {
		return interval, err
	}
	log.Printf("netmap applied: version=%d role=%s peers=%d endpoints=%d bootstrap=%v",
		netmap.Version, defaultString(netmap.Self.SiteRole, "client"), len(netmap.Peers), len(endpoints), netmap.BootstrapPeer != nil)
	return interval, nil
}

// Gateway CLI changes may have been saved while the poll was in flight.
func saveSyncResult(path string, cfg Config) error {
	return UpdateConfig(path, func(current *Config) error {
		if current.DeviceToken != cfg.DeviceToken {
			return fmt.Errorf("device changed during sync")
		}
		if current.ControllerURL != cfg.ControllerURL || current.PrivateKey != cfg.PrivateKey {
			return fmt.Errorf("enrollment changed during sync")
		}
		current.NetmapVersion = cfg.NetmapVersion
		current.LastNetmap = cfg.LastNetmap
		current.LastRoutes = cfg.LastRoutes
		current.LastConfigPath = cfg.LastConfigPath
		current.AppliedPaths = cfg.AppliedPaths
		current.PathQualities = cfg.PathQualities
		current.LastSyncAt = cfg.LastSyncAt
		current.LastApplyAt = cfg.LastApplyAt
		current.SyncState = cfg.SyncState
		current.EgressReport = cfg.EgressReport
		current.ClientVersion = cfg.ClientVersion
		return nil
	})
}
