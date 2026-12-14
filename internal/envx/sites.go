package envx

import (
	"fmt"
	"html"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Site 是一个 Nginx 虚拟主机，文档根由网站目录和运行目录拼出。
type Site struct {
	Name       string `json:"name"`
	Domain     string `json:"domain"`
	WebsiteDir string `json:"websiteDir,omitempty"`
	RunDir     string `json:"runDir,omitempty"`
	// Root 是最终文档根，保留在配置里兼容旧版本，并方便排查。
	Root    string `json:"root,omitempty"`
	Port    int    `json:"port"`
	PHP     string `json:"php,omitempty"` // 留空表示跟随当前 PHP 版本
	Rewrite string `json:"rewrite,omitempty"`
}

// DocRoot 返回 Nginx 实际使用的文档根：网站目录 + 运行目录。
func (s Site) DocRoot() string {
	if strings.TrimSpace(s.WebsiteDir) == "" {
		return strings.TrimSpace(s.Root)
	}
	run := strings.TrimSpace(s.RunDir)
	if run == "" || run == "." {
		return s.WebsiteDir
	}
	return filepath.Join(s.WebsiteDir, run)
}

// Sites 返回全部站点配置的副本。
func (e *Engine) Sites() []Site {
	e.cfgMu.RLock()
	defer e.cfgMu.RUnlock()
	return append([]Site(nil), e.Cfg.Sites...)
}

// SiteConfPath 返回某个站点生成的 Nginx 配置路径。
func (l Layout) SiteConfPath(domain string) string {
	return filepath.Join(l.VhostDir(), siteSlug(domain)+".conf")
}

// SaveSite 保存站点，允许共用端口，但禁止重复域名和占用非 Nginx 服务的端口。
func (e *Engine) SaveSite(original string, s Site) error {
	original = strings.TrimSpace(strings.ToLower(original))
	s.Name = strings.TrimSpace(s.Name)
	s.Domain = strings.TrimSpace(strings.ToLower(s.Domain))
	s.WebsiteDir = strings.TrimSpace(s.WebsiteDir)
	s.RunDir = strings.TrimSpace(s.RunDir)
	s.Rewrite = strings.TrimSpace(s.Rewrite)
	if s.Domain == "" {
		return fmt.Errorf("域名不能为空")
	}
	if !siteDomainRE.MatchString(s.Domain) {
		return fmt.Errorf("域名只能包含字母、数字、点和短横线：%s", s.Domain)
	}
	if s.Port <= 0 || s.Port > 65535 {
		return fmt.Errorf("端口需要在 1–65535 之间")
	}
	for _, svc := range Services() {
		if svc.Kind != KindServer || svc.ID == "nginx" {
			continue
		}
		if e.Port(svc.ID) == s.Port {
			return fmt.Errorf("端口 %d 已被 %s 使用，请换一个", s.Port, svc.Name)
		}
	}
	for _, old := range e.Sites() {
		if original != "" && strings.EqualFold(old.Domain, original) {
			continue
		}
		if strings.EqualFold(old.Domain, s.Domain) {
			return fmt.Errorf("域名 %s 已存在", s.Domain)
		}
	}
	if s.Name == "" {
		s.Name = s.Domain
	}
	if s.WebsiteDir == "" {
		s.WebsiteDir = filepath.Join(e.L.WebDir(), siteSlug(s.Domain))
	}
	if s.RunDir == "" {
		s.RunDir = "public"
	}
	run, err := cleanRunDir(s.RunDir)
	if err != nil {
		return err
	}
	s.RunDir = run
	s.Root = s.DocRoot()
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return err
	}
	// 空目录里放一个示例首页，打开域名就能看到效果。
	index := filepath.Join(s.Root, "index.php")
	if _, err := os.Stat(index); os.IsNotExist(err) {
		_ = os.WriteFile(index, []byte(siteIndexPHP(s.Name)), 0o644)
	}
	if err := os.MkdirAll(e.L.VhostDir(), 0o755); err != nil {
		return err
	}
	conf := e.renderSiteConf(s)
	if err := os.WriteFile(e.L.SiteConfPath(s.Domain), []byte(conf), 0o644); err != nil {
		return err
	}
	if original != "" && !strings.EqualFold(original, s.Domain) {
		_ = os.Remove(e.L.SiteConfPath(original))
	}

	e.cfgMu.Lock()
	list := append([]Site(nil), e.Cfg.Sites...)
	replaced := false
	for i := range list {
		if original != "" && strings.EqualFold(list[i].Domain, original) {
			list[i] = s
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, s)
	}
	e.Cfg.Sites = list
	err = e.L.SaveSettings(e.Cfg)
	e.cfgMu.Unlock()
	if err != nil {
		return err
	}
	return e.ensureSitesInclude()
}

// RemoveSite 删除站点配置；站点目录保留，里面的代码不会丢。
func (e *Engine) RemoveSite(domain string) error {
	e.cfgMu.Lock()
	out := make([]Site, 0, len(e.Cfg.Sites))
	for _, s := range e.Cfg.Sites {
		if !strings.EqualFold(s.Domain, domain) {
			out = append(out, s)
		}
	}
	e.Cfg.Sites = out
	err := e.L.SaveSettings(e.Cfg)
	e.cfgMu.Unlock()
	if rmErr := os.Remove(e.L.SiteConfPath(domain)); rmErr != nil && !os.IsNotExist(rmErr) {
		return rmErr
	}
	return err
}

var (
	siteDomainRE   = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
	rootLocationRE = regexp.MustCompile(`(?m)^\s*location\s+/\s*\{`)
)

// cleanRunDir 把运行目录规范成相对路径，禁止绝对路径和跳出网站目录。
func cleanRunDir(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "." || v == "/" || v == `\` {
		return ".", nil
	}
	if filepath.IsAbs(v) || filepath.VolumeName(v) != "" {
		return "", fmt.Errorf("运行目录要相对网站目录，例如 public")
	}
	v = strings.ReplaceAll(v, `\`, "/")
	clean := path.Clean(strings.TrimPrefix(v, "/"))
	if clean == "." {
		return ".", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("运行目录不能跳出网站目录")
	}
	return filepath.FromSlash(clean), nil
}

// siteSlug 把域名转成安全的文件名。
func siteSlug(domain string) string {
	return strings.NewReplacer(".", "-", ":", "-", "*", "wildcard").Replace(strings.ToLower(domain))
}

// renderSiteConf 生成一个站点的 Nginx server 块。
func (e *Engine) renderSiteConf(s Site) string {
	phpPort := e.Port("php")
	root := filepath.ToSlash(s.DocRoot())
	params := "conf/fastcgi_params"
	if v := e.Active("nginx"); v != "" {
		params = filepath.ToSlash(filepath.Join(e.L.InstallDir("nginx", v), "conf", "fastcgi_params"))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# EchoServer 站点 %s，由界面生成，可手工修改\n", s.Name)
	if s.PHP != "" {
		fmt.Fprintf(&b, "# 偏好 PHP %s；请求仍由当前运行的 PHP-CGI 处理\n", s.PHP)
	}
	b.WriteString("server {\n")
	fmt.Fprintf(&b, "    listen %d;\n", s.Port)
	fmt.Fprintf(&b, "    server_name %s;\n", s.Domain)
	fmt.Fprintf(&b, "    root %q;\n", root)
	b.WriteString("    index index.php index.html;\n\n")
	if s.Rewrite != "" {
		b.WriteString("    # 站点自定义 Rewrite\n")
		for _, line := range strings.Split(strings.ReplaceAll(s.Rewrite, "\r\n", "\n"), "\n") {
			b.WriteString("    " + line + "\n")
		}
		b.WriteString("\n")
	}
	if !rootLocationRE.MatchString(s.Rewrite) {
		b.WriteString("    location / {\n        try_files $uri $uri/ /index.php?$query_string;\n    }\n\n")
	}
	b.WriteString("    location ~ \\.php$ {\n")
	fmt.Fprintf(&b, "        fastcgi_pass 127.0.0.1:%d;\n", phpPort)
	b.WriteString("        fastcgi_index index.php;\n")
	b.WriteString("        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;\n")
	fmt.Fprintf(&b, "        include %q;\n", params)
	b.WriteString("    }\n}\n")
	return b.String()
}

// ensureSitesInclude 保证当前 nginx.conf 的 http 块里包含 server/nginx。
func (e *Engine) ensureSitesInclude() error {
	v := e.Active("nginx")
	if v == "" {
		return nil
	}
	path := filepath.Join(e.L.ConfigDir("nginx", v), "nginx.conf")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	text := string(data)
	dir := filepath.ToSlash(e.L.VhostDir())
	if strings.Contains(text, dir+"/*.conf") {
		return nil
	}
	at := strings.LastIndex(text, "}")
	if at < 0 {
		return nil
	}
	line := "\n    # 界面里新建的站点\n    include \"" + dir + "/*.conf\";\n"
	text = text[:at] + line + text[at:]
	return os.WriteFile(path, []byte(text), 0o644)
}

func siteIndexPHP(name string) string {
	safe := html.EscapeString(name)
	return "<?php\n?>\n<h1>" + safe + " 已就绪</h1>\n<p>PHP <?php echo PHP_VERSION; ?></p>\n"
}
