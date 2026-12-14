package envx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// downloadClient 只限制建连与等待响应的时间，不限制整体下载时长。
var downloadClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

// Progress 是一次安装的进度快照，界面据此绘制进度条。
type Progress struct {
	Stage string // 当前阶段，例如“下载中”“解压中”
	Done  int64
	Total int64
}

// Percent 返回 0..1 的完成比例；总长度未知时返回 0。
func (p Progress) Percent() float32 {
	if p.Total <= 0 {
		return 0
	}
	return float32(float64(p.Done) / float64(p.Total))
}

// Install 下载并安装一个版本。
func (e *Engine) Install(ctx context.Context, service string, rel Release, progress func(Progress)) error {
	svc, ok := LookupService(service)
	if !ok {
		return fmt.Errorf("未知服务 %s", service)
	}
	if rel.Version == "" || rel.URL == "" {
		return errors.New("版本号与下载地址不能为空")
	}
	dest := e.L.InstallDir(service, rel.Version)
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("%s %s 已安装", svc.Name, rel.Version)
	}
	report := func(stage string, done, total int64) {
		if progress != nil {
			progress(Progress{Stage: stage, Done: done, Total: total})
		}
	}

	archive, err := e.download(ctx, rel.URL, report)
	if err != nil {
		return err
	}

	report("解压中", 0, 0)
	tmp := dest + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	if err := extractArchive(archive, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	// 去掉官方包自带的顶层目录，让可执行文件落在版本目录里。
	flattenSingleDir(tmp, svc.Binary(tmp))
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}

	if err := e.ensureConfig(svc, rel.Version); err != nil {
		return err
	}
	// 第一个装好的版本自动设为当前版本。
	if e.Active(service) == "" {
		return e.SetActive(service, rel.Version)
	}
	return nil
}

// download 把安装包取到 downloads 目录。
func (e *Engine) download(ctx context.Context, url string, report func(string, int64, int64)) (string, error) {
	name := path.Base(strings.SplitN(url, "?", 2)[0])
	if name == "" || name == "." || name == "/" {
		return "", fmt.Errorf("无法从地址推断文件名：%s", url)
	}
	dest := filepath.Join(e.L.DownloadDir(), name)
	if err := os.MkdirAll(e.L.DownloadDir(), 0o755); err != nil {
		return "", err
	}

	var errs []string
	for _, u := range downloadCandidates(url) {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err := e.downloadOne(ctx, u, dest, report); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		return dest, nil
	}
	return "", fmt.Errorf("下载失败：%s", strings.Join(errs, "；"))
}

// downloadCandidates 返回下载地址候选，优先镜像与国内源。
func downloadCandidates(url string) []string {
	var out []string
	switch {
	case strings.Contains(url, "github.com/"):
		for _, m := range githubMirrors {
			out = append(out, m+url)
		}
		out = append(out, url)
	case strings.Contains(url, "https://nodejs.org/dist/"):
		out = append(out, url,
			strings.Replace(url, "https://nodejs.org/dist/", "https://registry.npmmirror.com/-/binary/node/", 1))
	default:
		out = append(out, url)
	}
	return out
}

var githubMirrors = []string{
	"https://ghfast.top/",
	"https://gh-proxy.com/",
	"https://ghproxy.net/",
}

// downloadOne 从单个地址下载到 dest，先写 .part 再改名。
func (e *Engine) downloadOne(ctx context.Context, url, dest string, report func(string, int64, int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "EchoServer/1.0")
	resp, err := downloadClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败：HTTP %d", resp.StatusCode)
	}
	// 有的镜像用 HTML 错误页返回 200，按内容类型挡掉。
	if strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		return fmt.Errorf("下载地址返回了网页，不是安装包")
	}

	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	buf := make([]byte, 256*1024)
	var done int64
	last := time.Now()
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				_ = os.Remove(tmp)
				return err
			}
			done += int64(n)
			// 限制刷新频率，避免频繁重绘界面。
			if time.Since(last) > 100*time.Millisecond {
				if report != nil {
					report("下载中", done, total)
				}
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			f.Close()
			_ = os.Remove(tmp)
			return readErr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if done == 0 {
		_ = os.Remove(tmp)
		return fmt.Errorf("下载文件为空")
	}
	if report != nil {
		report("下载完成", done, done)
	}
	return os.Rename(tmp, dest)
}

// flattenSingleDir 去掉压缩包自带的唯一顶层目录。
func flattenSingleDir(dir, exePath string) {
	if _, err := os.Stat(exePath); err == nil {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return
	}
	inner := filepath.Join(dir, entries[0].Name())
	children, err := os.ReadDir(inner)
	if err != nil {
		return
	}
	for _, ch := range children {
		_ = os.Rename(filepath.Join(inner, ch.Name()), filepath.Join(dir, ch.Name()))
	}
	_ = os.Remove(inner)
}

// extractArchive 解压 .zip / .tar.gz / .tgz。
func extractArchive(archive, dest string) error {
	lower := strings.ToLower(archive)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return extractZip(archive, dest)
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return extractTarGz(archive, dest)
	}
	return fmt.Errorf("暂不支持该压缩格式：%s", filepath.Base(archive))
}

// targetPath 校验压缩包内路径，防止写到目标目录之外（zip slip）。
func targetPath(dest, name string) (string, error) {
	clean := filepath.Clean(filepath.Join(dest, filepath.FromSlash(name)))
	base := filepath.Clean(dest) + string(os.PathSeparator)
	if clean != filepath.Clean(dest) && !strings.HasPrefix(clean, base) {
		return "", fmt.Errorf("压缩包内含非法路径：%s", name)
	}
	return clean, nil
}

// scanLines 把子进程输出按行读出来，交给回调。
func scanLines(r io.Reader, fn func(string)) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64*1024), 1024*1024)
	for s.Scan() {
		fn(strings.TrimRight(s.Text(), "\r"))
	}
}
