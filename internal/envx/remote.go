package envx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Release 是从官方发布页查到的一个可安装版本。
type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Note    string `json:"note,omitempty"`
}

// Arch 返回下载包的架构说明，界面用于展示。
func (r Release) Arch() string { return r.Note }

// 在线版本清单：全部从各软件的官方发布源拉取，不内置任何版本。
const (
	nodeIndexURL   = "https://nodejs.org/dist/index.json"
	nginxIndexURL  = "https://nginx.org/download/"
	phpReleaseURL  = "https://windows.php.net/downloads/releases/"
	phpArchiveURL  = "https://windows.php.net/downloads/releases/archives/"
	redisReleases  = "https://api.github.com/repos/redis-windows/redis-windows/releases?per_page=100"
	redisLegacy    = "https://api.github.com/repos/tporadowski/redis/releases?per_page=30"
	goIndexURL     = "https://golang.google.cn/dl/?mode=json&include=all"
	goIndexAltURL  = "https://go.dev/dl/?mode=json&include=all"
	goDownloadBase = "https://golang.google.cn/dl/"
	pythonIndexURL = "https://www.python.org/ftp/python/"
	mysqlTagsURL   = "https://api.github.com/repos/mysql/mysql-server/tags?per_page=100"
	mysqlCDNBase   = "https://cdn.mysql.com/Downloads/MySQL-"
)

var httpClient = &http.Client{Timeout: 25 * time.Second}

// OnlineReleases 从官方发布源查询某个服务的全部可用版本。
func (e *Engine) OnlineReleases(ctx context.Context, id string) ([]Release, error) {
	switch id {
	case "php":
		return fetchPHP(ctx)
	case "nodejs":
		return fetchNode(ctx)
	case "nginx":
		return fetchNginx(ctx)
	case "redis":
		return fetchRedis(ctx)
	case "go":
		return fetchGo(ctx)
	case "python":
		return fetchPython(ctx)
	case "mysql":
		return fetchMySQL(ctx)
	}
	return nil, fmt.Errorf("%s 暂不支持在线查询", id)
}

// Releases 返回在线查询到的可安装版本。
func (e *Engine) Releases(id string) []Release {
	e.mu.Lock()
	online := append([]Release(nil), e.online[id]...)
	e.mu.Unlock()
	return online
}

// SetOnlineReleases 记下某个服务的在线清单，只放在内存里，下次启动重新查询。
func (e *Engine) SetOnlineReleases(id string, list []Release) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.online == nil {
		e.online = map[string][]Release{}
	}
	e.online[id] = list
}

// fetchPHP 解析官方发布目录与归档目录里的 Windows x64 压缩包。
func fetchPHP(ctx context.Context) ([]Release, error) {
	re := regexp.MustCompile(`php-(\d+\.\d+\.\d+)-Win32-v[cs]\d+-x64\.zip`)
	seen := map[string]bool{}
	var out []Release
	for _, base := range []string{phpReleaseURL, phpArchiveURL} {
		body, err := getText(ctx, base)
		if err != nil {
			continue
		}
		for _, m := range re.FindAllStringSubmatch(body, -1) {
			version := m[1]
			if seen[version] {
				continue
			}
			seen[version] = true
			out = append(out, Release{
				Version: version,
				URL:     base + m[0],
				Note:    "Windows x64",
			})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有从官方目录解析到 PHP 版本")
	}
	// PHP 的大版本跨度大（7.x ~ 8.x），保留全部，方便回退到旧版本。
	return limitN(out, 0), nil
}

// fetchNode 读取 nodejs.org 的 index.json，取 Windows x64 压缩包。
func fetchNode(ctx context.Context) ([]Release, error) {
	body, err := getText(ctx, nodeIndexURL)
	if err != nil {
		return nil, err
	}
	var index []struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(body), &index); err != nil {
		return nil, err
	}
	var out []Release
	for _, item := range index {
		v := trimVersion(item.Version)
		major, _, _ := strings.Cut(v, ".")
		if n, err := atoiSafe(major); err != nil || n < 16 {
			continue
		}
		// 预发布版（含 -alpha/-rc 等）不提供安装，避免列表里混入半成品。
		if strings.Contains(v, "-") {
			continue
		}
		out = append(out, Release{
			Version: v,
			URL:     "https://nodejs.org/dist/v" + v + "/node-v" + v + "-win-x64.zip",
			Note:    "Windows x64",
		})
	}
	return limitN(out, 60), nil
}

// fetchNginx 从官方下载目录的索引页里找 zip 包。
func fetchNginx(ctx context.Context) ([]Release, error) {
	body, err := getText(ctx, nginxIndexURL)
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile(`nginx-(\d+\.\d+\.\d+)\.zip`)
	seen := map[string]bool{}
	var out []Release
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		v := m[1]
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, Release{
			Version: v,
			URL:     "https://nginx.org/download/nginx-" + v + ".zip",
			Note:    "Windows 官方构建",
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有从 nginx.org 解析到版本")
	}
	return limitN(out, 80), nil
}

// fetchRedis 使用 redis-windows 的构建，旧系统回退到 5.x。
func fetchRedis(ctx context.Context) ([]Release, error) {
	out, err := fetchRedisRepo(ctx, redisReleases, "Windows 64 位 · msys2", "-msys2.zip")
	if err == nil && len(out) > 0 {
		return groupLatestMinor(out), nil
	}
	legacy, legacyErr := fetchRedisRepo(ctx, redisLegacy, "Windows 维护版", "Redis-x64")
	if legacyErr != nil {
		if err != nil {
			return nil, err
		}
		return nil, legacyErr
	}
	if len(legacy) == 0 {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("Redis 没有可下载的 zip")
	}
	return groupLatestMinor(legacy), nil
}

// fetchRedisRepo 解析某个 GitHub 仓库的 Releases，只保留符合后缀的 zip 资产。
func fetchRedisRepo(ctx context.Context, api, note, suffix string) ([]Release, error) {
	body, err := getText(ctx, api)
	if err != nil {
		return nil, err
	}
	var releases []struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(body), &releases); err != nil {
		return nil, err
	}
	var out []Release
	for _, rel := range releases {
		version := trimVersion(rel.TagName)
		if strings.Contains(version, "-") {
			continue
		}
		for _, asset := range rel.Assets {
			if strings.HasSuffix(asset.Name, ".zip") && strings.HasSuffix(asset.Name, suffix) {
				out = append(out, Release{
					Version: version,
					URL:     asset.URL,
					Note:    note,
				})
				break
			}
		}
	}
	return out, nil
}

// groupLatestMinor 每个主次版本只保留最新的补丁，避免 8.x 的小版本刷满列表。
func groupLatestMinor(list []Release) []Release {
	best := map[string]Release{}
	for _, r := range list {
		parts := strings.SplitN(trimVersion(r.Version), ".", 3)
		if len(parts) < 2 {
			continue
		}
		key := parts[0] + "." + parts[1]
		if old, ok := best[key]; !ok || CompareVersions(r.Version, old.Version) > 0 {
			best[key] = r
		}
	}
	out := make([]Release, 0, len(best))
	for _, r := range best {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		return CompareVersions(out[i].Version, out[j].Version) > 0
	})
	return out
}

// fetchGo 读 Go 官方发布 JSON，取 Windows amd64 压缩包。
func fetchGo(ctx context.Context) ([]Release, error) {
	var body string
	var err error
	for _, u := range []string{goIndexURL, goIndexAltURL} {
		body, err = getText(ctx, u)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	var items []struct {
		Version string `json:"version"`
		Stable  bool   `json:"stable"`
		Files   []struct {
			Filename string `json:"filename"`
			OS       string `json:"os"`
			Arch     string `json:"arch"`
			Kind     string `json:"kind"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		return nil, err
	}
	var out []Release
	for _, item := range items {
		if !item.Stable {
			continue
		}
		for _, f := range item.Files {
			if f.OS == "windows" && f.Arch == "amd64" && f.Kind == "archive" {
				out = append(out, Release{
					Version: trimVersion(item.Version),
					URL:     goDownloadBase + f.Filename,
					Note:    "Windows amd64",
				})
				break
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("Go 官方源没有返回 Windows 版本")
	}
	return limitN(out, 40), nil
}

// fetchPython 解析 python.org 的版本目录，拼出 Windows embeddable 包。
func fetchPython(ctx context.Context) ([]Release, error) {
	body, err := getText(ctx, pythonIndexURL)
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile(`href="(3)\.(\d+)\.(\d+)/"`)
	seen := map[string]bool{}
	var candidates []Release
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		v := m[1] + "." + m[2] + "." + m[3]
		minor, _ := atoiSafe(m[2])
		if seen[v] || minor < 9 {
			continue
		}
		seen[v] = true
		candidates = append(candidates, Release{
			Version: v,
			URL:     pythonIndexURL + v + "/python-" + v + "-embed-amd64.zip",
			Note:    "Windows embeddable",
		})
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("python.org 没有解析到版本")
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return CompareVersions(candidates[i].Version, candidates[j].Version) > 0
	})
	out := filterDownloadable(ctx, candidates, 40)
	if len(out) == 0 {
		return nil, fmt.Errorf("python.org 没有可下载的 Windows embed 包")
	}
	return out, nil
}

// filterDownloadable 并发探测候选地址，只保留真正存在的包，最多保留 n 个。
func filterDownloadable(ctx context.Context, list []Release, n int) []Release {
	ok := make([]bool, len(list))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, rel := range list {
		wg.Add(1)
		go func(i int, url string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ok[i] = headOK(ctx, url)
		}(i, rel.URL)
	}
	wg.Wait()
	out := make([]Release, 0, n)
	for i, rel := range list {
		if !ok[i] {
			continue
		}
		out = append(out, rel)
		if n > 0 && len(out) >= n {
			break
		}
	}
	return out
}

// fetchMySQL 从官方标签取版本号，并探测可下载的 Windows x64 包。
func fetchMySQL(ctx context.Context) ([]Release, error) {
	re := regexp.MustCompile(`^mysql-(\d+\.\d+\.\d+)$`)
	seen := map[string]bool{}
	var versions []string
	for page := 1; page <= 3; page++ {
		body, err := getText(ctx, fmt.Sprintf("%s&page=%d", mysqlTagsURL, page))
		if err != nil {
			break
		}
		var tags []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal([]byte(body), &tags); err != nil {
			break
		}
		for _, tag := range tags {
			m := re.FindStringSubmatch(tag.Name)
			if m == nil || seen[m[1]] {
				continue
			}
			seen[m[1]] = true
			versions = append(versions, m[1])
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("MySQL 没有取到版本标签")
	}
	sort.SliceStable(versions, func(i, j int) bool {
		return CompareVersions(versions[i], versions[j]) > 0
	})

	var out []Release
	for _, v := range versions {
		if len(out) >= 12 || len(seen) > 400 {
			break
		}
		series := v[:strings.LastIndex(v, ".")]
		url := mysqlCDNBase + series + "/mysql-" + v + "-winx64.zip"
		if !headOK(ctx, url) {
			continue
		}
		out = append(out, Release{Version: v, URL: url, Note: "Windows x64"})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("MySQL 官方 CDN 没有可下载的 Windows 包")
	}
	return out, nil
}

// headOK 用 HEAD 探测地址是否存在，跟随重定向。
func headOK(ctx context.Context, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "EchoServer/0.1")
	resp, err := httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// getText 发起一次带 UA 的 GET；官方站点对空 UA 不友好。
func getText(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "EchoServer/0.1 (+https://github.com/mzytyk/EchoServer)")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s 返回 %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// limitN 去重并按版本号倒序；n <= 0 表示不截断。
func limitN(list []Release, n int) []Release {
	seen := map[string]bool{}
	out := make([]Release, 0, len(list))
	for _, r := range list {
		if seen[r.Version] {
			continue
		}
		seen[r.Version] = true
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return CompareVersions(out[i].Version, out[j].Version) > 0
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// atoiSafe 是给版本号前缀用的小工具。
func atoiSafe(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, os.ErrInvalid
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, os.ErrInvalid
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}

// CompareVersions 比较两个形如 8.3.14 的版本号，返回 -1 / 0 / 1。
func CompareVersions(a, b string) int {
	as := strings.Split(strings.TrimPrefix(a, "v"), ".")
	bs := strings.Split(strings.TrimPrefix(b, "v"), ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var an, bn int
		if i < len(as) {
			an, _ = atoiSafe(as[i])
		}
		if i < len(bs) {
			bn, _ = atoiSafe(bs[i])
		}
		if an != bn {
			if an < bn {
				return -1
			}
			return 1
		}
	}
	return 0
}
