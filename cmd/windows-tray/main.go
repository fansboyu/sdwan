//go:build windows

package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"englishlisten/sdwan/internal/version"

	"github.com/getlantern/systray"
)

const defaultControllerURL = "https://controller.englishlisten.cn"

//go:embed assets/logo.ico
var trayIcon []byte

type trayConfig struct {
	ControllerURL       string `json:"controller_url"`
	AutoSync            bool   `json:"auto_sync"`
	SyncIntervalSeconds int    `json:"sync_interval_seconds"`
}

type trayApp struct {
	mu          sync.Mutex
	configPath  string
	trayPath    string
	servicePath string
	config      trayConfig
	status      string
	syncRunning bool

	statusItem    *systray.MenuItem
	joinedItem    *systray.MenuItem
	connectedItem *systray.MenuItem
	autoItem      *systray.MenuItem
	startupItem   *systray.MenuItem
}

func main() {
	app := newTrayApp()
	systray.Run(app.onReady, app.onExit)
}

func newTrayApp() *trayApp {
	configDir := defaultConfigDir()
	return &trayApp{
		configPath:  filepath.Join(configDir, "agent.json"),
		trayPath:    filepath.Join(configDir, "tray.json"),
		servicePath: defaultServicePath(),
		config: trayConfig{
			ControllerURL:       defaultControllerURL,
			AutoSync:            true,
			SyncIntervalSeconds: 15,
		},
		status: "Starting",
	}
}

func (a *trayApp) onReady() {
	_ = a.loadConfig()

	systray.SetTitle("SD-WAN")
	systray.SetTooltip("SD-WAN Windows Client")
	systray.SetIcon(trayIcon)

	a.statusItem = systray.AddMenuItem("状态：正在启动", "当前服务状态")
	a.statusItem.Disable()
	a.joinedItem = systray.AddMenuItemCheckbox("已入网", "本机已保存设备配置", false)
	a.joinedItem.Disable()
	a.connectedItem = systray.AddMenuItemCheckbox("服务运行中", "服务运行不代表业务可达", false)
	a.connectedItem.Disable()
	systray.AddSeparator()

	joinItem := systray.AddMenuItem("从剪贴板入网", "先复制一次性设备凭证")
	connectItem := systray.AddMenuItem("连接", "Start Windows service")
	disconnectItem := systray.AddMenuItem("断开", "Stop Windows service")
	systray.AddSeparator()

	advancedItem := systray.AddMenuItem("高级", "Service controls and configuration")
	syncItem := advancedItem.AddSubMenuItem("重启服务", "Restart Windows service")
	a.autoItem = advancedItem.AddSubMenuItemCheckbox("自动启动", "Start service when tray opens", a.config.AutoSync)
	editItem := advancedItem.AddSubMenuItem("编辑设置", "Open tray.json in Notepad")
	folderItem := advancedItem.AddSubMenuItem("打开配置目录", "Open C:\\ProgramData\\sdwan")
	supportItem := advancedItem.AddSubMenuItem("导出脱敏诊断", "不包含 Token、私钥或完整配置")
	a.startupItem = advancedItem.AddSubMenuItemCheckbox("开机启动", "Install Startup shortcut", a.isStartupInstalled())
	aboutItem := advancedItem.AddSubMenuItem("关于", "Show version")
	systray.AddSeparator()
	quitItem := systray.AddMenuItem("退出托盘", "Exit tray")

	a.setStatus("就绪")
	if _, err := os.Stat(a.configPath); errors.Is(err, os.ErrNotExist) {
		a.setStatus("未入网")
	}

	if a.config.AutoSync {
		go a.startService()
	}
	a.refreshIndicators()
	go a.refreshIndicatorsLoop()

	go func() {
		for {
			select {
			case <-joinItem.ClickedCh:
				go a.joinFromClipboard()
			case <-connectItem.ClickedCh:
				go a.startService()
			case <-syncItem.ClickedCh:
				go a.restartService()
			case <-disconnectItem.ClickedCh:
				go a.disconnect()
			case <-a.autoItem.ClickedCh:
				a.toggleAutoSync()
			case <-editItem.ClickedCh:
				go a.openSettings()
			case <-folderItem.ClickedCh:
				go a.openConfigFolder()
			case <-supportItem.ClickedCh:
				go func() {
					out := filepath.Join(filepath.Dir(a.configPath), "support.json")
					if _, err := a.runServiceCommand("support-bundle", "--config", a.configPath, "--out", out); err != nil {
						a.setStatus("诊断导出失败")
						return
					}
					a.setStatus("已导出脱敏诊断")
					cmd := exec.Command("notepad.exe", out)
					_ = cmd.Start()
				}()
			case <-a.startupItem.ClickedCh:
				go a.toggleStartup()
			case <-aboutItem.ClickedCh:
				a.setStatus("sdwan-tray " + version.Version + " " + runtime.GOARCH)
			case <-quitItem.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func (a *trayApp) onExit() {}

func (a *trayApp) joinFromClipboard() {
	token, err := readClipboard()
	if err != nil {
		a.setStatus("无法读取剪贴板")
		return
	}
	token = strings.TrimSpace(strings.TrimPrefix(token, "Bearer "))
	if token == "" {
		a.setStatus("请先复制入网凭证")
		return
	}
	if err := validateControllerURL(a.config.ControllerURL); err != nil {
		a.setStatus("控制器地址无效")
		return
	}

	a.setStatus("正在入网")
	output, err := a.runServiceCommand("register", "--config", a.configPath, "--controller", a.config.ControllerURL, "--enrollment-token", token)
	if err != nil {
		a.setStatus("入网失败，请核对凭证：" + shortError(err))
		return
	}
	a.setStatus("已入网")
	_ = output
	a.refreshIndicators()
	go a.startService()
}

func (a *trayApp) startService() {
	if !a.tryStartSync() {
		return
	}
	defer a.finishSync()

	if _, err := os.Stat(a.configPath); err != nil {
		a.setStatus("未入网")
		return
	}
	if _, err := a.runServiceCommand("install-service", "--config", a.configPath, "--auto-start=true"); err != nil && !strings.Contains(err.Error(), "already installed") {
		a.setStatus("Install failed: " + shortError(err))
		return
	}
	if _, err := a.runServiceCommand("start-service"); err != nil && !strings.Contains(strings.ToLower(err.Error()), "already running") {
		a.setStatus("Start failed: " + shortError(err))
		return
	}
	a.setStatus("服务运行中")
	a.refreshIndicators()
}

func (a *trayApp) restartService() {
	_, _ = a.runServiceCommand("stop-service")
	go a.startService()
}

func (a *trayApp) runServiceCommand(args ...string) (string, error) {
	cmd := exec.Command(a.servicePath, args...)
	cmd.SysProcAttr = hiddenProcessAttrs()
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func (a *trayApp) disconnect() {
	if _, err := a.runServiceCommand("stop-service"); err != nil {
		a.setStatus("Disconnect failed")
		return
	}
	a.setStatus("已断开")
	a.refreshIndicators()
}

func defaultConfigDir() string {
	if programData := os.Getenv("ProgramData"); programData != "" {
		return filepath.Join(programData, "sdwan")
	}
	return filepath.Join(`C:\ProgramData`, "sdwan")
}

func defaultServicePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "sdwan-service.exe"
	}
	return filepath.Join(filepath.Dir(exe), "sdwan-service.exe")
}

func hiddenProcessAttrs() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true}
}

func (a *trayApp) openSettings() {
	if err := a.ensureTrayConfig(); err != nil {
		a.setStatus("Settings failed")
		return
	}
	_ = exec.Command("notepad.exe", a.trayPath).Start()
}

func (a *trayApp) openConfigFolder() {
	_ = os.MkdirAll(filepath.Dir(a.configPath), 0o700)
	_ = exec.Command("explorer.exe", filepath.Dir(a.configPath)).Start()
}

func (a *trayApp) startupShortcutPath() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup`, "sdwan-tray.cmd")
}

func (a *trayApp) isStartupInstalled() bool {
	if a.startupShortcutPath() == "" {
		return false
	}
	_, err := os.Stat(a.startupShortcutPath())
	return err == nil
}

func (a *trayApp) toggleStartup() {
	if a.isStartupInstalled() {
		if err := os.Remove(a.startupShortcutPath()); err != nil {
			a.setStatus("Startup remove failed")
			a.refreshIndicators()
			return
		}
		a.setStatus("Startup removed")
		a.refreshIndicators()
		return
	}
	a.installStartup()
}

func (a *trayApp) installStartup() {
	exe, err := os.Executable()
	if err != nil {
		a.setStatus("Startup failed")
		a.refreshIndicators()
		return
	}
	cmdPath := a.startupShortcutPath()
	startupDir := filepath.Dir(cmdPath)
	if startupDir == "" {
		a.setStatus("Startup path failed")
		a.refreshIndicators()
		return
	}
	if err := os.MkdirAll(startupDir, 0o700); err != nil {
		a.setStatus("Startup failed")
		a.refreshIndicators()
		return
	}
	content := fmt.Sprintf("@echo off\r\nstart \"\" \"%s\"\r\n", exe)
	if err := os.WriteFile(cmdPath, []byte(content), 0o600); err != nil {
		a.setStatus("Startup failed")
		a.refreshIndicators()
		return
	}
	a.setStatus("Startup installed")
	a.refreshIndicators()
}

func (a *trayApp) toggleAutoSync() {
	a.mu.Lock()
	a.config.AutoSync = !a.config.AutoSync
	enabled := a.config.AutoSync
	a.mu.Unlock()

	if enabled {
		a.autoItem.Check()
	} else {
		a.autoItem.Uncheck()
	}
	_ = a.saveConfig()
	a.setStatus(fmt.Sprintf("Auto Start: %v", enabled))
	a.refreshIndicators()
}

func (a *trayApp) refreshIndicatorsLoop() {
	for {
		a.refreshIndicators()
		sleepSeconds := a.config.SyncIntervalSeconds
		if sleepSeconds <= 0 {
			sleepSeconds = 15
		}
		if sleepSeconds > 60 {
			sleepSeconds = 60
		}
		select {
		case <-time.After(time.Duration(sleepSeconds) * time.Second):
		}
	}
}

func (a *trayApp) refreshIndicators() {
	joined := fileExists(a.configPath)
	connected := a.isServiceRunning()
	startup := a.isStartupInstalled()

	setMenuChecked(a.joinedItem, joined)
	setMenuChecked(a.connectedItem, connected)
	setMenuChecked(a.startupItem, startup)
}

func (a *trayApp) isServiceRunning() bool {
	cmd := exec.Command("sc.exe", "query", "SDWANService")
	cmd.SysProcAttr = hiddenProcessAttrs()
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToUpper(string(output)), "RUNNING")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func setMenuChecked(item *systray.MenuItem, checked bool) {
	if item == nil {
		return
	}
	if checked {
		item.Check()
		return
	}
	item.Uncheck()
}

func (a *trayApp) tryStartSync() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.syncRunning {
		return false
	}
	a.syncRunning = true
	return true
}

func (a *trayApp) finishSync() {
	a.mu.Lock()
	a.syncRunning = false
	a.mu.Unlock()
}

func (a *trayApp) setStatus(status string) {
	a.mu.Lock()
	a.status = status
	a.mu.Unlock()

	title := "状态：" + status
	if len(title) > 120 {
		title = title[:120]
	}
	if a.statusItem != nil {
		a.statusItem.SetTitle(title)
	}
	tooltip := "SD-WAN - " + status
	if len(tooltip) > 120 {
		tooltip = tooltip[:120]
	}
	systray.SetTooltip(tooltip)
}

func (a *trayApp) loadConfig() error {
	if err := a.ensureTrayConfig(); err != nil {
		return err
	}
	data, err := os.ReadFile(a.trayPath)
	if err != nil {
		return err
	}
	var cfg trayConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.ControllerURL) != "" {
		a.config.ControllerURL = strings.TrimSpace(cfg.ControllerURL)
	}
	a.config.AutoSync = cfg.AutoSync
	if cfg.SyncIntervalSeconds > 0 {
		a.config.SyncIntervalSeconds = cfg.SyncIntervalSeconds
	}
	return nil
}

func (a *trayApp) saveConfig() error {
	if err := os.MkdirAll(filepath.Dir(a.trayPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(a.config, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(a.trayPath, data, 0o600)
}

func (a *trayApp) ensureTrayConfig() error {
	if _, err := os.Stat(a.trayPath); err == nil {
		return nil
	}
	return a.saveConfig()
}

func readClipboard() (string, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", "Get-Clipboard")
	cmd.SysProcAttr = hiddenProcessAttrs()
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func validateControllerURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("controller URL must start with http or https")
	}
	if parsed.Host == "" {
		return errors.New("controller URL host is required")
	}
	return nil
}

func shortError(err error) string {
	text := strings.TrimSpace(err.Error())
	if len(text) <= 64 {
		return text
	}
	return text[:64]
}
