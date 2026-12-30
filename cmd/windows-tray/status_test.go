package main

import "testing"
import "time"

func TestClientStatusSeparatesServiceAndTunnel(t *testing.T) {
	for _, test := range []struct {
		joined, running, tunnel bool
		state, want             string
	}{
		{false, false, false, "", "未入网"},
		{true, false, false, "", "已入网 · 服务未运行"},
		{true, true, false, "synced", "服务运行中 · 隧道未建立"},
		{true, true, true, "synced", "隧道已建立"},
		{true, true, false, "controller_unreachable", "平台同步中断"},
		{true, false, false, "revoked", "设备已停用"},
		{true, false, false, "config_error", "入网配置不可读"},
	} {
		if got := clientStatus(test.joined, test.running, test.tunnel, test.state); got != test.want {
			t.Fatalf("got %q, want %q", got, test.want)
		}
	}
}

func TestBusinessProbeSummary(t *testing.T) {
	for _, test := range []struct {
		checked, reachable, total int
		want                      string
	}{
		{0, 0, 0, "业务探针：暂无已下发资源"},
		{0, 0, 3, "业务探针：未完成检查"},
		{1, 1, 1, "业务探针：可达 1/1"},
		{3, 1, 3, "业务探针：1/3 可达"},
		{8, 7, 12, "业务探针：7/8 可达（已测前 8 项，共 12 项）"},
	} {
		if got := businessProbeSummary(test.checked, test.reachable, test.total); got != test.want {
			t.Fatalf("got %q, want %q", got, test.want)
		}
	}
}

func TestProbeMenuLabel(t *testing.T) {
	if got := probeMenuLabel("", time.Time{}); got != "业务探针：尚未执行" {
		t.Fatal(got)
	}
	if got := probeMenuLabel("业务探针：可达 1/1", time.Time{}); got != "业务探针：可达 1/1" {
		t.Fatal(got)
	}
}
