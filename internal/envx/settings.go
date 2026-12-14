package envx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Settings 是保存到 <root>/settings.json 的用户配置。
type Settings struct {
	// Schema 是配置版本，用于一次性迁移旧默认值。
	Schema int `json:"schema,omitempty"`
	// Ports 记录每个服务的监听端口。
	Ports map[string]int `json:"ports"`
	// Active 记录每个服务当前启用的版本号。
	Active map[string]string `json:"active"`
	// PathOn 记录哪些服务被写进了用户 PATH。
	PathOn map[string]bool `json:"pathOn"`
	// Theme 是界面主题："system" 跟随系统，"dark" 或 "light" 为固定深浅色。
	Theme string `json:"theme"`
	// FontPrimary 是主字号（像素），默认 14。
	FontPrimary float32 `json:"fontPrimary"`
	// FontSecondary 是辅助字号（像素），默认 12。
	FontSecondary float32 `json:"fontSecondary"`
	// SidebarCollapsed 记录侧边栏是否处于收起状态。
	SidebarCollapsed bool `json:"sidebarCollapsed,omitempty"`
	// FontScale 是旧版全局字号倍率，仅用于读取兼容。
	FontScale float32 `json:"fontScale,omitempty"`
	// Sites 是界面里维护的本地站点（Nginx 虚拟主机）。
	Sites []Site `json:"sites,omitempty"`
	// InjectPath 是旧版本的全量 PATH 开关，读取时迁移到 PathOn。
	InjectPath bool `json:"injectPath,omitempty"`
}

func defaultSettings() Settings {
	return Settings{
		Schema:        0, // 由 loadSettings 判断是否需要迁移；新文件写入 4
		Ports:         map[string]int{"php": 9000, "mysql": 3306, "redis": 6379, "nginx": 80},
		Active:        map[string]string{},
		PathOn:        map[string]bool{},
		Theme:         "system",
		FontPrimary:   14,
		FontSecondary: 12,
	}
}

// LoadSettings 读取配置；文件不存在时返回默认值。
func (l Layout) LoadSettings() (Settings, error) {
	s, _, err := l.loadSettings()
	return s, err
}

func (l Layout) loadSettings() (Settings, bool, error) {
	s := defaultSettings()
	data, err := os.ReadFile(filepath.Join(l.Root, "settings.json"))
	if os.IsNotExist(err) {
		s.Schema = 4
		return s, false, l.SaveSettings(s)
	}
	if err != nil {
		return s, false, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, false, err
	}
	if s.Ports == nil {
		s.Ports = map[string]int{}
	}
	// 补齐旧版本配置文件里缺少的键。
	for k, v := range defaultSettings().Ports {
		if s.Ports[k] == 0 {
			s.Ports[k] = v
		}
	}
	if s.Active == nil {
		s.Active = map[string]string{}
	}
	if s.PathOn == nil {
		s.PathOn = map[string]bool{}
	}
	// 旧配置只有一个全局开关：迁移成所有服务都开启。
	if s.InjectPath {
		for _, svc := range Services() {
			s.PathOn[svc.ID] = true
		}
		s.InjectPath = false
	}
	if s.Theme == "" {
		s.Theme = "system"
	}
	if s.FontPrimary <= 0 {
		scale := s.FontScale
		if scale <= 0 {
			scale = 1
		}
		px := float32(14) * scale
		if px < 12 || px > 18 {
			px = 14
		}
		s.FontPrimary = px
	}
	if s.FontSecondary <= 0 {
		s.FontSecondary = 12
	}
	changed := false
	migratedNginxPort := false
	schemaWas := s.Schema
	if s.Schema < 4 {
		if s.FontPrimary == 13 {
			s.FontPrimary = 14
		}
		s.Schema = 4
		changed = true
	}
	if s.FontPrimary < 12 {
		s.FontPrimary = 12
	}
	if s.FontPrimary > 18 {
		s.FontPrimary = 18
	}
	if s.FontSecondary < 10 {
		s.FontSecondary = 10
	}
	if s.FontSecondary > 16 {
		s.FontSecondary = 16
	}
	// 旧站点只有 root 时，拆成网站目录和运行目录，访问路径保持不变。
	for i := range s.Sites {
		site := &s.Sites[i]
		if site.WebsiteDir != "" || site.Root == "" {
			continue
		}
		root := filepath.Clean(site.Root)
		if strings.EqualFold(filepath.Base(root), "public") {
			site.WebsiteDir = filepath.Dir(root)
			site.RunDir = "public"
		} else {
			site.WebsiteDir = root
			site.RunDir = "."
		}
		site.Root = site.DocRoot()
	}
	// 升级到 schema 2 时把默认端口从 8080 改成 80，之后不再重置。
	if schemaWas < 2 {
		if s.Ports["nginx"] == 8080 {
			s.Ports["nginx"] = 80
			migratedNginxPort = true
		}
		changed = true
	}
	if changed {
		if err := l.SaveSettings(s); err != nil {
			return s, migratedNginxPort, err
		}
	}
	return s, migratedNginxPort, nil
}

// SaveSettings 原子地写回配置。
func (l Layout) SaveSettings(s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(l.Root, "settings.json"), data)
}

// writeFileAtomic 先写临时文件再改名，避免写到一半时程序退出留下坏文件。
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
