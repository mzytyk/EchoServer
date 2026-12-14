package envx

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

func TestVersionMatchesVivaTOML(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "viva.toml"))
	if err != nil {
		t.Fatalf("read viva.toml: %v", err)
	}
	re := regexp.MustCompile(`(?m)^version\s*=\s*"([^"]+)"`)
	m := re.FindStringSubmatch(string(data))
	if len(m) < 2 {
		t.Fatal("version not found in viva.toml")
	}
	if m[1] != AppVersion {
		t.Fatalf("viva.toml version %q != envx.AppVersion %q", m[1], AppVersion)
	}
}

func TestSitesSharedPortAndValidation(t *testing.T) {
	eng, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 允许多个不同域名共用 Nginx 80 端口。
	if err := eng.SaveSite("", Site{Name: `Blog "A"`, Domain: "a.local", Port: 80}); err != nil {
		t.Fatalf("save first site on port 80: %v", err)
	}
	if err := eng.SaveSite("", Site{
		Name:    "Site B",
		Domain:  "b.local",
		Port:    80,
		Rewrite: "location / {\n    if (!-e $request_filename) { rewrite ^(.*)$ /index.php?s=$1 last; }\n}",
	}); err != nil {
		t.Fatalf("save second site on port 80: %v", err)
	}

	// 禁止与非 Nginx 服务（例如 MySQL 3306）端口冲突。
	if err := eng.SaveSite("", Site{Name: "Bad", Domain: "c.local", Port: 3306}); err == nil {
		t.Fatal("expected error when site port conflicts with MySQL")
	}

	// 禁止重复域名（包括编辑重命名成已有域名）。
	if err := eng.SaveSite("", Site{Name: "Dup", Domain: "a.local", Port: 80}); err == nil {
		t.Fatal("expected error for duplicate domain on create")
	}
	if err := eng.SaveSite("b.local", Site{Name: "RenameDup", Domain: "a.local", Port: 80}); err == nil {
		t.Fatal("expected error for duplicate domain on rename")
	}

	// Rewrite 已含 location / 时，不应重复输出默认 location / 块。
	bConf, err := os.ReadFile(eng.L.SiteConfPath("b.local"))
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(bConf), "location / {"); count != 1 {
		t.Fatalf("expected exactly 1 'location / {' in b.local conf, got %d:\n%s", count, bConf)
	}

	// 示例 index.php 应对站点名称进行 HTML 转义，且不含未转义引号。
	sites := eng.Sites()
	if len(sites) != 2 {
		t.Fatalf("expected 2 sites, got %d", len(sites))
	}
	idxData, err := os.ReadFile(filepath.Join(sites[0].DocRoot(), "index.php"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(idxData), "Blog &#34;A&#34;") {
		t.Fatalf("expected HTML-escaped site name in index.php, got:\n%s", idxData)
	}

	// 删除站点。
	if err := eng.RemoveSite("a.local"); err != nil {
		t.Fatal(err)
	}
	if len(eng.Sites()) != 1 {
		t.Fatalf("expected 1 site after delete, got %d", len(eng.Sites()))
	}
}

func TestSyncPHPPortUpdatesNginxAndSites(t *testing.T) {
	eng, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// 伪造一个已安装的 Nginx 版本与默认配置。
	nginxSvc, _ := LookupService("nginx")
	nginxDir := eng.L.InstallDir("nginx", "1.26.2")
	if err := os.MkdirAll(nginxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nginxSvc.Binary(nginxDir), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := eng.ensureConfig(nginxSvc, "1.26.2"); err != nil {
		t.Fatal(err)
	}
	if err := eng.SaveSite("", Site{Name: "App", Domain: "app.local", Port: 80}); err != nil {
		t.Fatal(err)
	}

	// 修改 PHP 端口从 9000 -> 9005。
	if err := eng.SetPort("php", 9005); err != nil {
		t.Fatal(err)
	}

	nginxConf, err := os.ReadFile(filepath.Join(nginxDir, "nginx.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(nginxConf), "fastcgi_pass 127.0.0.1:9005;") {
		t.Fatalf("nginx.conf did not update fastcgi_pass:\n%s", nginxConf)
	}

	siteConf, err := os.ReadFile(eng.L.SiteConfPath("app.local"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(siteConf), "fastcgi_pass 127.0.0.1:9005;") {
		t.Fatalf("site conf did not update fastcgi_pass:\n%s", siteConf)
	}
}

func TestQuickConfigRedisSaveAndNginxBlocks(t *testing.T) {
	eng, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// Redis save 留空关闭 RDB 快照。
	if err := eng.SaveConfigValues("redis", "7.4.0", "redis.conf", map[string]string{
		"save":      "",
		"maxmemory": "256mb",
	}); err != nil {
		t.Fatal(err)
	}
	rawRedis, err := os.ReadFile(filepath.Join(eng.L.InstallDir("redis", "7.4.0"), "redis.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawRedis), `save ""`) {
		t.Fatalf("expected `save \"\"` in redis.conf, got:\n%s", rawRedis)
	}
	vals, err := eng.ConfigValues("redis", "7.4.0", "redis.conf", []string{"save", "maxmemory"})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := vals["save"]; !ok || v != "" {
		t.Fatalf("expected empty save value present in map, got ok=%v v=%q", ok, v)
	}

	// Nginx 缺失 worker_connections 时应插入 events { 块，而不是 http { 块。
	nginxPath := filepath.Join(eng.L.InstallDir("nginx", "1.26.2"), "nginx.conf")
	if err := os.MkdirAll(filepath.Dir(nginxPath), 0o755); err != nil {
		t.Fatal(err)
	}
	minimalNginx := "worker_processes 1;\nevents {\n}\nhttp {\n}\n"
	if err := os.WriteFile(nginxPath, []byte(minimalNginx), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := eng.SaveConfigValues("nginx", "1.26.2", "nginx.conf", map[string]string{
		"worker_connections": "2048",
	}); err != nil {
		t.Fatal(err)
	}
	updatedNginx, err := os.ReadFile(nginxPath)
	if err != nil {
		t.Fatal(err)
	}
	eventsIdx := strings.Index(string(updatedNginx), "events {")
	httpIdx := strings.Index(string(updatedNginx), "http {")
	wcIdx := strings.Index(string(updatedNginx), "worker_connections 2048;")
	if !(eventsIdx >= 0 && wcIdx > eventsIdx && wcIdx < httpIdx) {
		t.Fatalf("worker_connections inserted into wrong block:\n%s", updatedNginx)
	}
}

func TestFlattenSingleDir(t *testing.T) {
	mysqlSvc, _ := LookupService("mysql")

	// 场景 1：exe 已位于正确路径（tmp/bin/mysqld.exe），不应误把 bin 目录摊平。
	dir1 := t.TempDir()
	binDir := filepath.Join(dir1, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mysqlSvc.Binary(dir1), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	flattenSingleDir(dir1, mysqlSvc.Binary(dir1))
	if _, err := os.Stat(mysqlSvc.Binary(dir1)); err != nil {
		t.Fatalf("flattenSingleDir wrongly flattened valid bin/ dir: %v", err)
	}

	// 场景 2：多包了一层 wrapper 目录（tmp/mysql-8.4/bin/mysqld.exe），应正确摊平。
	dir2 := t.TempDir()
	wrapped := filepath.Join(dir2, "mysql-8.4", "bin")
	if err := os.MkdirAll(wrapped, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wrapped, "mysqld.exe"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	flattenSingleDir(dir2, mysqlSvc.Binary(dir2))
	if _, err := os.Stat(mysqlSvc.Binary(dir2)); err != nil {
		t.Fatalf("flattenSingleDir failed to flatten wrapper dir: %v", err)
	}
}

func TestLogsIsolationAndConcurrency(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	logsA := NewLogs(50)
	logsA.SetLogPath(func(s string) string { return filepath.Join(dirA, s+".log") })
	logsB := NewLogs(50)
	logsB.SetLogPath(func(s string) string { return filepath.Join(dirB, s+".log") })

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			logsA.Add("php", "hello A")
			_ = logsA.Snapshot("php")
		}()
		go func() {
			defer wg.Done()
			logsB.Add("php", "hello B")
			_ = logsB.Snapshot("php")
		}()
	}
	wg.Wait()

	dataA, err := os.ReadFile(filepath.Join(dirA, "php.log"))
	if err != nil || !strings.Contains(string(dataA), "hello A") || strings.Contains(string(dataA), "hello B") {
		t.Fatalf("logsA polluted or missing: err=%v data=%q", err, dataA)
	}
	dataB, err := os.ReadFile(filepath.Join(dirB, "php.log"))
	if err != nil || !strings.Contains(string(dataB), "hello B") || strings.Contains(string(dataB), "hello A") {
		t.Fatalf("logsB polluted or missing: err=%v data=%q", err, dataB)
	}
}

func TestEngineConfigConcurrency(t *testing.T) {
	eng, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = eng.SetTheme("dark")
			_ = eng.SetFontSizes(14, 12)
			_ = eng.SetSidebarCollapsed(true)
		}()
		go func() {
			defer wg.Done()
			_ = eng.Theme()
			_, _ = eng.FontSizes()
			_ = eng.SidebarCollapsed()
			_ = eng.Port("nginx")
			_ = eng.Active("php")
			_ = eng.Sites()
		}()
	}
	wg.Wait()
}
