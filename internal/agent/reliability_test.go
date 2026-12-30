package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testConfig(t *testing.T, url string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "agent.json")
	if err := SaveConfig(p, Config{ControllerURL: url, PrivateKey: "PRIVATE_SENTINEL", DeviceToken: "TOKEN_SENTINEL", LastNetmap: &Netmap{Version: 7}, NetmapVersion: 7}); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestConfigAtomicAndConcurrent(t *testing.T) {
	p := testConfig(t, "http://127.0.0.1")
	stale, _ := LoadConfig(p)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := UpdateConfig(p, func(c *Config) error { c.AdvertiseRoutes = append(c.AdvertiseRoutes, fmt.Sprint(i)); return nil }); err != nil {
				t.Error(err)
			}
		}(i)
	}
	for i := 0; i < 100; i++ {
		if _, e := LoadConfig(p); e != nil {
			t.Fatal(e)
		}
	}
	wg.Wait()
	cfg, e := LoadConfig(p)
	if e != nil || len(cfg.AdvertiseRoutes) != 24 {
		t.Fatal(e, cfg.AdvertiseRoutes)
	}
	if err := SaveConfig(p, stale); err == nil {
		t.Fatal("stale writer accepted")
	}
	if cfg.PrivateKey != "PRIVATE_SENTINEL" {
		t.Fatal("corrupt secret")
	}
}
func TestSyncFailureDoesNotApply(t *testing.T) {
	for _, code := range []int{503, 401} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
			defer server.Close()
			p := testConfig(t, server.URL)
			revoked, applied := false, false
			_, err := RunSyncCycle(context.Background(), SyncCycleOptions{ConfigPath: p, OnUnauthorized: func() { revoked = true }, PeerStats: []PeerStat{}, ApplyNetmap: func(context.Context, *Config, Netmap) error { applied = true; return nil }})
			cfg, _ := LoadConfig(p)
			if err == nil || applied || revoked != (code == 401) || cfg.LastNetmap.Version != 7 {
				t.Fatal(err, applied, revoked, cfg)
			}
			if code == 503 && cfg.SyncState != "controller_unreachable" || code == 401 && cfg.SyncState != "revoked" {
				t.Fatal(cfg.SyncState)
			}
		})
	}
}
func TestFailedApplyKeepsLastGoodNetmap(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/devices/poll" {
			fmt.Fprint(w, `{"netmap_changed":true,"netmap_version":8}`)
		} else {
			fmt.Fprint(w, `{"version":8}`)
		}
	}))
	defer server.Close()
	p := testConfig(t, server.URL)
	_, err := RunSyncCycle(context.Background(), SyncCycleOptions{ConfigPath: p, PeerStats: []PeerStat{}, ApplyNetmap: func(context.Context, *Config, Netmap) error { return fmt.Errorf("injected") }})
	c, _ := LoadConfig(p)
	if err == nil || c.LastNetmap.Version != 7 || c.NetmapVersion != 7 || c.SyncState != "apply_failed" {
		t.Fatal(err, c)
	}
}
func TestDiagnosticRedaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"status":"ready"}`) }))
	defer server.Close()
	p := testConfig(t, server.URL)
	out := filepath.Join(t.TempDir(), "support.json")
	if err := WriteDiagnostic(context.Background(), p, "", out); err != nil {
		t.Fatal(err)
	}
	b, e := os.ReadFile(out)
	if e != nil || !json.Valid(b) || strings.Contains(string(b), "SENTINEL") || strings.Contains(string(b), server.URL) {
		t.Fatal(e, string(b))
	}
	var report Diagnostic
	if err := json.Unmarshal(b, &report); err != nil {
		t.Fatal(err)
	}
	if report.AppliedConfigVersion != nil {
		t.Fatal("registration version labeled applied")
	}
	if err := UpdateConfig(p, func(c *Config) error {
		now := time.Now()
		c.LastApplyAt = &now
		c.LastNetmap = &Netmap{Version: 19}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	report, err := Diagnose(context.Background(), p, "")
	if err != nil || report.AppliedConfigVersion == nil || *report.AppliedConfigVersion != 19 {
		t.Fatal(err, report)
	}
}
