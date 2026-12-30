package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"englishlisten/sdwan/internal/storage/sqlc"
	"englishlisten/sdwan/internal/version"
	"github.com/jackc/pgx/v5"
)

const (
	pathModeDirect       = "direct"
	pathModeAuto         = "auto"
	pathModeRelay        = "relay"
	minPathClientVersion = "v1.2.10"

	pathFailureWindow  = 30 * time.Second
	pathRecoveryWindow = 30 * time.Second
	pathRelayMinDwell  = 60 * time.Second
	relayHeartbeatTTL  = 15 * time.Second
	relayHandshakeTTL  = 120 * time.Second
)

type PeerStatReport struct {
	PublicKey       string     `json:"public_key"`
	LatestHandshake *time.Time `json:"latest_handshake_at,omitempty"`
	RxBytes         int64      `json:"rx_bytes"`
	TxBytes         int64      `json:"tx_bytes"`
}

type PathQualityReport struct {
	PeerDeviceID      string     `json:"peer_device_id"`
	PathType          string     `json:"path_type"`
	CurrentPath       bool       `json:"current_path"`
	Endpoint          string     `json:"endpoint"`
	LatestHandshakeAt *time.Time `json:"latest_handshake_at,omitempty"`
	RxBytes           int64      `json:"rx_bytes"`
	TxBytes           int64      `json:"tx_bytes"`
	LastRxAt          *time.Time `json:"last_rx_at,omitempty"`
	FailCount         int32      `json:"fail_count"`
	LastOKAt          *time.Time `json:"last_ok_at,omitempty"`
	LastFailedAt      *time.Time `json:"last_failed_at,omitempty"`
}

type AppliedPathReport struct {
	ClientDeviceID     string `json:"client_device_id"`
	Generation         int64  `json:"generation"`
	EffectivePath      string `json:"effective_path"`
	EffectiveRelayID   string `json:"effective_relay_id,omitempty"`
	VerificationStatus string `json:"verification_status"`
	VerificationError  string `json:"verification_error,omitempty"`
}

type PathAssignment struct {
	ClientDeviceID     string     `json:"client_device_id"`
	PeerVirtualIP      string     `json:"peer_virtual_ip"`
	DesiredPath        string     `json:"desired_path"`
	CurrentRelayID     string     `json:"current_relay_id,omitempty"`
	DesiredRelayID     string     `json:"desired_relay_id,omitempty"`
	State              string     `json:"state"`
	Generation         int64      `json:"generation"`
	VerifiedPath       string     `json:"verified_path"`
	VerifiedGeneration int64      `json:"verified_generation"`
	VerificationState  string     `json:"verification_state"`
	VerificationError  string     `json:"verification_error"`
	VerifiedAt         *time.Time `json:"verified_at,omitempty"`
}

func (s *Service) SetPathMode(ctx context.Context, user sqlc.User, mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != pathModeDirect && mode != pathModeAuto && mode != pathModeRelay {
		return errors.New("path_mode must be direct, auto, or relay")
	}
	if mode != pathModeDirect {
		relay := s.selectHealthyRelay(ctx, user.ID)
		if relay == nil {
			return errors.New("an active relay is required")
		}
		devices, err := s.store.Queries.ListDevicesByUser(ctx, user.ID)
		if err != nil {
			return err
		}
		for _, device := range devices {
			if device.Status == "active" && version.Compare(device.ClientVersion, minPathClientVersion) < 0 {
				return fmt.Errorf("device %s must upgrade to %s", device.Hostname, minPathClientVersion)
			}
		}
	}
	return s.store.WithTx(ctx, func(q *sqlc.Queries) error {
		if err := q.UpdateUserPathMode(ctx, user.ID, mode); err != nil {
			return err
		}
		if err := ensurePeerPathsWithQueries(ctx, q, user.ID, mode); err != nil {
			return err
		}
		if err := q.BumpNetmapVersion(ctx, user.ID); err != nil {
			return err
		}
		return recordAdminAudit(ctx, q, user.ID, "path.mode_changed", map[string]any{"mode": mode})
	})
}

func (s *Service) recordPathReports(ctx context.Context, device sqlc.Device, stats []PeerStatReport, applied []AppliedPathReport) error {
	for _, stat := range stats {
		if strings.TrimSpace(stat.PublicKey) == "" {
			continue
		}
		if err := s.store.Queries.UpsertDevicePeerStat(ctx, device.ID, strings.TrimSpace(stat.PublicKey), stat.LatestHandshake, stat.RxBytes, stat.TxBytes); err != nil {
			return err
		}
	}
	for _, item := range applied {
		if item.ClientDeviceID == "" || item.Generation <= 0 {
			continue
		}
		if item.EffectivePath != "" && item.EffectivePath != pathModeDirect && item.EffectivePath != pathModeRelay {
			continue
		}
		status := strings.ToLower(strings.TrimSpace(item.VerificationStatus))
		if status != "verified" && status != "failed" {
			status = "pending"
		}
		if err := s.store.Queries.UpsertAppliedPath(ctx, device.ID, item.ClientDeviceID, item.Generation, item.EffectivePath, item.EffectiveRelayID, status, item.VerificationError); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) recordPathQualityReports(ctx context.Context, device sqlc.Device, reports []PathQualityReport) error {
	for _, report := range reports {
		peerID := strings.TrimSpace(report.PeerDeviceID)
		pathType := strings.ToLower(strings.TrimSpace(report.PathType))
		if peerID == "" || (pathType != pathModeDirect && pathType != pathModeRelay) {
			continue
		}
		if err := s.store.Queries.UpsertDevicePathQuality(ctx, sqlc.UpsertDevicePathQualityParams{
			DeviceID:          device.ID,
			PeerDeviceID:      peerID,
			PathType:          pathType,
			CurrentPath:       report.CurrentPath,
			Endpoint:          strings.TrimSpace(report.Endpoint),
			LatestHandshakeAt: report.LatestHandshakeAt,
			RxBytes:           report.RxBytes,
			TxBytes:           report.TxBytes,
			LastRxAt:          report.LastRxAt,
			FailCount:         report.FailCount,
			LastOKAt:          report.LastOKAt,
			LastFailedAt:      report.LastFailedAt,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ensurePeerPaths(ctx context.Context, userID, mode string) error {
	return ensurePeerPathsWithQueries(ctx, s.store.Queries, userID, mode)
}

func ensurePeerPathsWithQueries(ctx context.Context, q *sqlc.Queries, userID, mode string) error {
	if err := q.RepairPathGenerations(ctx, userID); err != nil {
		return err
	}
	devices, err := q.ListDevicesByUser(ctx, userID)
	if err != nil {
		return err
	}
	var mainSite *sqlc.Device
	clients := make([]sqlc.Device, 0)
	for i := range devices {
		if devices[i].Status != "active" {
			continue
		}
		if devices[i].SiteRole == siteRoleMain {
			copy := devices[i]
			mainSite = &copy
		} else {
			clients = append(clients, devices[i])
		}
	}
	if mainSite == nil {
		return nil
	}
	desired := pathModeDirect
	if mode == pathModeRelay {
		desired = pathModeRelay
	}
	ids := make([]string, 0, len(clients))
	for _, client := range clients {
		ids = append(ids, client.ID)
		if _, err := q.EnsurePeerPath(ctx, userID, client.ID, mainSite.ID, desired); err != nil {
			return err
		}
	}
	return q.DeletePeerPathsNotIn(ctx, userID, mainSite.ID, ids)
}

func (s *Service) reconcilePeerPaths(ctx context.Context, user sqlc.User) (bool, error) {
	mode := defaultString(user.PathMode, pathModeDirect)
	if err := s.ensurePeerPaths(ctx, user.ID, mode); err != nil {
		return false, err
	}
	paths, err := s.store.Queries.ListPeerPathsByUser(ctx, user.ID)
	if err != nil {
		return false, err
	}
	devices, err := s.store.Queries.ListDevicesByUser(ctx, user.ID)
	if err != nil {
		return false, err
	}
	byID := map[string]sqlc.Device{}
	for _, d := range devices {
		byID[d.ID] = d
	}
	changed := false
	now := time.Now()
	var endpoints map[string][]sqlc.DeviceEndpoint
	for _, path := range paths {
		relay := s.selectReadyRelayExcluding(ctx, user.ID, path.RelayExcludedID, path.RelayRetryAfter)
		relayHealthy := relay != nil
		client, cok := byID[path.ClientDeviceID]
		mainSite, mok := byID[path.MainSiteDeviceID]
		if !cok || !mok {
			continue
		}
		directHealthy := s.pairHandshakeHealthy(ctx, client.ID, mainSite.PublicKey, mainSite.ID, client.PublicKey, pathFailureWindow)
		if (mode == pathModeDirect || mode == pathModeRelay) && mode != path.DesiredPath {
			if mode == pathModeRelay && relay == nil {
				continue
			}
			var err error
			if mode == pathModeRelay && relay != nil {
				_, err = s.store.Queries.SetPeerPathDesiredRelay(ctx, user.ID, client.ID, relay.ID, "preparing_relay")
			} else {
				_, err = s.store.Queries.SetPeerPathDesired(ctx, user.ID, client.ID, mode, "preparing_"+mode)
			}
			if err != nil {
				return false, err
			}
			changed = true
			continue
		}
		if path.DesiredPath != path.CurrentPath || (path.DesiredPath == pathModeRelay && path.DesiredRelayID != relayID(relay)) {
			if mode != pathModeDirect && relay != nil && path.DesiredPath == pathModeRelay && path.DesiredRelayID != relay.ID {
				if _, err := s.store.Queries.SetPeerPathDesiredRelay(ctx, user.ID, client.ID, relay.ID, "preparing_relay"); err != nil {
					return false, err
				}
				changed = true
				continue
			}
			if mode == pathModeAuto && path.DesiredPath == pathModeRelay &&
				(!relayHealthy || now.Sub(path.UpdatedAt) >= 75*time.Second) {
				if _, err := s.store.Queries.SetPeerPathDesired(ctx, user.ID, client.ID, pathModeDirect, "direct_suspect"); err != nil {
					return false, err
				}
				changed = true
				continue
			}
			clientStatus, cErr := s.store.Queries.GetAppliedPathStatus(ctx, client.ID, client.ID)
			mainStatus, mErr := s.store.Queries.GetAppliedPathStatus(ctx, mainSite.ID, client.ID)
			if mode != pathModeDirect && isPathPreparing(path) && relayHealthy {
				leftKey, rightKey := mainSite.PublicKey, client.PublicKey
				if path.DesiredPath == pathModeRelay {
					candidate := s.relayByID(ctx, user.ID, path.DesiredRelayID)
					if candidate == nil || !relayControlHealthy(*candidate) {
						continue
					}
					leftKey, rightKey = candidate.PublicKey, candidate.PublicKey
				}
				left, leftErr := s.store.Queries.GetDevicePeerStat(ctx, client.ID, leftKey)
				right, rightErr := s.store.Queries.GetDevicePeerStat(ctx, mainSite.ID, rightKey)
				if cErr == nil && mErr == nil && leftErr == nil && rightErr == nil &&
					candidateSideReady(clientStatus, left, path.Generation, now) &&
					candidateSideReady(mainStatus, right, path.Generation, now) {
					if err := s.store.Queries.CommitPreparedPath(ctx, path); err != nil {
						return false, err
					}
				} else if now.Sub(path.UpdatedAt) >= 75*time.Second {
					if err := s.store.Queries.FailPeerPathRelayCandidate(ctx, path, now.Add(5*time.Minute)); err != nil {
						return false, err
					}
					changed = true
				}
				continue
			}
			state, message, verified := resolveFreshPathVerificationForRelay(path.DesiredPath, path.DesiredRelayID, path.Generation, clientStatus, cErr, mainStatus, mErr, now)
			if err := s.store.Queries.UpdatePeerPathVerification(ctx, user.ID, client.ID, state, path.DesiredPath, message, path.Generation, verified); err != nil {
				return false, err
			}
			if verified {
				if err := s.store.Queries.CompletePeerPath(ctx, path, now.Add(-pathEvidenceTTL)); err != nil {
					return false, err
				}
			} else if mode == pathModeAuto && path.DesiredPath == pathModeDirect && relayHealthy && now.Sub(path.UpdatedAt) >= 75*time.Second {
				if _, err := s.store.Queries.SetPeerPathDesiredRelay(ctx, user.ID, client.ID, relay.ID, "direct_recovery_failed"); err != nil {
					return false, err
				}
				changed = true
			}
			continue
		}
		clientStatus, cErr := s.store.Queries.GetAppliedPathStatus(ctx, client.ID, client.ID)
		mainStatus, mErr := s.store.Queries.GetAppliedPathStatus(ctx, mainSite.ID, client.ID)
		state, message, verified := resolveFreshPathVerificationForRelay(path.CurrentPath, path.CurrentRelayID, path.Generation, clientStatus, cErr, mainStatus, mErr, now)
		if err := s.store.Queries.UpdatePeerPathVerification(ctx, user.ID, client.ID, state, path.CurrentPath, message, path.Generation, verified); err != nil {
			return false, err
		}
		// Do not postpone an available fallback by restarting the failure
		// timer for every direct Endpoint candidate.
		if mode != pathModeRelay && (mode != pathModeAuto || !relayHealthy) && path.CurrentPath == pathModeDirect && !verified &&
			now.Sub(path.UpdatedAt) >= pathFailureWindow && path.EndpointTrial < maxEndpointTrials {
			if endpoints == nil {
				items, err := s.store.Queries.ListEndpointsByUser(ctx, user.ID)
				if err != nil {
					return false, err
				}
				endpoints = make(map[string][]sqlc.DeviceEndpoint)
				for _, item := range items {
					endpoints[item.DeviceID] = append(endpoints[item.DeviceID], item)
				}
			}
			left, right, ok := nextDirectEndpoints(orderedEndpointAddresses(endpoints[client.ID]), orderedEndpointAddresses(endpoints[mainSite.ID]), path)
			if ok {
				rotated, err := s.store.Queries.TryDirectEndpoints(ctx, path, left, right)
				if err != nil {
					return false, err
				}
				changed = changed || rotated
				continue
			}
		}
		switch mode {
		case pathModeDirect:
			if path.DesiredPath != pathModeDirect {
				if _, err := s.store.Queries.SetPeerPathDesired(ctx, user.ID, client.ID, pathModeDirect, "preparing_direct"); err != nil {
					return false, err
				}
				changed = true
			}
		case pathModeRelay:
			if relayHealthy && path.DesiredPath != pathModeRelay {
				if _, err := s.store.Queries.SetPeerPathDesiredRelay(ctx, user.ID, client.ID, relay.ID, "preparing_relay"); err != nil {
					return false, err
				}
				changed = true
			}
		case pathModeAuto:
			if path.CurrentPath == pathModeDirect {
				if verified || (directHealthy && state != "failed") {
					if path.State != pathModeDirect {
						if err := s.store.Queries.SetPeerPathState(ctx, user.ID, client.ID, pathModeDirect); err != nil {
							return false, err
						}
					}
				} else if path.State != "direct_suspect" {
					if err := s.store.Queries.SetPeerPathState(ctx, user.ID, client.ID, "direct_suspect"); err != nil {
						return false, err
					}
				} else if now.Sub(path.UpdatedAt) >= officeFailureWindow(state,
					cErr == nil && mErr == nil && clientStatus.Generation == path.Generation && mainStatus.Generation == path.Generation &&
						clientStatus.VerificationStatus == "failed" && mainStatus.VerificationStatus == "failed" &&
						clientStatus.ReportedAt.After(path.UpdatedAt) && mainStatus.ReportedAt.After(path.UpdatedAt) &&
						now.Sub(clientStatus.ReportedAt) < pathEvidenceTTL && now.Sub(mainStatus.ReportedAt) < pathEvidenceTTL) && relayHealthy {
					if _, err := s.store.Queries.SetPeerPathDesiredRelay(ctx, user.ID, client.ID, relay.ID, "preparing_relay"); err != nil {
						return false, err
					}
					changed = true
				}
			} else if mode == pathModeAuto && !relayHealthy {
				if _, err := s.store.Queries.SetPeerPathDesired(ctx, user.ID, client.ID, pathModeDirect, "preparing_direct"); err != nil {
					return false, err
				}
				changed = true
			} else if now.Sub(path.SwitchedAt) >= pathRelayMinDwell {
				if s.pairHandshakeHealthy(ctx, client.ID, mainSite.PublicKey, mainSite.ID, client.PublicKey, relayHandshakeTTL) {
					if path.State != "direct_recovering" {
						if err := s.store.Queries.SetPeerPathState(ctx, user.ID, client.ID, "direct_recovering"); err != nil {
							return false, err
						}
					} else if now.Sub(path.UpdatedAt) >= pathRecoveryWindow {
						if _, err := s.store.Queries.SetPeerPathDesired(ctx, user.ID, client.ID, pathModeDirect, "preparing_direct"); err != nil {
							return false, err
						}
						changed = true
					}
				} else if path.State == "direct_recovering" {
					if err := s.store.Queries.SetPeerPathState(ctx, user.ID, client.ID, pathModeRelay); err != nil {
						return false, err
					}
				}
			}
		}
	}
	return changed, nil
}

const pathEvidenceTTL = 45 * time.Second

func officeFailureWindow(state string, bothFailed bool) time.Duration {
	if state == "failed" && bothFailed {
		return 10 * time.Second
	}
	return pathFailureWindow
}

func candidateSideReady(status sqlc.AppliedPathStatus, stat sqlc.DevicePeerStat, generation int64, now time.Time) bool {
	recent := func(at time.Time, ttl time.Duration) bool {
		return !at.Before(now.Add(-ttl)) && !at.After(now)
	}
	return status.Generation == generation && recent(status.ReportedAt, pathEvidenceTTL) &&
		recent(stat.ReportedAt, pathEvidenceTTL) && stat.LatestHandshake != nil && recent(*stat.LatestHandshake, relayHandshakeTTL)
}

func isPathPreparing(path sqlc.PeerPath) bool {
	return (path.CurrentPath != path.DesiredPath || (path.DesiredPath == pathModeRelay && path.CurrentRelayID != path.DesiredRelayID)) && path.State == "preparing_"+path.DesiredPath
}

func freshPathEvidence(status sqlc.AppliedPathStatus, generation int64, now time.Time) bool {
	return status.Generation == generation && status.VerifiedAt != nil &&
		!status.VerifiedAt.Before(now.Add(-pathEvidenceTTL)) && !status.VerifiedAt.After(now)
}

func resolveFreshPathVerification(desired string, generation int64, client sqlc.AppliedPathStatus, clientErr error, main sqlc.AppliedPathStatus, mainErr error, now time.Time) (string, string, bool) {
	return resolveFreshPathVerificationForRelay(desired, "", generation, client, clientErr, main, mainErr, now)
}

func resolveFreshPathVerificationForRelay(desired, relayID string, generation int64, client sqlc.AppliedPathStatus, clientErr error, main sqlc.AppliedPathStatus, mainErr error, now time.Time) (string, string, bool) {
	state, message, verified := resolvePathVerificationForRelay(desired, relayID, generation, client, clientErr, main, mainErr)
	if verified && (!freshPathEvidence(client, generation, now) || !freshPathEvidence(main, generation, now)) {
		return "verifying", "等待两端重新验证；上次证据已过期", false
	}
	return state, message, verified
}

func resolvePathVerification(desired string, generation int64, client sqlc.AppliedPathStatus, clientErr error, main sqlc.AppliedPathStatus, mainErr error) (string, string, bool) {
	return resolvePathVerificationForRelay(desired, "", generation, client, clientErr, main, mainErr)
}

func resolvePathVerificationForRelay(desired, relayID string, generation int64, client sqlc.AppliedPathStatus, clientErr error, main sqlc.AppliedPathStatus, mainErr error) (string, string, bool) {
	if clientErr != nil || mainErr != nil || client.Generation != generation || main.Generation != generation {
		return "verifying", "等待客户端和主站点应用并验证当前路径", false
	}
	if client.VerificationStatus == "failed" || main.VerificationStatus == "failed" {
		message := strings.TrimSpace(client.VerificationError)
		if message == "" {
			message = strings.TrimSpace(main.VerificationError)
		}
		if message == "" {
			message = "Overlay 连通性探测失败"
		}
		return "failed", message, false
	}
	if client.EffectivePath != desired || main.EffectivePath != desired {
		return "path_mismatch", fmt.Sprintf("期望 %s；客户端实际 %s，主站点实际 %s", desired, client.EffectivePath, main.EffectivePath), false
	}
	if desired == pathModeRelay && relayID != "" && (client.EffectiveRelayID != relayID || main.EffectiveRelayID != relayID) {
		return "path_mismatch", fmt.Sprintf("期望 Relay %s；客户端实际 %s，主站点实际 %s", relayID, client.EffectiveRelayID, main.EffectiveRelayID), false
	}
	if client.VerificationStatus != "verified" || main.VerificationStatus != "verified" {
		return "verifying", "等待两端 Overlay 连通性探测成功", false
	}
	return "verified", "客户端与主站点均已验证", true
}

func (s *Service) pairHandshakeHealthy(ctx context.Context, leftID, rightKey, rightID, leftKey string, window time.Duration) bool {
	left, lerr := s.store.Queries.GetDevicePeerStat(ctx, leftID, rightKey)
	right, rerr := s.store.Queries.GetDevicePeerStat(ctx, rightID, leftKey)
	if lerr != nil || rerr != nil {
		return false
	}
	cutoff := time.Now().Add(-window)
	return left.LatestHandshake != nil && right.LatestHandshake != nil && left.LatestHandshake.After(cutoff) && right.LatestHandshake.After(cutoff)
}

func relayIsHealthy(relay sqlc.Relay) bool {
	return relayControlHealthy(relay) && relay.HandshakePeerCount > 0 && relay.LastHandshakeAt != nil && time.Since(*relay.LastHandshakeAt) <= relayHandshakeTTL
}

func relayControlHealthy(relay sqlc.Relay) bool {
	now := time.Now()
	return relay.LastSeenAt != nil && now.Sub(*relay.LastSeenAt) <= relayHeartbeatTTL &&
		relay.InterfaceUp && relay.SyncOK && relay.LastError == "" && relay.LastSyncAt != nil && now.Sub(*relay.LastSyncAt) <= relayHeartbeatTTL
}

func relayHealthStatus(relay sqlc.Relay) string {
	if relay.LastSeenAt == nil || time.Since(*relay.LastSeenAt) > relayHeartbeatTTL {
		return "offline"
	}
	if !relay.InterfaceUp || !relay.SyncOK || relay.LastError != "" || relay.LastSyncAt == nil || time.Since(*relay.LastSyncAt) > relayHeartbeatTTL {
		return "degraded"
	}
	if relay.HandshakePeerCount == 0 || relay.LastHandshakeAt == nil || time.Since(*relay.LastHandshakeAt) > relayHandshakeTTL {
		return "awaiting_data_plane"
	}
	return "healthy"
}

func (s *Service) pathAwareNetmap(ctx context.Context, user sqlc.User, self sqlc.Device, devices []sqlc.Device, endpoints map[string][]sqlc.DeviceEndpoint, routesByDevice map[string][]string, _ []sqlc.SubnetRoute) (Netmap, bool, error) {
	mode := defaultString(user.PathMode, pathModeDirect)
	if mode == pathModeDirect && version.Compare(self.ClientVersion, minPathClientVersion) < 0 {
		return Netmap{}, false, nil
	}
	paths, err := s.store.Queries.ListPeerPathsByUser(ctx, user.ID)
	if err != nil {
		return Netmap{}, false, err
	}
	if len(paths) == 0 {
		if err := s.ensurePeerPaths(ctx, user.ID, mode); err != nil {
			return Netmap{}, false, err
		}
		paths, err = s.store.Queries.ListPeerPathsByUser(ctx, user.ID)
		if err != nil {
			return Netmap{}, false, err
		}
	}
	pathByClient := map[string]sqlc.PeerPath{}
	for _, path := range paths {
		pathByClient[path.ClientDeviceID] = path
	}
	byID := map[string]sqlc.Device{}
	for _, d := range devices {
		byID[d.ID] = d
	}
	allRelays, err := s.store.Queries.ListRelaysByUser(ctx, user.ID)
	if err != nil {
		return Netmap{}, false, err
	}
	relays := activeRelayCandidates(allRelays)
	selectedRelay := s.selectReadyRelay(ctx, user.ID)
	if selectedRelay == nil {
		selectedRelay = activeRelay(allRelays)
	}
	peers := make([]NetmapPeer, 0)
	assignments := make([]PathAssignment, 0)
	var generation int64
	relayAllowed := make(map[string][]string, len(relays))
	if self.SiteRole == siteRoleMain {
		for _, path := range paths {
			client, ok := byID[path.ClientDeviceID]
			if !ok || client.Status != "active" {
				continue
			}
			relayUsable := selectedRelay != nil && relayIsHealthy(*selectedRelay)
			active := directPathForAssignment(mode, path, relayUsable)
			allowed := []string{}
			if active {
				allowed = []string{client.VirtualIP + "/32"}
			}
			peers = append(peers, NetmapPeer{DeviceID: client.ID, Hostname: client.Hostname, VirtualIP: client.VirtualIP, PublicKey: client.PublicKey, AllowedIPs: allowed, Endpoints: preferEndpoint(orderedEndpointAddresses(endpoints[client.ID]), path.ClientEndpoint), PersistentKeepalive: probeKeepalive(active), PathRole: pathModeDirect, PathActive: active})
			owner := pathRelayOwner(path)
			if owner != "" {
				relayAllowed[owner] = append(relayAllowed[owner], client.VirtualIP+"/32")
			}
			assignments = append(assignments, pathAssignment(path, client.VirtualIP))
			if path.Generation > generation {
				generation = path.Generation
			}
		}
	} else {
		path, ok := pathByClient[self.ID]
		if !ok {
			return Netmap{}, false, nil
		}
		mainSite, ok := byID[path.MainSiteDeviceID]
		if !ok {
			return Netmap{}, false, nil
		}
		relayUsable := selectedRelay != nil && relayIsHealthy(*selectedRelay)
		directActive := directPathForAssignment(mode, path, relayUsable)
		directAllowed := []string{}
		businessAllowed := []string{mainSite.VirtualIP + "/32"}
		businessAllowed = append(businessAllowed, routesByDevice[mainSite.ID]...)
		if directActive {
			directAllowed = businessAllowed
		}
		peers = append(peers, NetmapPeer{DeviceID: mainSite.ID, Hostname: mainSite.Hostname, VirtualIP: mainSite.VirtualIP, PublicKey: mainSite.PublicKey, AllowedIPs: directAllowed, Endpoints: preferEndpoint(orderedEndpointAddresses(endpoints[mainSite.ID]), path.HubEndpoint), PersistentKeepalive: probeKeepalive(directActive), PathRole: pathModeDirect, PathActive: directActive})
		owner := pathRelayOwner(path)
		if owner != "" {
			relayAllowed[owner] = append(relayAllowed[owner], businessAllowed...)
		}
		assignments = []PathAssignment{pathAssignment(path, mainSite.VirtualIP)}
		generation = path.Generation
	}
	for _, relay := range relays {
		allowed := append([]string{relay.VirtualIP + "/32"}, relayAllowed[relay.ID]...)
		peers = append(peers, relayNetmapPeer(relay, dedupeStrings(allowed), len(relayAllowed[relay.ID]) > 0))
	}
	relayObjects := make([]interface{}, 0, len(relays))
	candidates := []RelayCandidate{}
	for _, relay := range relays {
		relayObjects = append(relayObjects, relay)
		candidates = append(candidates, relayCandidate(relay, selectedRelay != nil && relay.ID == selectedRelay.ID))
	}
	return Netmap{Version: user.NetmapVersion, OverlayCIDR: user.OverlayCidr, Self: NetmapSelf{DeviceID: self.ID, Hostname: self.Hostname, VirtualIP: self.VirtualIP, PublicKey: self.PublicKey, SiteRole: defaultString(self.SiteRole, siteRoleClient)}, Peers: peers, Relays: relayObjects, PathMode: mode, RelayPolicy: mode, RelayCandidates: candidates, PathGeneration: generation, PathAssignments: assignments}, true, nil
}

func pathRelayOwner(path sqlc.PeerPath) string {
	if strings.HasPrefix(path.State, "switching_") {
		if path.DesiredPath == pathModeRelay {
			return path.DesiredRelayID
		}
		return ""
	}
	if path.CurrentPath == pathModeRelay {
		return path.CurrentRelayID
	}
	return ""
}

func pathAssignment(path sqlc.PeerPath, peerVirtualIP string) PathAssignment {
	return PathAssignment{
		ClientDeviceID: path.ClientDeviceID, PeerVirtualIP: peerVirtualIP,
		DesiredPath: path.DesiredPath, CurrentRelayID: path.CurrentRelayID, DesiredRelayID: path.DesiredRelayID, State: path.State, Generation: path.Generation,
		VerifiedPath: path.VerifiedPath, VerifiedGeneration: path.VerifiedGeneration,
		VerificationState: path.VerificationState, VerificationError: path.VerificationError,
		VerifiedAt: path.VerifiedAt,
	}
}

func relayNetmapPeer(relay sqlc.Relay, allowed []string, active bool) NetmapPeer {
	return NetmapPeer{DeviceID: relay.ID, Hostname: relay.Name, VirtualIP: relay.VirtualIP, PublicKey: relay.PublicKey, AllowedIPs: dedupeStrings(allowed), Endpoints: []string{relay.Endpoint}, PersistentKeepalive: probeKeepalive(active), PathRole: pathModeRelay, PathActive: active}
}

func directPathActive(mode, desiredPath string, relayUsable bool) bool {
	switch mode {
	case pathModeDirect:
		return true
	case pathModeAuto:
		return desiredPath == pathModeDirect || !relayUsable
	default:
		return false
	}
}

func directPathForAssignment(mode string, path sqlc.PeerPath, relayUsable bool) bool {
	if isPathPreparing(path) {
		return path.CurrentPath == pathModeDirect
	}
	return directPathActive(mode, path.DesiredPath, relayUsable)
}

func relayCandidate(relay sqlc.Relay, selected bool) RelayCandidate {
	return RelayCandidate{
		RelayID:   relay.ID,
		Name:      relay.Name,
		Region:    relay.Region,
		Priority:  relay.Priority,
		PublicKey: relay.PublicKey,
		VirtualIP: relay.VirtualIP,
		Endpoint:  relay.Endpoint,
		Healthy:   relayIsHealthy(relay),
		Selected:  selected,
	}
}

func (s *Service) selectReadyRelay(ctx context.Context, userID string) *sqlc.Relay {
	return s.selectReadyRelayExcluding(ctx, userID, "", nil)
}

func (s *Service) selectReadyRelayExcluding(ctx context.Context, userID, excludeID string, retryAfter *time.Time) *sqlc.Relay {
	relays, err := s.store.Queries.ListRelaysByUser(ctx, userID)
	if err != nil {
		return nil
	}
	items := activeRelayCandidates(relays)
	if retryAfter != nil && time.Now().Before(*retryAfter) {
		filtered := items[:0]
		for _, item := range items {
			if item.ID != excludeID {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	for i := range items {
		if relayControlHealthy(items[i]) {
			return &items[i]
		}
	}
	return nil
}

func activeRelayCandidates(relays []sqlc.Relay) []sqlc.Relay {
	items := make([]sqlc.Relay, 0, len(relays))
	for _, relay := range relays {
		if relay.Status == "active" {
			items = append(items, relay)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		ih, jh := relayIsHealthy(items[i]), relayIsHealthy(items[j])
		if ih != jh {
			return ih
		}
		if items[i].Priority != items[j].Priority {
			return items[i].Priority < items[j].Priority
		}
		return items[i].ID < items[j].ID
	})
	return items
}

func relayID(relay *sqlc.Relay) string {
	if relay == nil {
		return ""
	}
	return relay.ID
}

func probeKeepalive(active bool) int {
	if active {
		return 25
	}
	return 10
}

func ignoreNoRows(err error) bool { return err == nil || errors.Is(err, pgx.ErrNoRows) }
