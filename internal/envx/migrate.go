package envx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// OpenDefault 打开默认数据目录。
func OpenDefault() (*Engine, error) {
	dataRoot := DefaultRoot()
	migratedFrom := ""
	for _, legacy := range legacyRoots() {
		done, err := migrateLegacy(legacy, dataRoot)
		if err != nil {
			return nil, fmt.Errorf("迁移旧数据失败（%s）：%w", legacy, err)
		}
		if done {
			migratedFrom = legacy
			break
		}
	}
	eng, err := Open(dataRoot)
	if err != nil {
		return nil, err
	}
	if migratedFrom != "" {
		// 旧 PATH 指向旧数据目录，清掉后按新位置重新写入。
		_ = SyncUserPath(migratedFrom, nil)
		_ = eng.SyncPath()
	}
	return eng, nil
}

// migrateLegacy 把旧数据目录复制到现在的数据目录。
func migrateLegacy(oldRoot, newRoot string) (bool, error) {
	oldRoot = filepath.Clean(oldRoot)
	newRoot = filepath.Clean(newRoot)
	if oldRoot == "" || newRoot == "" || strings.EqualFold(oldRoot, newRoot) {
		return false, nil
	}
	// settings.json 存在说明已经迁过，不再覆盖用户后来的修改。
	if _, err := os.Stat(filepath.Join(newRoot, "settings.json")); err == nil {
		return false, nil
	}
	// 只迁移看起来真的装过东西的旧目录，避免把源码目录误当数据目录。
	if !hasOldData(oldRoot) {
		return false, nil
	}
	if err := os.MkdirAll(newRoot, 0o755); err != nil {
		return false, err
	}

	next := Layout{Root: newRoot}

	// 已是当前目录结构时只换根，env 里的联接由 Open 重建。
	for _, name := range []string{"app", "data", "logs", "downloads", "server", "www"} {
		if err := copyTree(filepath.Join(oldRoot, name), filepath.Join(newRoot, name)); err != nil {
			return false, fmt.Errorf("复制 %s：%w", name, err)
		}
	}

	// 更早的 runtime 与 config 目录合并进 app/<服务>-<版本>。
	var moves []pathMove
	oldRuntime := filepath.Join(oldRoot, "runtime")
	services, _ := os.ReadDir(oldRuntime)
	for _, serviceEntry := range services {
		if !serviceEntry.IsDir() {
			continue
		}
		service := serviceEntry.Name()
		versions, _ := os.ReadDir(filepath.Join(oldRuntime, service))
		for _, versionEntry := range versions {
			if !versionEntry.IsDir() || versionEntry.Name() == "current" {
				continue
			}
			version := versionEntry.Name()
			from := filepath.Join(oldRuntime, service, version)
			to := next.InstallDir(service, version)
			if err := copyTree(from, to); err != nil {
				return false, fmt.Errorf("复制 %s %s：%w", service, version, err)
			}
			moves = append(moves, pathMove{old: from, new: to})
			oldConfig := filepath.Join(oldRoot, "config", service, version)
			if err := copyTree(oldConfig, to); err != nil {
				return false, fmt.Errorf("复制 %s %s 的配置：%w", service, version, err)
			}
			moves = append(moves, pathMove{old: oldConfig, new: to})
		}
		moves = append(moves, pathMove{
			old: filepath.Join(oldRuntime, service, "current"),
			new: next.CurrentLink(service),
		})
	}

	// settings.json 最后写入，作为迁移完成的标记。
	cfg := settingsOrDefault(oldRoot)
	for i := range cfg.Sites {
		cfg.Sites[i].WebsiteDir = rewritePathPrefix(cfg.Sites[i].WebsiteDir, oldRoot, newRoot)
		cfg.Sites[i].Root = rewritePathPrefix(cfg.Sites[i].Root, oldRoot, newRoot)
	}
	if err := next.SaveSettings(cfg); err != nil {
		return false, err
	}

	// 配置里写死了旧路径，迁移后统一改到新位置。
	replacements := pathReplacements(moves, oldRoot, newRoot)
	for _, path := range configTextFiles(next) {
		rewriteTextFile(path, replacements)
	}
	return true, nil
}

// hasOldData 判断目录里是否有值得迁移的内容。
func hasOldData(root string) bool {
	for _, name := range []string{"settings.json", "app", "runtime"} {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			return true
		}
	}
	return false
}

type pathMove struct{ old, new string }

// pathReplacements 把旧绝对路径换成新绝对路径。
func pathReplacements(moves []pathMove, oldRoot, newRoot string) []string {
	var pairs []string
	add := func(old, next string) {
		if old == "" || next == "" || old == next {
			return
		}
		pairs = append(pairs,
			filepath.Clean(old), filepath.Clean(next),
			filepath.ToSlash(filepath.Clean(old)), filepath.ToSlash(filepath.Clean(next)),
		)
	}
	sort.SliceStable(moves, func(i, j int) bool { return len(moves[i].old) > len(moves[j].old) })
	for _, move := range moves {
		add(move.old, move.new)
	}
	add(oldRoot, newRoot)
	return pairs
}

// rewriteTextFile 对配置文件做纯文本替换；不存在或读不了的文件直接跳过。
func rewriteTextFile(path string, pairs []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	text := string(data)
	next := strings.NewReplacer(pairs...).Replace(text)
	if next == text {
		return
	}
	_ = os.WriteFile(path, []byte(next), 0o644)
}

// configTextFiles 返回迁移后可能需要改写路径的文件。
func configTextFiles(l Layout) []string {
	var out []string
	for _, svc := range Services() {
		for _, version := range installedVersionsIn(l, svc.ID) {
			for _, name := range svc.ConfigFiles() {
				out = append(out, filepath.Join(l.InstallDir(svc.ID, version), name))
			}
		}
	}
	entries, _ := os.ReadDir(l.VhostDir())
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".conf") {
			out = append(out, filepath.Join(l.VhostDir(), entry.Name()))
		}
	}
	return out
}

// installedVersionsIn 是迁移阶段用的版本枚举，避免依赖尚未构造的 Engine。
func installedVersionsIn(l Layout, id string) []string {
	entries, err := os.ReadDir(l.AppDir())
	if err != nil {
		return nil
	}
	prefix := id + "-"
	var out []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), prefix) {
			out = append(out, strings.TrimPrefix(entry.Name(), prefix))
		}
	}
	return out
}

func rewritePathPrefix(value, oldRoot, newRoot string) string {
	if value == "" {
		return value
	}
	if strings.HasPrefix(strings.ToLower(value), strings.ToLower(oldRoot)) {
		return newRoot + value[len(oldRoot):]
	}
	return value
}

// copyTree 递归复制目录或文件；目标已存在时覆盖文件。
func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil // junction/symlink 由 Open 重建
	}
	if info.IsDir() {
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyTree(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		// 正在运行的 Nginx 等会占住日志文件；日志不是关键数据，跳过即可。
		if strings.HasSuffix(strings.ToLower(src), ".log") {
			return nil
		}
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, info.Mode().Perm())
}

// settingsOrDefault 是迁移时读取旧设置的辅助方法；旧文件损坏或不存在时返回默认值。
func settingsOrDefault(root string) Settings {
	data, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if err != nil {
		return defaultSettings()
	}
	cfg := defaultSettings()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultSettings()
	}
	if cfg.Active == nil {
		cfg.Active = map[string]string{}
	}
	if cfg.PathOn == nil {
		cfg.PathOn = map[string]bool{}
	}
	if cfg.Theme == "" {
		cfg.Theme = "system"
	}
	return cfg
}
