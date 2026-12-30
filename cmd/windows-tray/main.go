//go:build windows

package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"englishlisten/sdwan/internal/agent"
	"englishlisten/sdwan/internal/safefile"
	"englishlisten/sdwan/internal/version"

	"github.com/getlantern/systray"
	"golang.org/x/sys/windows"
)

const defaultControllerURL = "https://controller.englishlisten.cn"

//go:embed assets/logo.ico
var trayIcon []byte

type trayConfig struct {
	ControllerURL       string    `json:"controller_url"`
	AutoSync            bool      `json:"auto_sync"`
	SyncIntervalSeconds int       `json:"sync_interval_seconds"`
	LastProbeStatus     string    `json:"last_probe_status,omitempty"`
	LastProbeAt         time.Time `json:"last_probe_at,omitempty"`
}

type trayApp struct {
	done        chan struct{}
	preview     bool
	mu          sync.Mutex
	configPath  string
	trayPath    string
	servicePath string
	config      trayConfig
	syncRunning bool

	statusItem    *systray.MenuItem
	joinedItem    *systray.MenuItem
	connectedItem *systray.MenuItem
	tunnelItem    *systray.MenuItem
	probeItem     *systray.MenuItem
	probeAction   *systray.MenuItem
	autoItem      *systray.MenuItem
	startupItem   *systray.MenuItem
	probeRunning  bool
}

func main() {
	runtime.LockOSThread()
	dataDir := flag.String("data-dir", defaultConfigDir(), "local client configuration directory")
	preview := flag.Bool("preview", false, "disable system service changes")
	_ = flag.Bool("tray", false, "start in notification area")
	flag.Parse()
	lock, err := acquireClientLock(*dataDir)
	if err != nil {
		return
	}
	defer windows.CloseHandle(lock)
	app := newTrayApp()
	app.configPath = filepath.Join(*dataDir, "agent.json")
	app.trayPath = filepath.Join(*dataDir, "tray.json")
	app.preview = *preview
	systray.Run(app.onReady, app.onExit)
}

func newTrayApp() *trayApp {
	configDir := defaultConfigDir()
	return &trayApp{
		done:        make(chan struct{}),
		configPath:  filepath.Join(configDir, "agent.json"),
		trayPath:    filepath.Join(configDir, "tray.json"),
		servicePath: defaultServicePath(),
		config: trayConfig{
			ControllerURL:       defaultControllerURL,
			AutoSync:            true,
			SyncIntervalSeconds: 15,
		},
	}
}

func (a *trayApp) onReady() {
	_ = a.loadConfig()

	systray.SetTitle("NexSpoke")
	systray.SetTooltip("NexSpoke Windows Client")
	systray.SetIcon(trayIcon)

	a.statusItem = systray.AddMenuItem("状态：正在启动", "当前服务状态")
	a.statusItem.Disable()
	a.joinedItem = systray.AddMenuItemCheckbox("已入网", "本机已保存设备配置", false)
	a.joinedItem.Disable()
	a.connectedItem = systray.AddMenuItemCheckbox("服务运行中", "服务运行不代表业务可达", false)
	a.connectedItem.Disable()
	a.tunnelItem = systray.AddMenuItem("隧道：未建立", "WireGuard 接口状态")
	a.tunnelItem.Disable()
	a.probeItem = systray.AddMenuItem(probeMenuLabel(a.config.LastProbeStatus, a.config.LastProbeAt), "手动检查已下发的内网资源")
	a.probeItem.Disable()
	systray.AddSeparator()

	a.probeAction = systray.AddMenuItem("检查业务资源", "对当前已下发的内网资源执行 TCP 探测")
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

	a.setSummary("就绪")
	if _, err := os.Stat(a.configPath); errors.Is(err, os.ErrNotExist) {
		a.setSummary("未入网")
	}

	if a.config.AutoSync && !a.preview {
		go a.startService()
	}
	a.refreshIndicators()
	go a.refreshIndicatorsLoop()

	go func() {
		for {
			select {
			case <-a.done:
				return
			case <-a.probeAction.ClickedCh:
				go a.probeBusinessResources()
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

func (a *trayApp) onExit() { close(a.done) }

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
	a.mu.Lock()
	controller := a.config.ControllerURL
	a.mu.Unlock()
	if err := validateControllerURL(controller); err != nil {
		a.setStatus("控制器地址无效")
		return
	}

	a.setStatus("正在入网")
	_, err = a.registerToken(controller, token)
	if err != nil {
		a.setStatus("入网失败，请核对凭证：" + shortError(err))
		return
	}
	a.setStatus("已入网")
	a.refreshIndicators()
	if !a.preview {
		go a.startService()
	}
}

func (a *trayApp) registerToken(controller, token string) (string, error) {
	if _, err := os.Stat(a.configPath); err == nil {
		return "", fmt.Errorf("本机已入网，请勿重复注册")
	}
	cmd := exec.Command(a.servicePath, "register", "--config", a.configPath, "--controller", controller, "--enrollment-token-stdin")
	cmd.Stdin = strings.NewReader(token + "\n")
	cmd.SysProcAttr = hiddenProcessAttrs()
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	a.mu.Lock()
	a.config.ControllerURL = controller
	err := a.saveConfigLocked()
	a.mu.Unlock()
	if err != nil {
		return "", err
	}
	go a.refreshIndicators()
	return "已入网，尚未连接", nil
}

func (a *trayApp) localSyncState() string {
	cfg, err := agent.LoadConfig(a.configPath)
	if err != nil {
		if fileExists(a.configPath) {
			return "config_error"
		}
		return ""
	}
	return cfg.SyncState
}

func (a *trayApp) startService() {
	if a.preview {
		a.setStatus("预览模式：未启动系统服务")
		return
	}
	if !a.tryStartSync() {
		return
	}
	defer a.finishSync()
	if err := a.checkServiceOwner(); err != nil {
		a.setStatus(shortError(err))
		return
	}

	if _, err := os.Stat(a.configPath); err != nil {
		a.setStatus("未入网")
		return
	}
	if _, err := a.runServiceCommand("install-service", "--config", a.configPath, "--auto-start=true"); err != nil && !strings.Contains(err.Error(), "already installed") {
		a.setStatus("服务安装失败：" + shortError(err))
		return
	}
	if _, err := a.runServiceCommand("start-service"); err != nil && !strings.Contains(strings.ToLower(err.Error()), "already running") {
		a.setStatus("服务启动失败：" + shortError(err))
		return
	}
	a.setStatus("服务运行中")
	a.refreshIndicators()
}

func (a *trayApp) restartService() {
	if a.preview {
		a.setStatus("预览模式：未修改系统服务")
		return
	}
	if err := a.checkServiceOwner(); err != nil {
		a.setStatus(shortError(err))
		return
	}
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
	if a.preview {
		a.setStatus("预览模式：未修改系统服务")
		return
	}
	if err := a.checkServiceOwner(); err != nil {
		a.setStatus(shortError(err))
		return
	}
	if _, err := a.runServiceCommand("stop-service"); err != nil {
		a.setStatus("断开失败")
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
	content := fmt.Sprintf("@echo off\r\nstart \"\" \"%s\" --tray\r\n", exe)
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
		a.mu.Lock()
		sleepSeconds := a.config.SyncIntervalSeconds
		a.mu.Unlock()
		if sleepSeconds <= 0 {
			sleepSeconds = 15
		}
		if sleepSeconds > 60 {
			sleepSeconds = 60
		}
		select {
		case <-a.done:
			return
		case <-time.After(time.Duration(sleepSeconds) * time.Second):
		}
	}
}

func (a *trayApp) refreshIndicators() {
	joined := fileExists(a.configPath)
	connected := a.isServiceRunning()
	startup := a.isStartupInstalled()
	tunnel := a.tunnelPresent()

	setMenuChecked(a.joinedItem, joined)
	setMenuChecked(a.connectedItem, connected)
	setMenuChecked(a.startupItem, startup)
	if connected {
		a.connectedItem.SetTitle("服务：运行中")
	} else {
		a.connectedItem.SetTitle("服务：未运行")
	}
	if a.tunnelItem != nil {
		label := "隧道：未建立"
		if tunnel {
			label = "隧道：已建立"
		}
		a.tunnelItem.SetTitle(label)
	}
	label := clientStatus(joined, connected, tunnel, a.localSyncState())
	a.setSummary(label)
}

func (a *trayApp) setProbeStatus(message string, busy bool) {
	a.mu.Lock()
	a.probeRunning = busy
	if !busy {
		a.config.LastProbeStatus = message
		a.config.LastProbeAt = time.Now()
	}
	a.mu.Unlock()
	if !busy {
		_ = a.saveConfig()
	}
	if a.probeItem != nil {
		title := message
		if !busy {
			title = probeMenuLabel(message, time.Now())
		}
		a.probeItem.SetTitle(title)
		a.probeItem.SetTooltip(message)
	}
	if a.probeAction != nil {
		if busy {
			a.probeAction.Disable()
		} else {
			a.probeAction.Enable()
		}
	}
}

func (a *trayApp) tunnelPresent() bool {
	cfg, err := agent.LoadConfig(a.configPath)
	if err != nil || strings.TrimSpace(cfg.InterfaceName) == "" {
		return false
	}
	_, err = net.InterfaceByName(cfg.InterfaceName)
	return err == nil
}

func (a *trayApp) isServiceRunning() bool {
	if a.checkServiceOwner() != nil {
		return false
	}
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
	a.setSummary(status)
}

func (a *trayApp) setSummary(status string) {
	title := "状态：" + status
	title = truncateUTF8(title, 120)
	if a.statusItem != nil {
		a.statusItem.SetTitle(title)
	}
	tooltip := "NexSpoke - " + status
	tooltip = truncateUTF8(tooltip, 120)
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
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.saveConfigLocked()
}
func (a *trayApp) saveConfigLocked() error {
	if err := os.MkdirAll(filepath.Dir(a.trayPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(a.config, "", "  ")
	if err != nil {
		return err
	}
	return safefile.Write(a.trayPath, data, 0600)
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
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("平台地址不能包含账号、查询参数或片段")
	}
	return nil
}

func shortError(err error) string {
	text := strings.TrimSpace(err.Error())
	if len(text) <= 64 {
		return text
	}
	return truncateUTF8(text, 64)
}

func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
