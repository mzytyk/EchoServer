package appui

import (
	"fmt"
	"path/filepath"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"echoserver/internal/appui/icons"
	"echoserver/internal/envx"
)

func (m *Model) settingsPage() {
	if m.settingsTab == "" {
		m.settingsTab = "appearance"
	}
	m.pageFrame(func() {
		m.pageHead("设置", "主题、字号、运行目录与版本")
		ui.Row().Grow(1).FillWidth().Gap(18).Items(ui.Stretch).Children(func() {
			m.settingsNav()
			ui.Column().Grow(1).FillHeight().Children(func() {
				switch m.settingsTab {
				case "appearance":
					m.appearanceSettings()
				case "directories":
					m.directorySettings()
				default:
					m.aboutSettings()
				}
			})
		})
	})
}

func (m *Model) settingsNav() {
	p := m.palette
	m.card().Width(196).FillHeight().Children(func() {
		items := []struct {
			id    string
			label string
			icon  gfx.Icon
		}{
			{"appearance", "外观", icons.Sun},
			{"directories", "运行目录", icons.Layers},
			{"about", "关于", icons.Settings},
		}
		for _, item := range items {
			id, label, icon := item.id, item.label, item.icon
			selected := m.settingsTab == id
			b := ui.Button(label).Variant(components.ButtonGhost).FillWidth().
				Height(34).PadX(8).Radius(controlRadius).Justify(ui.Start).Transition()
			if selected {
				b = m.navSelected(b)
			}
			b.Children(func() {
				ui.Row().FillWidth().Gap(9).Items(ui.Center).Children(func() {
					color := p.muted
					if selected {
						color = p.text
					}
					ui.Icon(icon).Size(16, 16).Color(color)
					ui.Text(label).FontSize(m.fs(14)).Color(p.text)
				})
			})
			b = handPointer(b, label)
			if b.Clicked() {
				m.settingsTab = id
			}
		}
	})
}

func (m *Model) appearanceSettings() {
	p := m.palette
	m.card().FillHeight().Children(func() {
		m.cardTitle("外观", "主题跟随系统，字号用于整个界面")
		m.settingRow("颜色模式", "跟随系统自动切换深浅色", func() {
			m.themeChoices()
		})
		m.hairline()
		m.settingRow("主字号", "标题、按钮与正文", func() {
			m.fontChoices(&m.fontMain, []float32{13, 14, 15}, 14)
		})
		m.hairline()
		m.settingRow("辅助字号", "说明、标签与表格辅助信息", func() {
			m.fontChoices(&m.fontAux, []float32{11, 12, 13}, 12)
		})
		ui.Row().Grow(1)
		m.hairline()
		ui.Row().FillWidth().Items(ui.Center).Gap(12).Children(func() {
			ui.Text("主题和字号修改后立即保存").FontSize(m.fs(12)).Color(p.faint).Grow(1)
			if m.quietButton("恢复默认", gfx.Icon{}).Clicked() {
				m.setFontSizes(14, 12)
				m.setThemeMode("system")
			}
		})
	})
}

func (m *Model) settingRow(title, desc string, control func()) {
	p := m.palette
	ui.Row().FillWidth().Items(ui.Center).Gap(16).Children(func() {
		ui.Column().Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(title).FontSize(m.fs(14)).Color(p.text)
			ui.Text(desc).FontSize(m.fs(12)).Color(p.muted).MaxLines(1).Ellipsis()
		})
		control()
	})
}

func (m *Model) themeChoices() {
	p := m.palette
	ui.Row().Height(30).Pad(2).Gap(2).Radius(controlRadius).Background(p.soft).
		Items(ui.Center).Children(func() {
		for _, mode := range []string{"system", "dark", "light"} {
			mode := mode
			b := m.segmentChoice(themeModeLabel(mode), m.themeMode == mode)
			if b.Clicked() {
				m.setThemeMode(mode)
			}
		}
	})
}

func (m *Model) fontChoices(value *float32, options []float32, def float32) {
	p := m.palette
	ui.Row().Height(30).Pad(2).Gap(2).Radius(controlRadius).Background(p.soft).
		Items(ui.Center).Children(func() {
		for _, size := range options {
			size := size
			label := fmt.Sprintf("%.0fpx", size)
			if size == def {
				label += " · 默认"
			}
			b := m.segmentChoice(label, *value == size)
			if b.Clicked() {
				*value = size
				m.setFontSizes(m.fontMain, m.fontAux)
			}
		}
	})
}

// segmentChoice 是紧凑的分段选项，标签使用辅助字号。
func (m *Model) segmentChoice(label string, on bool) ui.Box {
	p := m.palette
	b := ui.Button(label).Variant(components.ButtonGhost).Height(26).PadX(10).
		Radius(controlRadius - 2).Justify(ui.Center).Transition()
	if on {
		b = b.Background(p.selected).Hover(ui.Look{}.Background(p.selected))
	} else {
		b = b.Hover(ui.Look{}.Background(p.hover))
	}
	b.Children(func() {
		color := p.muted
		if on {
			color = p.text
		}
		ui.Text(label).FontSize(m.fs(12)).Color(color)
	})
	return handPointer(b, label)
}

func (m *Model) directorySettings() {
	p := m.palette
	m.card().FillHeight().Children(func() {
		m.cardTitle("运行目录", "版本、配置、数据和日志都在这里")
		ui.Text(m.eng.Root()).FontSize(m.fs(12)).Color(p.muted).MaxLines(1)
		ui.Flow().FillWidth().Gap(8).LineGap(8).Children(func() {
			root := m.button("根目录", icons.FolderOpen).Tooltip("打开 EchoServer 数据根目录，版本、配置、数据和日志都在这里")
			if root.Clicked() {
				m.openFolder(m.eng.Root())
			}
			if m.button("网站目录", icons.FolderOpen).Clicked() {
				m.openFolder(filepath.Join(m.eng.Root(), "www"))
			}
			if m.button("数据目录", icons.FolderOpen).Clicked() {
				m.openFolder(m.eng.L.DataRoot())
			}
			if m.button("日志目录", icons.FolderOpen).Clicked() {
				m.openFolder(m.eng.L.LogDir())
			}
		})
		ui.Column().Height(8)
		m.directoryHint("app", "程序与内置工具")
		m.directoryHint("env", "各语言与运行时版本")
		m.directoryHint("data", "MySQL、Redis 等持久化数据")
		m.directoryHint("logs", "服务运行日志")
		m.directoryHint("downloads", "安装包与下载缓存")
		m.directoryHint("www", "网站根目录")
		m.directoryHint("server/nginx", "生成的 Nginx server 块")
	})
}

func (m *Model) directoryHint(name, desc string) {
	p := m.palette
	ui.Row().FillWidth().Height(32).PadX(8).Gap(10).Items(ui.Center).Radius(controlRadius).
		Hover(ui.Look{}.Background(p.soft)).Children(func() {
		ui.Text(name).FontSize(m.fs(12)).Color(p.text).Width(96)
		ui.Text(desc).FontSize(m.fs(12)).Color(p.muted).Grow(1)
	})
}

func (m *Model) aboutSettings() {
	p := m.palette
	m.card().FillHeight().Children(func() {
		ui.Row().FillWidth().Gap(12).Items(ui.Center).Children(func() {
			m.appLogo(40)
			ui.Column().Grow(1).Gap(3).Children(func() {
				ui.Text("关于").FontSize(m.fs(14)).Bold().Color(p.text)
				ui.Text("原生 Viva 界面，不使用 WebView").FontSize(m.fs(12)).Color(p.muted)
			})
		})
		m.aboutRow("版本", "EchoServer "+envx.AppVersion)
		m.aboutRow("运行时", "Go + Viva，GPU 直接绘制")
		m.aboutRow("界面", "自定义标题栏，浅色与深色主题")
		m.aboutRow("数据目录", m.eng.Root())
		m.hairline()
		ui.Row().FillWidth().Items(ui.Center).Gap(12).Children(func() {
			ui.Column().Grow(1).Gap(2).Children(func() {
				ui.Text("检查更新").FontSize(m.fs(14)).Color(p.text)
				ui.Text("从发布地址获取最新版本信息").FontSize(m.fs(12)).Color(p.muted)
			})
			if m.updateURL != "" {
				if m.quietButton("打开下载页", icons.ExternalLink).Clicked() {
					m.openURL(m.updateURL)
				}
			}
			if m.accentButton("检查更新").Clicked() {
				m.checkUpdates()
			}
		})
		m.hairline()
		ui.Row().FillWidth().Items(ui.Center).Gap(12).Children(func() {
			ui.Column().Grow(1).Gap(2).Children(func() {
				ui.Text("GitHub").FontSize(m.fs(14)).Color(p.text)
				ui.Text("在浏览器中打开项目主页").FontSize(m.fs(12)).Color(p.muted)
			})
			if m.quietButton("打开", icons.ExternalLink).Clicked() {
				m.openURL(envx.RepoURL)
			}
		})
	})
}

func (m *Model) aboutRow(label, value string) {
	p := m.palette
	ui.Row().FillWidth().Height(34).Items(ui.Center).Children(func() {
		ui.Text(label).FontSize(m.fs(12)).Color(p.muted).Width(96)
		ui.Text(value).FontSize(m.fs(14)).Color(p.text).Grow(1).MaxLines(1).Ellipsis()
	})
}

func themeModeLabel(mode string) string {
	switch mode {
	case "system":
		return "跟随系统"
	case "dark":
		return "深色"
	case "light":
		return "浅色"
	}
	return mode
}
