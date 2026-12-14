// Package envx 管理数据目录、安装、版本切换、进程和日志。
package envx

import (
	"os"
	"path/filepath"
	"strings"
)

// Layout 是数据目录，程序目录不可写时退回本地应用数据目录。
type Layout struct {
	Root string
}

// DefaultRoot 返回默认数据目录。
func DefaultRoot() string {
	if dir := strings.TrimSpace(os.Getenv("ECHOSERVER_DATA_DIR")); dir != "" {
		return filepath.Clean(dir)
	}
	if dir, ok := portableRoot(); ok {
		return dir
	}
	if dir := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); dir != "" {
		return filepath.Join(dir, "EchoServer")
	}
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "EchoServer")
	}
	return filepath.Join(homeDir(), ".echoserver")
}

// portableRoot 在正式安装且程序目录可写时返回该目录。
func portableRoot() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	if !strings.EqualFold(strings.TrimSuffix(filepath.Base(exe), ".exe"), "EchoServer") {
		return "", false
	}
	dir := filepath.Dir(exe)
	if tmp := os.TempDir(); tmp != "" && strings.HasPrefix(strings.ToLower(dir), strings.ToLower(tmp)) {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return "", false
	}
	probe := filepath.Join(dir, ".echoserver-write-test")
	file, err := os.Create(probe)
	if err != nil {
		return "", false
	}
	file.Close()
	_ = os.Remove(probe)
	return dir, true
}

func homeDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

// legacyRoots 列出可能需要迁移的旧数据目录，按优先级排列。
func legacyRoots() []string {
	var roots []string
	seen := map[string]bool{}
	add := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		dir = filepath.Clean(dir)
		key := strings.ToLower(dir)
		if seen[key] || strings.EqualFold(dir, DefaultRoot()) {
			return
		}
		seen[key] = true
		roots = append(roots, dir)
	}

	if exe, err := os.Executable(); err == nil {
		add(filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		add(wd)
	}
	return roots
}

// NewLayout 创建目录布局，只保证根目录存在。
func NewLayout(root string) (Layout, error) {
	l := Layout{Root: root}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return l, err
	}
	return l, nil
}

func (l Layout) AppDir() string           { return filepath.Join(l.Root, "app") }
func (l Layout) EnvDir() string           { return filepath.Join(l.Root, "env") }
func (l Layout) DataRoot() string         { return filepath.Join(l.Root, "data") }
func (l Layout) LogDir() string           { return filepath.Join(l.Root, "logs") }
func (l Layout) DownloadDir() string      { return filepath.Join(l.Root, "downloads") }
func (l Layout) ServerDir() string        { return filepath.Join(l.Root, "server") }
func (l Layout) VhostDir() string         { return filepath.Join(l.ServerDir(), "nginx") }
func (l Layout) WebDir() string           { return filepath.Join(l.Root, "www") }
func (l Layout) DataDir(id string) string { return filepath.Join(l.DataRoot(), id) }
func (l Layout) LogFile(id string) string { return filepath.Join(l.LogDir(), id+".log") }

// InstallDir 是某个服务某个版本的安装目录，配置也放在这里。
func (l Layout) InstallDir(id, version string) string {
	return filepath.Join(l.AppDir(), id+"-"+version)
}

// ConfigDir 兼容旧调用：配置已收进版本目录，与安装目录相同。
func (l Layout) ConfigDir(id, version string) string {
	return l.InstallDir(id, version)
}

// CurrentLink 是“当前版本”目录联接的位置，可直接加入 PATH。
func (l Layout) CurrentLink(id string) string {
	return filepath.Join(l.EnvDir(), id)
}
