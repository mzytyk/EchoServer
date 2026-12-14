package appui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"echoserver/internal/envx"
)

func openDriver(t *testing.T, m *Model) *app.Driver {
	t.Helper()
	delivery, invalidator := new(app.Delivery), new(app.Invalidator)
	m.SetWake(delivery.Post, invalidator.Invalidate)
	page := ui.NewPage(ui.PageConfig{
		View:        m.View,
		Theme:       m.Theme(),
		Invalidator: invalidator,
	})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{
		Width:       1220,
		Height:      800,
		Invalidator: invalidator,
		Delivery:    delivery,
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		m.Close()
		driver.Close()
	})
	return driver
}

func hasLabel(driver *app.Driver, want string) bool {
	for _, label := range driver.Snapshot().Labels {
		if strings.Contains(label.Value, want) {
			return true
		}
	}
	return false
}

func clickControl(t *testing.T, driver *app.Driver, name string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("control %q not found", name)
}

func TestLogoAndWindowIcon(t *testing.T) {
	icon := windowIcon()
	if icon.Size != 512 || len(icon.RGBA) != 512*512*4 {
		t.Fatalf("unexpected WindowIcon size=%d len=%d", icon.Size, len(icon.RGBA))
	}
	path, err := writeICO(t.TempDir(), icon)
	if err != nil {
		t.Fatalf("writeICO: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() == 0 || !filepath.IsAbs(path) {
		t.Fatalf("ico %q missing or empty: err=%v", path, err)
	}
	bmp := logoBitmap()
	if bmp.Width != 512 || bmp.Height != 512 || len(bmp.Pix) != 512*512*4 || bmp.ID == 0 {
		t.Fatalf("unexpected logoBitmap %+v", bmp)
	}
}

func TestPagesRenderInLightAndDark(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		t.Run(mode, func(t *testing.T) {
			eng, err := envx.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := eng.SetTheme(mode); err != nil {
				t.Fatal(err)
			}
			m := New(eng)
			driver := openDriver(t, m)

			// 概览页：常驻服务分母应为 4（Nginx/MySQL/Redis/PHP），而非 7。
			if !hasLabel(driver, "0 / 4") {
				t.Fatal("dashboard should show 0 / 4 for server services")
			}
			if !hasLabel(driver, "命令行工具") {
				t.Fatal("dashboard should display runtime card label")
			}

			// 网站页：新建站点并检查默认端口为 80。
			clickControl(t, driver, "网站")
			if !hasLabel(driver, "网站列表") {
				t.Fatal("sites page did not render")
			}
			clickControl(t, driver, "新建网站")
			if m.sitePort != "80" {
				t.Fatalf("new site default port = %q, want 80", m.sitePort)
			}

			// 服务页（MySQL 状态/版本/配置/日志）。
			m.openService("mysql")
			if err := driver.Resize(1220, 800); err != nil {
				t.Fatal(err)
			}
			for _, tab := range []string{"状态", "版本", "配置", "日志"} {
				clickControl(t, driver, tab)
			}

			// 设置页（外观 / 运行目录 / 关于）。
			clickControl(t, driver, "设置")
			for _, tab := range []string{"外观", "运行目录", "关于"} {
				clickControl(t, driver, tab)
			}
			if !hasLabel(driver, "EchoServer "+envx.AppVersion) {
				t.Fatal("about page missing app version")
			}

			// 收起/展开侧边栏。
			clickControl(t, driver, "收起侧边栏")
			if !m.sidebarCollapsed {
				t.Fatal("sidebar did not collapse")
			}
			clickControl(t, driver, "展开侧边栏")
			if m.sidebarCollapsed {
				t.Fatal("sidebar did not expand")
			}
		})
	}
}
