package main

import (
	"fmt"
	"time"
)

func clientStatus(joined, running, tunnel bool, state string) string {
	if state == "config_error" {
		return "入网配置不可读"
	}
	if !joined {
		return "未入网"
	}
	if state == "revoked" {
		return "设备已停用"
	}
	if state == "controller_unreachable" {
		return "平台同步中断"
	}
	if state == "apply_failed" {
		return "配置应用失败"
	}
	if !running {
		return "已入网 · 服务未运行"
	}
	if !tunnel {
		return "服务运行中 · 隧道未建立"
	}
	return "隧道已建立"
}

func businessProbeSummary(checked, reachable, total int) string {
	if total == 0 {
		return "业务探针：暂无已下发资源"
	}
	if checked == 0 {
		return "业务探针：未完成检查"
	}
	message := fmt.Sprintf("业务探针：可达 %d/%d", reachable, checked)
	if reachable < checked {
		message = fmt.Sprintf("业务探针：%d/%d 可达", reachable, checked)
	}
	if checked < total {
		message += fmt.Sprintf("（已测前 %d 项，共 %d 项）", checked, total)
	}
	return message
}

func probeMenuLabel(status string, at time.Time) string {
	if status == "" {
		return "业务探针：尚未执行"
	}
	if at.IsZero() {
		return status
	}
	return fmt.Sprintf("%s · %s", status, at.Local().Format("01-02 15:04"))
}
