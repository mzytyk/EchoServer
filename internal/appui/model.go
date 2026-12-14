// Package appui 是 EchoServer 的原生 Viva 界面层。
package appui

import (
	"context"
	"errors"
	iofs "io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/chart"

	"echoserver/internal/envx"
)

// Job 表示一次正在进行的安装任务。
type Job struct {
	Active  bool
	Service string
	Version string
	Stage   string
	Percent float32
}

type toastItem struct {
	title string
	desc  string
	kind  string
}

// Model 保存界面的全部状态。
type Model struct {
	eng *envx.Engine

	theme     gfx.Theme
	palette   palette
	dark      bool
	themeMode string // system / light / dark
	fontMain  float32
	fontAux   float32
	ready     bool

	sidebarCollapsed bool

	postFn    func(func()) bool
	wakeFn    func()
	pendingMu sync.Mutex
	pending   []func()

	monitorMu    sync.Mutex
	monitorTimer *time.Timer
	closed       bool

	page string // dashboard / service / sites / hosts / settings

	status   map[string]envx.Status
	versions map[string][]string
	busy     map[string]bool
	want     map[string]bool
	cpuHist  map[string][]float32
	memHist  map[string][]float32
	cpu      map[string]float32
	mem      map[string]float32
	tick     uint32

	svcCharts map[string]*chart.AreaChartView

	// 版本页
	svc           string
	versionSearch string
	confirm       bool
	rmSvc         string
	rmVer         string
	job           Job
	cancel        context.CancelFunc
	conflictOpen  bool
	conflictID    string
	conflictTitle string
	conflictText  string

	// 网站页
	siteEditing  bool
	siteOriginal string
	siteName     string
	siteDomain   string
	siteWebsite  string
	siteRunDir   string
	siteRewrite  string
	sitePort     string
	sitePHP      string
	siteErr      string
	siteConfirm  bool

	// HOSTS 页
	hostsLoaded bool
	hostsOK     bool
	hostsText   string
	hostsErr    string

	fetchState  map[string]string
	checking    bool
	updateToast ui.ToastID
	updateURL   string

	// 服务页
	svcTab        string
	svcPort       string
	logKind       string
	slowLogLines  []string
	slowLogLoaded bool

	// 服务设置页（含运行参数）
	optKey      string
	optValues   map[string]*string
	optDefaults map[string]bool
	optPreset   string
	optErr      string

	settingsTab string

	toaster ui.Toaster
	toastMu sync.Mutex
	toasts  []toastItem
}

// New 创建界面模型并加载初始状态。
func New(eng *envx.Engine) *Model {
	fontMain, fontAux := eng.FontSizes()
	m := &Model{
		eng:        eng,
		page:       "dashboard",
		svc:        "php",
		status:     map[string]envx.Status{},
		versions:   map[string][]string{},
		busy:       map[string]bool{},
		want:       map[string]bool{},
		cpuHist:    map[string][]float32{},
		memHist:    map[string][]float32{},
		cpu:        map[string]float32{},
		mem:        map[string]float32{},
		svcCharts:  map[string]*chart.AreaChartView{},
		fetchState: map[string]string{},
		toaster:    ui.Toaster{Position: ui.ToastBottomRight},
	}
	m.logKind = "运行日志"
	m.themeMode = normalizeThemeMode(eng.Theme())
	m.dark = darkForThemeMode(m.themeMode)
	m.fontMain = clampFont(fontMain, 12, 18, 14)
	m.fontAux = clampFont(fontAux, 10, 16, 12)
	m.sidebarCollapsed = eng.SidebarCollapsed()
	m.theme, m.palette = buildTheme(m.dark, m.fontMain, m.fontAux)
	m.refresh()
	return m
}

// Close 停止所有后台采样计时器和进行中的安装任务。
func (m *Model) Close() {
	m.monitorMu.Lock()
	m.closed = true
	if m.monitorTimer != nil {
		m.monitorTimer.Stop()
		m.monitorTimer = nil
	}
	m.monitorMu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
}

// SetWake 把后台更新切回窗口线程执行。
func (m *Model) SetWake(post func(func()) bool, invalidate func()) {
	m.postFn = post
	m.wakeFn = invalidate
	m.ready = true
	m.refreshSystemTheme()
	if m.eng.AnyRunning() {
		m.scheduleMonitor()
	}
}

// Theme 返回页面当前使用的主题。
func (m *Model) Theme() *gfx.Theme { return &m.theme }

// Dark 表示当前是否为深色主题。
func (m *Model) Dark() bool { return m.dark }

// Background 返回窗口首次绘制前的底色。
func (m *Model) Background() gfx.Color { return m.palette.bg }

// scheduleMonitor 仅在有常驻服务运行时安排下一次 2 秒采样；全部停止后自动休眠，保持空闲零工作。
func (m *Model) scheduleMonitor() {
	m.monitorMu.Lock()
	defer m.monitorMu.Unlock()
	if m.closed || m.monitorTimer != nil {
		return
	}
	m.monitorTimer = time.AfterFunc(2*time.Second, m.sampleRunning)
}

func (m *Model) sampleRunning() {
	m.monitorMu.Lock()
	m.monitorTimer = nil
	closed := m.closed
	m.monitorMu.Unlock()
	if closed {
		return
	}

	status := map[string]envx.Status{}
	cpu, mem := map[string]float32{}, map[string]float32{}
	anyRunning := false
	for _, s := range envx.Services() {
		if s.Kind != envx.KindServer {
			continue
		}
		st := m.eng.Status(s.ID)
		status[s.ID] = st
		if st.Running {
			anyRunning = true
			if sample, ok := m.eng.Sample(s.ID); ok {
				cpu[s.ID], mem[s.ID] = sample.CPU, sample.MemMB
			}
		}
	}

	m.post(func() {
		for id, st := range status {
			m.status[id] = st
		}
		m.tick++
		for _, s := range envx.Services() {
			if s.Kind != envx.KindServer {
				continue
			}
			if v, running := cpu[s.ID]; running {
				m.cpu[s.ID], m.mem[s.ID] = v, mem[s.ID]
				m.cpuHist[s.ID] = pushPoint(m.cpuHist[s.ID], v)
				m.memHist[s.ID] = pushPoint(m.memHist[s.ID], mem[s.ID])
			} else {
				m.cpu[s.ID], m.mem[s.ID] = 0, 0
				m.cpuHist[s.ID] = pushPoint(m.cpuHist[s.ID], 0)
				m.memHist[s.ID] = pushPoint(m.memHist[s.ID], 0)
			}
		}
		m.refreshSystemTheme()
	})

	if anyRunning {
		m.scheduleMonitor()
	}
}

const historyPoints = 90

func pushPoint(list []float32, v float32) []float32 {
	list = append(list, v)
	if len(list) > historyPoints {
		list = list[len(list)-historyPoints:]
	}
	return list
}

func (m *Model) post(fn func()) {
	if m.postFn == nil {
		fn()
		return
	}
	if !m.postFn(func() { fn(); m.invalidate() }) {
		m.pendingMu.Lock()
		m.pending = append(m.pending, fn)
		m.pendingMu.Unlock()
	}
}

func (m *Model) runPending() {
	m.pendingMu.Lock()
	list := m.pending
	m.pending = nil
	m.pendingMu.Unlock()
	for _, fn := range list {
		fn()
	}
}

func (m *Model) invalidate() {
	if m.wakeFn != nil {
		m.wakeFn()
	}
}

func (m *Model) refresh() {
	for _, s := range envx.Services() {
		m.status[s.ID] = m.eng.Status(s.ID)
		m.versions[s.ID] = m.eng.InstalledVersions(s.ID)
	}
}

func (m *Model) toast(title, desc, kind string) {
	m.toastMu.Lock()
	m.toasts = append(m.toasts, toastItem{title: title, desc: desc, kind: kind})
	m.toastMu.Unlock()
	m.invalidate()
}

func (m *Model) notify(msg string, ok bool) {
	kind := ""
	if !ok {
		kind = "error"
	}
	m.toast(msg, "", kind)
}

func (m *Model) flushToasts() {
	m.toastMu.Lock()
	list := m.toasts
	m.toasts = nil
	m.toastMu.Unlock()
	for _, t := range list {
		k := ui.ToastDefault
		switch t.kind {
		case "error":
			k = ui.ToastError
		case "warn":
			k = ui.ToastWarning
		default:
			k = ui.ToastSuccess
		}
		m.toaster.Show(t.title, t.desc, k)
	}
}

func (m *Model) switchVersion(id, version string) {
	if err := m.eng.SetActive(id, version); err != nil {
		m.toast("切换失败", err.Error(), "error")
		return
	}
	m.refresh()
	if m.svc == id {
		m.reloadOptimize()
	}
	desc := "当前使用的版本已改变"
	if m.eng.PathOn(id) {
		desc = "当前使用的版本已改变，新打开的终端会使用这个版本"
	}
	m.toast(serviceName(id)+" 已切换到 "+version, desc, "")
}

func (m *Model) removeVersion(id, version string) {
	if m.eng.Active(id) == version && len(m.eng.InstalledVersions(id)) > 1 {
		m.toast("当前版本不能卸载", "请先切换到其他版本", "warn")
		return
	}
	go func() {
		err := m.eng.Remove(id, version)
		m.post(func() {
			if err != nil {
				m.toast("卸载失败", err.Error(), "error")
			} else if len(m.eng.InstalledVersions(id)) == 0 {
				m.toast("已卸载 "+version, serviceName(id)+" 已没有安装版本", "")
			} else {
				m.toast("已卸载 "+version, serviceName(id), "")
			}
			m.refresh()
			if m.svc == id {
				m.reloadOptimize()
			}
		})
	}()
}

func (m *Model) install(id, version, url string) {
	if m.job.Active {
		m.toast("已有安装任务进行中", serviceName(m.job.Service)+" "+m.job.Version, "warn")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.job = Job{Active: true, Service: id, Version: version, Stage: "准备下载"}

	go func() {
		lastPct := -1
		lastStage := ""
		err := m.eng.Install(ctx, id, envx.Release{Version: version, URL: url}, func(p envx.Progress) {
			pct := int(p.Percent() * 100)
			if p.Stage == lastStage && pct == lastPct {
				return
			}
			lastStage = p.Stage
			lastPct = pct
			stage := p.Stage
			percent := p.Percent()
			m.post(func() {
				m.job.Stage = stage
				m.job.Percent = percent
			})
		})
		m.post(func() {
			m.job.Active = false
			m.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				m.toast("已取消安装", serviceName(id)+" "+version, "warn")
			case err != nil:
				m.toast("安装失败", err.Error(), "error")
			default:
				m.toast(serviceName(id)+" "+version+" 安装完成", installDoneHint(id), "")
			}
			m.refresh()
			if m.svc == id {
				m.reloadOptimize()
			}
		})
	}()
}

func (m *Model) cancelInstall() {
	if m.cancel != nil {
		m.cancel()
	}
}

func (m *Model) openFolder(path string) {
	_ = os.MkdirAll(path, 0o755)
	_ = exec.Command("explorer", path).Start()
}

func (m *Model) openInstallDir(id string) {
	path := m.eng.L.AppDir()
	if v := m.eng.Active(id); v != "" {
		path = m.eng.L.InstallDir(id, v)
	}
	m.openFolder(path)
}

func (m *Model) openURL(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func (m *Model) openService(id string) {
	m.page = "service"
	m.svc = id
	m.svcTab = "status"
	m.versionSearch = ""
	m.slowLogLoaded = false
	if len(m.eng.Releases(id)) == 0 && m.fetchState[id] != "fetching" {
		m.fetchService(id)
	}
	if svc, ok := envx.LookupService(id); ok && svc.Kind == envx.KindServer {
		m.svcPort = strconv.Itoa(m.eng.Port(id))
	} else {
		m.svcPort = ""
	}
}

func (m *Model) openServiceTab(id, tab string) {
	m.openService(id)
	m.svcTab = tab
}

func (m *Model) switchState(id string, running bool) (on, busy bool) {
	if m.busy[id] {
		return m.want[id], true
	}
	return running, false
}

func (m *Model) toggleService(id string, on bool) {
	if m.busy[id] {
		return
	}
	m.busy[id] = true
	m.want[id] = on
	go func() {
		var err error
		if on {
			err = m.eng.Start(id)
		} else {
			err = m.eng.Stop(id)
		}
		m.post(func() {
			delete(m.busy, id)
			delete(m.want, id)
			if err != nil {
				if on {
					var conflict *envx.PortConflictError
					if errors.As(err, &conflict) {
						m.conflictOpen = true
						m.conflictID = id
						m.conflictTitle = "无法启动 " + serviceName(id)
						m.conflictText = conflict.Message
					} else {
						m.toast("启动失败", err.Error(), "error")
					}
				} else {
					m.toast("停止失败", err.Error(), "error")
				}
			} else if on {
				m.toast(serviceName(id)+" 已启动", "端口 "+strconv.Itoa(m.eng.Port(id)), "")
				m.scheduleMonitor()
			} else {
				m.toast(serviceName(id)+" 已停止", "", "")
			}
			m.refresh()
		})
	}()
}

// restartService 用于保存运行参数后的“保存并重启”。
func (m *Model) restartService(id string) {
	if m.busy[id] {
		return
	}
	m.busy[id] = true
	m.want[id] = true
	running := m.status[id].Running
	go func() {
		var err error
		if running {
			if err = m.eng.Stop(id); err == nil {
				err = m.eng.Start(id)
			}
		} else {
			err = m.eng.Start(id)
		}
		m.post(func() {
			delete(m.busy, id)
			delete(m.want, id)
			if err != nil {
				m.toast("重启失败", err.Error(), "error")
			} else {
				m.toast(serviceName(id)+" 已重启", "新配置已生效", "")
				m.scheduleMonitor()
			}
			m.refresh()
		})
	}()
}

func (m *Model) serviceRunning(id string) bool {
	return m.status[id].Running
}

func (m *Model) fetchService(id string) {
	if m.fetchState[id] == "fetching" {
		return
	}
	m.fetchState[id] = "fetching"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		list, err := m.eng.OnlineReleases(ctx, id)
		cancel()
		m.post(func() {
			if err != nil {
				m.fetchState[id] = "error"
				m.toast(serviceName(id)+" 版本获取失败", err.Error(), "error")
				return
			}
			m.eng.SetOnlineReleases(id, list)
			m.fetchState[id] = "done"
		})
	}()
}

// checkUpdates 只检查 EchoServer 自身的更新，不碰各软件的版本。
func (m *Model) checkUpdates() {
	if m.checking {
		return
	}
	m.checking = true
	if m.updateToast != 0 {
		m.toaster.Close(m.updateToast)
	}
	m.updateToast = m.toaster.Show("正在检查更新", "当前版本 "+envx.AppVersion, ui.ToastInfo)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		res, err := envx.CheckAppUpdate(ctx)
		cancel()
		m.post(func() {
			m.checking = false
			id := m.updateToast
			switch {
			case err != nil:
				m.toaster.Done(id, "检查更新失败", err.Error(), ui.ToastError)
			case res.Found:
				m.updateURL = res.URL
				m.toaster.Done(id, "发现新版本 "+res.Latest, "当前 "+res.Current+"，可在关于页打开下载", ui.ToastSuccess)
			default:
				m.toaster.Done(id, "已是最新版本", "EchoServer "+res.Current, ui.ToastSuccess)
			}
		})
	}()
}

func serviceName(id string) string {
	if s, ok := envx.LookupService(id); ok {
		return s.Name
	}
	return id
}

func installDoneHint(id string) string {
	switch id {
	case "mysql":
		return "默认 root 空密码，连接信息见配置"
	case "redis":
		return "默认无密码，连接信息见配置"
	}
	return "可在版本页切换"
}

func (m *Model) loadHosts() {
	m.hostsLoaded = true
	text, err := envx.ReadHosts()
	if err != nil {
		m.hostsOK = false
		m.hostsErr = "读取 hosts 失败：" + err.Error()
		m.hostsText = ""
		return
	}
	m.hostsOK = true
	m.hostsErr = ""
	m.hostsText = text
}

func (m *Model) saveHosts() {
	if !m.hostsOK {
		m.toast("hosts 尚未读取", "请先重新载入，确认内容后再保存", "error")
		return
	}
	if err := envx.SaveHosts(m.hostsText); err != nil {
		msg := err.Error()
		if errors.Is(err, iofs.ErrPermission) {
			if eerr := envx.SaveHostsElevated(m.hostsText); eerr == nil {
				m.hostsErr = ""
				m.toast("hosts 已保存", "已通过管理员权限写入", "")
				m.loadHosts()
				return
			} else {
				msg = "需要管理员权限，且提权写入未完成：" + eerr.Error()
			}
		}
		m.hostsErr = msg
		m.toast("hosts 保存失败", msg, "error")
		return
	}
	m.hostsErr = ""
	m.toast("hosts 已保存", "修改立即生效，无需重启服务", "")
	m.loadHosts()
}

func hostsDir() string { return filepath.Dir(envx.HostsPath()) }

func normalizeThemeMode(mode string) string {
	switch mode {
	case "system", "light", "dark":
		return mode
	}
	return "system"
}

func darkForThemeMode(mode string) bool {
	switch mode {
	case "dark":
		return true
	case "light":
		return false
	}
	return app.SystemAppearance() == app.AppearanceDark
}

// setThemeMode 切换 system / light / dark 三种模式并保存。
func (m *Model) setThemeMode(mode string) {
	mode = normalizeThemeMode(mode)
	m.themeMode = mode
	m.dark = darkForThemeMode(mode)
	m.theme, m.palette = buildTheme(m.dark, m.fontMain, m.fontAux)
	if m.ready {
		if mode == "system" {
			app.SetNativeAppearance(app.SystemAppearance())
		} else if m.dark {
			app.SetNativeAppearance(app.AppearanceDark)
		} else {
			app.SetNativeAppearance(app.AppearanceLight)
		}
	}
	_ = m.eng.SetTheme(mode)
	m.invalidate()
}

func (m *Model) toggleTheme() {
	if m.dark {
		m.setThemeMode("light")
	} else {
		m.setThemeMode("dark")
	}
}

func (m *Model) refreshSystemTheme() {
	if m.themeMode != "system" || !m.ready {
		return
	}
	dark := app.SystemAppearance() == app.AppearanceDark
	if dark == m.dark {
		return
	}
	m.dark = dark
	m.theme, m.palette = buildTheme(m.dark, m.fontMain, m.fontAux)
	app.SetNativeAppearance(app.SystemAppearance())
	m.invalidate()
}

func clampFont(v, lo, hi, fallback float32) float32 {
	if v <= 0 {
		return fallback
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// setFontSizes 应用并保存主、辅两档字号。
func (m *Model) setFontSizes(main, aux float32) {
	m.fontMain = clampFont(main, 12, 18, 14)
	m.fontAux = clampFont(aux, 10, 16, 12)
	m.theme, m.palette = buildTheme(m.dark, m.fontMain, m.fontAux)
	_ = m.eng.SetFontSizes(m.fontMain, m.fontAux)
	m.invalidate()
}

// fs 把页面使用的两档设计字号映射到用户选择的字号。
func (m *Model) fs(px float32) float32 {
	switch px {
	case 14:
		return m.fontMain
	case 12:
		return m.fontAux
	}
	return px
}
