package envx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Engine 是界面使用的运行时门面。
type Engine struct {
	L     Layout
	Cfg   Settings
	Logs  *Logs
	Procs *Procs

	// cfgMu 保护 Cfg：界面线程与后台安装/卸载/启停 goroutine 会并发读写设置。
	cfgMu sync.RWMutex
	// mu 保护 online：界面线程读列表，后台 goroutine 写在线查询结果。
	mu     sync.Mutex
	online map[string][]Release
}

// Open 初始化引擎：准备目录、读取配置与版本清单。
func Open(root string) (*Engine, error) {
	layout, err := NewLayout(root)
	if err != nil {
		return nil, err
	}
	cfg, migratedNginxPort, err := layout.loadSettings()
	if err != nil {
		return nil, err
	}
	logs := NewLogs(400)
	logs.SetLogPath(layout.LogFile)
	e := &Engine{L: layout, Cfg: cfg, Logs: logs, Procs: NewProcs(logs),
		online: map[string][]Release{}}
	// 数据目录搬过位置或手工删过链接时，按保存的当前版本重建 junction。
	for _, svc := range Services() {
		if version := e.Active(svc.ID); version != "" && e.Installed(svc.ID, version) {
			_ = linkDir(layout.CurrentLink(svc.ID), layout.InstallDir(svc.ID, version))
		}
	}
	if err := e.EnsureWebRoot(); err != nil {
		return nil, err
	}
	// 老版本的 nginx.conf 里还没有站点目录的 include，补一次。
	_ = e.ensureSitesInclude()
	// 只在从旧 schema 迁移默认 8080 → 80 的那一次同步已有配置，不每次启动改写。
	if migratedNginxPort {
		_ = e.syncPortConfig("nginx", 8080, 80)
	}
	return e, nil
}

// Root 返回 EchoServer 的根目录。
func (e *Engine) Root() string { return e.L.Root }

// Theme 返回保存的主题模式。
func (e *Engine) Theme() string {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return e.Cfg.Theme
}

// SetTheme 保存主题模式。
func (e *Engine) SetTheme(mode string) error {
	e.cfgMu.Lock()
	defer e.cfgMu.Unlock()
	e.Cfg.Theme = mode
	return e.L.SaveSettings(e.Cfg)
}

// FontSizes 返回保存的主、辅字号。
func (e *Engine) FontSizes() (main, aux float32) {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return e.Cfg.FontPrimary, e.Cfg.FontSecondary
}

// SetFontSizes 保存主、辅字号。
func (e *Engine) SetFontSizes(main, aux float32) error {
	e.cfgMu.Lock()
	defer e.cfgMu.Unlock()
	e.Cfg.FontPrimary = main
	e.Cfg.FontSecondary = aux
	return e.L.SaveSettings(e.Cfg)
}

// SidebarCollapsed 返回侧边栏是否收起。
func (e *Engine) SidebarCollapsed() bool {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return e.Cfg.SidebarCollapsed
}

// SetSidebarCollapsed 保存侧边栏收起状态。
func (e *Engine) SetSidebarCollapsed(collapsed bool) error {
	e.cfgMu.Lock()
	defer e.cfgMu.Unlock()
	e.Cfg.SidebarCollapsed = collapsed
	return e.L.SaveSettings(e.Cfg)
}

// Port 返回服务配置的端口，未配置时用默认值。
func (e *Engine) Port(id string) int {
	e.cfgMu.RLock()
	p := e.Cfg.Ports[id]
	e.cfgMu.RUnlock()
	if p > 0 {
		return p
	}
	if svc, ok := LookupService(id); ok && svc.DefaultPort > 0 {
		return svc.DefaultPort
	}
	return 0
}

// SetPort 修改端口并同步写入已安装版本的配置。
func (e *Engine) SetPort(id string, port int) error {
	old := e.Port(id)
	e.cfgMu.Lock()
	if e.Cfg.Ports == nil {
		e.Cfg.Ports = map[string]int{}
	}
	e.Cfg.Ports[id] = port
	err := e.L.SaveSettings(e.Cfg)
	e.cfgMu.Unlock()
	if err != nil {
		return err
	}
	if old == port {
		return nil
	}
	return e.syncPortConfig(id, old, port)
}

// syncPortConfig 改已安装版本的监听端口，PHP 端口还会同步 Nginx 的 fastcgi_pass。
func (e *Engine) syncPortConfig(id string, old, port int) error {
	if old <= 0 || port <= 0 {
		return nil
	}
	if id == "php" {
		return e.syncPHPPortInNginx(old, port)
	}
	svc, ok := LookupService(id)
	if !ok {
		return nil
	}
	var patterns []*regexp.Regexp
	switch id {
	case "nginx":
		patterns = []*regexp.Regexp{regexp.MustCompile(`(?m)^(\s*listen\s+)` + strconv.Itoa(old) + `(;)`)}
	case "mysql":
		patterns = []*regexp.Regexp{regexp.MustCompile(`(?m)^(\s*port\s*=\s*)` + strconv.Itoa(old) + `\b`)}
	case "redis":
		patterns = []*regexp.Regexp{regexp.MustCompile(`(?m)^(\s*port\s+)` + strconv.Itoa(old) + `\b`)}
	default:
		return nil
	}
	var errs []error
	for _, version := range e.InstalledVersions(id) {
		for _, name := range svc.ConfigFiles() {
			path := filepath.Join(e.L.ConfigDir(id, version), name)
			if err := replaceInFile(path, patterns, "${1}"+strconv.Itoa(port)+"${2}"); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (e *Engine) syncPHPPortInNginx(old, port int) error {
	re := []*regexp.Regexp{
		regexp.MustCompile(`(?m)^(\s*fastcgi_pass\s+127\.0\.0\.1:)` + strconv.Itoa(old) + `(;)`),
	}
	repl := "${1}" + strconv.Itoa(port) + "${2}"
	var errs []error
	for _, version := range e.InstalledVersions("nginx") {
		path := filepath.Join(e.L.ConfigDir("nginx", version), "nginx.conf")
		if err := replaceInFile(path, re, repl); err != nil {
			errs = append(errs, err)
		}
	}
	if entries, err := os.ReadDir(e.L.VhostDir()); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".conf") {
				continue
			}
			path := filepath.Join(e.L.VhostDir(), entry.Name())
			if err := replaceInFile(path, re, repl); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func replaceInFile(path string, patterns []*regexp.Regexp, repl string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	next := string(data)
	for _, re := range patterns {
		next = re.ReplaceAllString(next, repl)
	}
	if next == string(data) {
		return nil
	}
	return os.WriteFile(path, []byte(next), 0o644)
}

// Active 返回服务当前启用的版本号，没有时为空。
func (e *Engine) Active(id string) string {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return e.Cfg.Active[id]
}

// Installed 判断某个版本是否已安装（以可执行文件为准）。
func (e *Engine) Installed(id, version string) bool {
	svc, ok := LookupService(id)
	if !ok || version == "" {
		return false
	}
	_, err := os.Stat(svc.Binary(e.L.InstallDir(id, version)))
	return err == nil
}

// InstalledVersions 列出已安装版本，按版本号从高到低。
func (e *Engine) InstalledVersions(id string) []string {
	entries, err := os.ReadDir(e.L.AppDir())
	if err != nil {
		return nil
	}
	prefix := id + "-"
	var out []string
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		version := strings.TrimPrefix(entry.Name(), prefix)
		if e.Installed(id, version) {
			out = append(out, version)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return CompareVersions(out[i], out[j]) > 0 })
	return out
}

// SetActive 切换当前版本：重建 current 目录联接、保存设置、同步 PATH。
func (e *Engine) SetActive(id, version string) error {
	if !e.Installed(id, version) {
		return fmt.Errorf("%s %s 尚未安装", id, version)
	}
	link := e.L.CurrentLink(id)
	if err := linkDir(link, e.L.InstallDir(id, version)); err != nil {
		return fmt.Errorf("创建目录联接失败：%w", err)
	}
	e.cfgMu.Lock()
	if e.Cfg.Active == nil {
		e.Cfg.Active = map[string]string{}
	}
	e.Cfg.Active[id] = version
	err := e.L.SaveSettings(e.Cfg)
	e.cfgMu.Unlock()
	if err != nil {
		return err
	}
	return e.SyncPath()
}

// Remove 卸载一个版本：清理版本自己的安装目录，配置也随目录一起删除。
func (e *Engine) Remove(id, version string) error {
	wasActive := e.Active(id) == version
	if wasActive {
		if len(e.InstalledVersions(id)) > 1 {
			return fmt.Errorf("%s %s 是当前版本，请先切换到其他版本再卸载", id, version)
		}
		if e.Procs.Status(id, 0).Running {
			if err := e.Stop(id); err != nil {
				return fmt.Errorf("停止 %s 失败：%w", id, err)
			}
		}
		link := e.L.CurrentLink(id)
		if err := removeDirLink(link); err != nil {
			return fmt.Errorf("移除当前版本目录联接失败：%w", err)
		}
		e.cfgMu.Lock()
		delete(e.Cfg.Active, id)
		err := e.L.SaveSettings(e.Cfg)
		e.cfgMu.Unlock()
		if err != nil {
			return err
		}
		// PATH 里可能还指向 env/<服务>，清空当前版本后一起移除。
		_ = e.SyncPath()
	}
	return os.RemoveAll(e.L.InstallDir(id, version))
}

// Start 启动服务；MySQL 首次启动会自动初始化数据目录。
func (e *Engine) Start(id string) error {
	svc, ok := LookupService(id)
	if !ok {
		return fmt.Errorf("未知服务 %s", id)
	}
	if svc.Kind == KindRuntime {
		return fmt.Errorf("%s 是命令行运行时，无需启动", svc.Name)
	}
	version := e.Active(id)
	if version == "" {
		return fmt.Errorf("请先安装 %s 并选择一个版本", svc.Name)
	}
	if !e.Installed(id, version) {
		return fmt.Errorf("当前版本 %s 文件不完整，请重新安装", version)
	}
	if e.Procs.Status(id, 0).Running {
		return fmt.Errorf("%s 已在运行", svc.Name)
	}
	if err := checkServiceConflict(svc, e.Port(id)); err != nil {
		return fmt.Errorf("%s：%w", svc.Name, err)
	}
	if id == "mysql" {
		if err := e.initMySQL(version); err != nil {
			return err
		}
	}
	launch := Launch{
		InstallDir: e.L.InstallDir(id, version),
		ConfigDir:  e.L.ConfigDir(id, version),
		DataDir:    e.L.DataDir(id),
		Port:       e.Port(id),
	}
	// 启动时才创建 data/<服务>，程序启动时不预建。
	if err := os.MkdirAll(launch.DataDir, 0o755); err != nil {
		return err
	}
	// 启动 Nginx 前创建 server/nginx，避免通配 include 因目录不存在而失败。
	if id == "nginx" {
		for _, dir := range []string{e.L.VhostDir(), e.L.WebDir()} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
	}
	exe, args := svc.Command(launch)
	if id == "redis" {
		// Redis 不接受带盘符的配置路径，启动前复制到安装目录并用相对路径传入。
		conf := filepath.Join(launch.ConfigDir, "redis.conf")
		dst := filepath.Join(launch.InstallDir, "echoserver-redis.conf")
		if data, err := os.ReadFile(conf); err == nil {
			if err := os.WriteFile(dst, data, 0o644); err == nil {
				args = []string{"echoserver-redis.conf"}
			}
		}
	}
	if err := e.Procs.Start(id, exe, args, launch.InstallDir); err != nil {
		return fmt.Errorf("启动失败：%w", err)
	}
	// 给进程一点启动时间，立即退出通常意味着缺少 DLL 或配置有误。
	time.Sleep(500 * time.Millisecond)
	if !e.Procs.Status(id, 0).Running {
		return fmt.Errorf("%s 启动后立即退出，请到“运行日志”查看原因", svc.Name)
	}
	return nil
}

// Stop 停止服务。
func (e *Engine) Stop(id string) error {
	svc, ok := LookupService(id)
	if !ok {
		return fmt.Errorf("未知服务 %s", id)
	}
	version := e.Active(id)
	var graceful *exec.Cmd
	if version != "" {
		launch := Launch{
			InstallDir: e.L.InstallDir(id, version),
			ConfigDir:  e.L.ConfigDir(id, version),
			DataDir:    e.L.DataDir(id),
			Port:       e.Port(id),
		}
		if exe, args := svc.StopCommand(launch); exe != "" {
			graceful = exec.Command(exe, args...)
			graceful.Dir = launch.InstallDir
		}
	}
	return e.Procs.Stop(id, graceful)
}

// Status 返回服务运行状态。
func (e *Engine) Status(id string) Status { return e.Procs.Status(id, e.Port(id)) }

// Sample 返回服务进程当前的 CPU 与内存占用。
func (e *Engine) Sample(id string) (Sample, bool) { return e.Procs.Sample(id) }

// AnyRunning 返回是否至少有一个常驻服务正在运行。
func (e *Engine) AnyRunning() bool {
	for _, svc := range Services() {
		if svc.Kind == KindServer && e.Procs.Status(svc.ID, 0).Running {
			return true
		}
	}
	return false
}

// initMySQL 在数据目录为空时执行 --initialize-insecure，生成初始库。
func (e *Engine) initMySQL(version string) error {
	data := e.L.DataDir("mysql")
	if err := os.MkdirAll(data, 0o755); err != nil {
		return err
	}
	system := filepath.Join(data, "mysql")
	if _, err := os.Stat(system); err == nil {
		return nil
	}
	entries, _ := os.ReadDir(data)
	if len(entries) > 0 {
		return fmt.Errorf("MySQL 数据目录不为空但缺少系统库：%s（请备份后清空该目录再启动）", data)
	}
	svc, _ := LookupService("mysql")
	if err := e.ensureConfig(svc, version); err != nil {
		return err
	}
	cfg := filepath.Join(e.L.ConfigDir("mysql", version), "my.ini")
	bin := svc.Binary(e.L.InstallDir("mysql", version))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin,
		"--defaults-file="+cfg,
		"--initialize-insecure",
		"--console")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	for _, line := range splitLines(string(out)) {
		e.Logs.Add("mysql", line)
	}
	if err != nil {
		return fmt.Errorf("初始化 MySQL 数据目录失败：%w", err)
	}
	e.Logs.Add("mysql", "数据目录初始化完成，root 账号为空密码")
	return nil
}

// splitLines 把多行输出拆成单行。
func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			line := s[start:i]
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			if line != "" {
				out = append(out, line)
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// SetPathOn 打开或关闭某个服务的 PATH 注入，并立即同步。
func (e *Engine) SetPathOn(id string, on bool) error {
	e.cfgMu.Lock()
	if e.Cfg.PathOn == nil {
		e.Cfg.PathOn = map[string]bool{}
	}
	e.Cfg.PathOn[id] = on
	err := e.L.SaveSettings(e.Cfg)
	e.cfgMu.Unlock()
	if err != nil {
		return err
	}
	return e.SyncPath()
}

// PathOn 返回某个服务是否已写入 PATH。
func (e *Engine) PathOn(id string) bool {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return e.Cfg.PathOn[id]
}

// SyncPath 按各服务的开关重建用户 PATH 中的 EchoServer 条目。
func (e *Engine) SyncPath() error {
	var entries []string
	for _, svc := range Services() {
		if !e.PathOn(svc.ID) || e.Active(svc.ID) == "" {
			continue
		}
		root := e.L.CurrentLink(svc.ID)
		entries = append(entries, root)
		if svc.BinDir != "" {
			entries = append(entries, filepath.Join(root, svc.BinDir))
		}
	}
	return SyncUserPath(e.L.EnvDir(), entries)
}
