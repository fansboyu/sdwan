package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"englishlisten/sdwan/internal/agent"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

func acquireClientLock(dir string) (windows.Handle, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return 0, err
	}
	hash := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(abs))))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\SDWANClient-%x", hash[:16]))
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(handle)
		return 0, fmt.Errorf("客户端已在运行")
	}
	return handle, err
}
func samePath(a, b string) bool {
	x, e1 := filepath.Abs(a)
	y, e2 := filepath.Abs(b)
	return e1 == nil && e2 == nil && strings.EqualFold(filepath.Clean(x), filepath.Clean(y))
}
func matchesService(command, exe, config string) bool {
	args, err := windows.DecomposeCommandLine(command)
	if err != nil || len(args) == 0 || !samePath(args[0], exe) {
		return false
	}
	configured := agent.DefaultConfigPath
	for i, arg := range args {
		if arg == "--config" && i+1 < len(args) {
			configured = args[i+1]
		}
		if strings.HasPrefix(arg, "--config=") {
			configured = strings.TrimPrefix(arg, "--config=")
		}
	}
	return samePath(configured, config)
}
func (a *trayApp) checkServiceOwner() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService("SDWANService")
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}
	if err != nil {
		return err
	}
	defer s.Close()
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	if !matchesService(cfg.BinaryPathName, a.servicePath, a.configPath) {
		return fmt.Errorf("检测到其他安装或配置的 NexSpoke 服务，未执行操作")
	}
	return nil
}
