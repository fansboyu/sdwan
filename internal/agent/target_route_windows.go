package agent

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
)

func targetUsesTunnel(ctx context.Context, iface, ip string) bool {
	if !regexp.MustCompile("^[a-zA-Z0-9_. -]{1,64}$").MatchString(iface) {
		return false
	}
	script := "(Find-NetRoute -RemoteIPAddress '" + ip + "' -ErrorAction Stop | Select-Object -First 1).InterfaceAlias"
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, e := cmd.Output()
	return e == nil && strings.EqualFold(strings.TrimSpace(string(out)), iface)
}
