//go:build windows

package main

import (
	"context"
	"time"

	"englishlisten/sdwan/internal/agent"
)

const maxBusinessProbeTargets = 8

func (a *trayApp) probeBusinessResources() {
	a.mu.Lock()
	if a.probeRunning {
		a.mu.Unlock()
		return
	}
	a.probeRunning = true
	a.mu.Unlock()
	a.setProbeStatus("业务探针：检测中…", true)

	message := a.runBusinessProbe()
	a.setProbeStatus(message, false)
}

func (a *trayApp) runBusinessProbe() string {
	if !fileExists(a.configPath) {
		return "业务探针：设备未入网"
	}
	if !a.isServiceRunning() {
		return "业务探针：请先连接公司网络"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	resources, err := agent.ReadResources(ctx, a.configPath)
	if err != nil {
		return "业务探针：无法读取企业资源"
	}
	if len(resources) == 0 {
		return "业务探针：暂无已下发资源"
	}

	total := len(resources)
	if total > maxBusinessProbeTargets {
		total = maxBusinessProbeTargets
	}
	checked, reachable := 0, 0
	for _, resource := range resources[:total] {
		if ctx.Err() != nil {
			break
		}
		checked++
		result, err := agent.Diagnose(ctx, a.configPath, resource.Target)
		if err == nil && result.Route == "via_tunnel" && result.Service == "reachable" {
			reachable++
		}
	}
	return businessProbeSummary(checked, reachable, len(resources))
}
