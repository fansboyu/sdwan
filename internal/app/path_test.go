package app

import (
	"errors"
	"testing"
	"time"

	"englishlisten/sdwan/internal/storage/sqlc"
)

func TestRelayHealthRequiresFreshSyncInterfaceAndHandshake(t *testing.T) {
	now := time.Now()
	base := sqlc.Relay{LastSeenAt: &now, LastSyncAt: &now, InterfaceUp: true, SyncOK: true, HandshakePeerCount: 2, LastHandshakeAt: &now}
	if !relayIsHealthy(base) || relayHealthStatus(base) != "healthy" {
		t.Fatal("expected relay with recent control/data-plane checks to be healthy")
	}
	base.LastHandshakeAt = nil
	base.HandshakePeerCount = 0
	if relayIsHealthy(base) || relayHealthStatus(base) != "awaiting_data_plane" {
		t.Fatal("expected missing real handshake to remain unverified")
	}
	base.LastHandshakeAt = &now
	base.HandshakePeerCount = 1
	base.SyncOK = false
	if relayIsHealthy(base) || relayHealthStatus(base) != "degraded" {
		t.Fatal("expected failed peer sync to make relay degraded")
	}
	stale := now.Add(-relayHeartbeatTTL - time.Second)
	base.LastSeenAt = &stale
	if relayHealthStatus(base) != "offline" {
		t.Fatal("expected stale heartbeat to make relay offline")
	}
}

func TestRelayPoolOrdersHealthyBeforePriority(t *testing.T) {
	now := time.Now()
	makeRelay := func(id string, priority int32, healthy bool) sqlc.Relay {
		relay := sqlc.Relay{ID: id, Status: "active", Priority: priority}
		if healthy {
			relay.LastSeenAt = &now
			relay.LastSyncAt = &now
			relay.LastHandshakeAt = &now
			relay.InterfaceUp = true
			relay.SyncOK = true
			relay.HandshakePeerCount = 1
		}
		return relay
	}
	items := activeRelayCandidates([]sqlc.Relay{
		makeRelay("low-priority-healthy", 50, true),
		makeRelay("high-priority-unhealthy", 1, false),
		makeRelay("highest-priority-healthy", 10, true),
	})
	if len(items) != 3 || items[0].ID != "highest-priority-healthy" || items[1].ID != "low-priority-healthy" || items[2].ID != "high-priority-unhealthy" {
		t.Fatalf("unexpected Relay candidate order: %#v", items)
	}
}

func TestRelayPathOwnerChangesOnlyAtCommit(t *testing.T) {
	path := sqlc.PeerPath{CurrentPath: pathModeDirect, DesiredPath: pathModeRelay, State: "preparing_relay", DesiredRelayID: "relay-b"}
	if pathRelayOwner(path) != "" || !directPathForAssignment(pathModeRelay, path, true) {
		t.Fatal("preparing Relay must leave business routes on current direct path")
	}
	path.CurrentPath = pathModeRelay
	path.CurrentRelayID = "relay-a"
	if pathRelayOwner(path) != "relay-a" || directPathForAssignment(pathModeRelay, path, true) {
		t.Fatal("preparing Relay replacement must keep the current Relay as route owner")
	}
	path.State = "switching_relay"
	if pathRelayOwner(path) != "relay-b" {
		t.Fatalf("committed candidate should own business routes, got %q", pathRelayOwner(path))
	}
}

func TestDirectPathDegradationPolicy(t *testing.T) {
	if !directPathActive(pathModeDirect, pathModeRelay, false) {
		t.Fatal("direct mode should keep direct route ownership")
	}
	if !directPathActive(pathModeAuto, pathModeRelay, false) {
		t.Fatal("auto mode should fail back to direct when relay is unhealthy")
	}
	if directPathActive(pathModeRelay, pathModeDirect, false) {
		t.Fatal("forced relay mode must fail closed rather than leak traffic direct")
	}
}

func TestResolvePathVerificationRequiresBothEndpoints(t *testing.T) {
	client := sqlc.AppliedPathStatus{Generation: 4, EffectivePath: "relay", VerificationStatus: "verified"}
	main := sqlc.AppliedPathStatus{Generation: 4, EffectivePath: "relay", VerificationStatus: "verified"}
	state, _, verified := resolvePathVerification("relay", 4, client, nil, main, nil)
	if state != "verified" || !verified {
		t.Fatalf("expected verified, got state=%q verified=%v", state, verified)
	}
	main.VerificationStatus = "pending"
	state, _, verified = resolvePathVerification("relay", 4, client, nil, main, nil)
	if state != "verifying" || verified {
		t.Fatalf("expected verifying, got state=%q verified=%v", state, verified)
	}
	main.VerificationStatus = "verified"
	main.EffectivePath = "direct"
	state, _, verified = resolvePathVerification("relay", 4, client, nil, main, nil)
	if state != "path_mismatch" || verified {
		t.Fatalf("expected path mismatch, got state=%q verified=%v", state, verified)
	}
	state, _, verified = resolvePathVerification("relay", 4, client, errors.New("not reported"), main, nil)
	if state != "verifying" || verified {
		t.Fatalf("missing endpoint must remain verifying, got state=%q verified=%v", state, verified)
	}
}

func TestRelayVerificationRequiresSameRelayAtBothEndpoints(t *testing.T) {
	client := sqlc.AppliedPathStatus{Generation: 12, EffectivePath: pathModeRelay, EffectiveRelayID: "relay-b", VerificationStatus: "verified"}
	hub := sqlc.AppliedPathStatus{Generation: 12, EffectivePath: pathModeRelay, EffectiveRelayID: "relay-a", VerificationStatus: "verified"}
	state, _, verified := resolvePathVerificationForRelay(pathModeRelay, "relay-b", 12, client, nil, hub, nil)
	if state != "path_mismatch" || verified {
		t.Fatalf("different Relay IDs must not verify a coordinated switch: state=%q verified=%v", state, verified)
	}
	hub.EffectiveRelayID = "relay-b"
	state, _, verified = resolvePathVerificationForRelay(pathModeRelay, "relay-b", 12, client, nil, hub, nil)
	if state != "verified" || !verified {
		t.Fatalf("matching Relay IDs should verify: state=%q verified=%v", state, verified)
	}
}

func TestResolvePathVerificationSurfacesProbeFailure(t *testing.T) {
	client := sqlc.AppliedPathStatus{Generation: 2, EffectivePath: "direct", VerificationStatus: "failed", VerificationError: "no reply"}
	main := sqlc.AppliedPathStatus{Generation: 2, EffectivePath: "direct", VerificationStatus: "verified"}
	state, message, verified := resolvePathVerification("direct", 2, client, nil, main, nil)
	if state != "failed" || verified || message != "no reply" {
		t.Fatalf("unexpected result state=%q message=%q verified=%v", state, message, verified)
	}
}

func TestPathEvidenceMustBeCurrent(t *testing.T) {
	now := time.Now()
	evidence := sqlc.AppliedPathStatus{Generation: 8, VerifiedAt: &now}
	if !freshPathEvidence(evidence, 8, now) || freshPathEvidence(evidence, 7, now) || freshPathEvidence(evidence, 8, now.Add(time.Hour)) {
		t.Fatal("only fresh evidence for the exact generation is valid")
	}
}

func TestAutoPreparationKeepsCurrentOwner(t *testing.T) {
	path := sqlc.PeerPath{CurrentPath: "direct", DesiredPath: "relay", State: "preparing_relay"}
	if !directPathForAssignment("auto", path, true) {
		t.Fatal("candidate must not own business routes before commit")
	}
	path.State = "switching_relay"
	if directPathForAssignment("auto", path, true) {
		t.Fatal("committed relay must own business routes")
	}
}

func TestCandidateReadyRequiresGenerationAndRecentHandshake(t *testing.T) {
	now := time.Now()
	stat := sqlc.DevicePeerStat{LatestHandshake: &now, ReportedAt: now}
	status := sqlc.AppliedPathStatus{Generation: 9, ReportedAt: now}
	if !candidateSideReady(status, stat, 9, now) || candidateSideReady(status, stat, 10, now) || candidateSideReady(status, stat, 9, now.Add(time.Minute)) {
		t.Fatal("candidate needs a current-generation acknowledgement and recent telemetry")
	}
}
