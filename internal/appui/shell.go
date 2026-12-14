package appui

import (
	"fmt"
	"strconv"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"echoserver/internal/appui/icons"
	"echoserver/internal/envx"
)

// View 绘制整个窗口。
func (m *Model) View() {
	m.runPending()
	m.flushToasts()

	p := m.palette
	ui.Column().Fill().Background(p.bg).Children(func() {
		m.topBar()
		m.hairline()
		ui.Row().Grow(1).Children(func() {
			m.sidebar()
			ui.Column().Width(1).FillHeight().Background(p.line)
			ui.Column().Grow(1).MinWidth(0).FillHeight().Children(func() {
				switch m.page {
				case "dashboard":
					m.dashboardPage()
				case "service":
					m.servicePage()
				case "sites":
					m.sitesPage()
				case "hosts":
					m.hostsPage()
				case "settings":
					m.settingsPage()
				default:
					m.dashboardPage()
				}
			})
		})
	})

	m.modals()
	ui.Toasts(&m.toaster)
}

func (m *Model) topBar() {
	p := m.palette
	leading, trailing := ui.TitlebarInsets()
	ui.Row().FillWidth().Height(40).Background(p.bg).Gap(2).
		PadLeft(leading + 10).PadRight(trailing + 8).Items(ui.Center).Children(func() {
		ui.Row().Grow(1).FillHeight().Gap(8).Items(ui.Center).MovesWindow().Children(func() {
			m.appLogo(18)
			ui.Text("EchoServer").FontSize(m.fs(14)).Bold().Color(p.text)
			ui.Column().Width(1).Height(13).Background(p.line)
			ui.Text("本地开发环境管理").FontSize(m.fs(12)).Color(p.muted).MaxLines(1)
			ui.Text("v" + envx.AppVersion).FontSize(m.fs(11)).Color(p.faint).MaxLines(1)
		})
		sideLabel, sideIcon := "收起侧边栏", icons.PanelLeftClose
		if m.sidebarCollapsed {
			sideLabel, sideIcon = "展开侧边栏", icons.PanelLeftOpen
		}
		if m.titleIconButton(sideLabel, sideIcon).Clicked() {
			m.toggleSidebar()
		}
		if m.titleIconButton("检查更新", icons.CloudDownload).Clicked() {
			m.checkUpdates()
		}
		icon := icons.Moon
		themeLabel := "切换到深色模式"
		if m.dark {
			icon = icons.Sun
			themeLabel = "切换到浅色模式"
		}
		if m.titleIconButton(themeLabel, icon).Clicked() {
			m.toggleTheme()
		}
		if m.titleIconButton("在 GitHub 上查看", icons.Github).Clicked() {
			m.openURL(envx.RepoURL)
		}
		settings := m.titleIconButton("设置", icons.Settings)
		if m.page == "settings" {
			settings = settings.Background(p.selected)
		}
		if settings.Clicked() {
			m.page = "settings"
		}
	})
}

func (m *Model) sidebar() {
	p := m.palette
	width := float32(212)
	padTop, padBottom, padLeft, padRight := float32(10), float32(10), float32(12), float32(10)
	if m.sidebarCollapsed {
		width = 56
		padTop, padBottom, padLeft, padRight = 8, 8, 8, 8
	}
	ui.Scroll().Width(width).MinWidth(width).MaxWidth(width).Shrink(0).FillHeight().Background(p.sidebar).Children(func() {
		ui.Column().FillWidth().PadSides(padTop, padBottom, padLeft, padRight).Gap(6).Children(func() {
			m.navLabel("工作区")
			m.navItem("dashboard", "概览", icons.LayoutDashboard)
			m.navItem("sites", "网站", icons.Globe)
			m.navItem("hosts", "HOSTS", icons.Network)

			ui.Column().Height(4)
			m.navLabel("服务")
			groups := []struct {
				label string
				ids   []string
			}{
				{"Web 服务器", []string{"nginx"}},
				{"数据库", []string{"mysql"}},
				{"缓存与消息队列", []string{"redis"}},
				{"语言与运行时", []string{"php", "nodejs", "go", "python"}},
			}
			for _, group := range groups {
				m.navGroupLabel(group.label)
				for _, id := range group.ids {
					if svc, ok := envx.LookupService(id); ok {
						m.serviceNav(svc)
					}
				}
			}
		})
	})
}

func (m *Model) toggleSidebar() {
	m.sidebarCollapsed = !m.sidebarCollapsed
	_ = m.eng.SetSidebarCollapsed(m.sidebarCollapsed)
	m.invalidate()
}

func (m *Model) navLabel(label string) {
	if m.sidebarCollapsed {
		return
	}
	ui.Row().FillWidth().Height(26).PadX(8).Items(ui.Center).Children(func() {
		ui.Text(label).FontSize(m.fs(11)).Bold().Color(m.palette.muted)
	})
}

func (m *Model) navGroupLabel(label string) {
	if m.sidebarCollapsed {
		return
	}
	ui.Row().FillWidth().Height(26).PadX(8).Items(ui.Center).Children(func() {
		ui.Text(label).FontSize(m.fs(11)).Color(m.palette.faint)
	})
}

func (m *Model) navItem(page, label string, icon gfx.Icon) {
	p := m.palette
	selected := m.page == page
	if m.sidebarCollapsed {
		b := ui.Button(label).Variant(components.ButtonGhost).Size(40, 40).Pad(0).
			Radius(rowRadius).Justify(ui.Center).Transition().Tooltip(label)
		if selected {
			b = m.navSelected(b)
		}
		b.Children(func() {
			color := p.muted
			if selected {
				color = p.text
			}
			ui.Icon(icon).Size(18, 18).Color(color)
		})
		b = handPointer(b, label)
		if b.Clicked() {
			m.page = page
			if page == "hosts" {
				m.loadHosts()
			}
		}
		return
	}
	b := ui.Button(label).Variant(components.ButtonGhost).FillWidth().
		Height(32).PadX(8).Radius(rowRadius).Justify(ui.Start).Transition()
	if selected {
		b = m.navSelected(b)
	}
	b.Children(func() {
		ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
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
		m.page = page
		if page == "hosts" {
			m.loadHosts()
		}
	}
}

func (m *Model) serviceNav(svc envx.Service) {
	p := m.palette
	selected := m.page == "service" && m.svc == svc.ID
	if m.sidebarCollapsed {
		row := ui.Row().Size(40, 40).Radius(rowRadius).Items(ui.Center).Justify(ui.Center).
			Transition().
			HitWith(ui.ID(), svc.Name, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
			Tooltip(svc.Name)
		hover := p.soft
		if selected {
			row = m.navSelected(row)
			hover = p.selected
		}
		row = row.Hover(ui.Look{}.Background(hover))
		row.Children(func() {
			m.serviceIconIn(svc.ID, 26, row, selected)
		})
		if row.Clicked() {
			m.openService(svc.ID)
		}
		return
	}
	row := ui.Row().FillWidth().Height(34).PadSides(0, 8, 0, 8).Gap(8).
		Radius(rowRadius).Items(ui.Center).Transition().
		HitWith(ui.ID(), svc.Name, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand})
	hover := p.soft
	if selected {
		row = m.navSelected(row)
		hover = p.selected
	}
	row = row.Hover(ui.Look{}.Background(hover))
	row.Children(func() {
		m.serviceIconIn(svc.ID, 26, row, selected)
		ui.Text(svc.Name).FontSize(m.fs(14)).Color(p.text)
		ui.Row().Grow(1)

		installed := len(m.versions[svc.ID]) > 0
		if svc.Kind == envx.KindServer {
			running := m.status[svc.ID].Running
			sw := m.switchControl(&running, "启动或停止 "+svc.Name).
				Tooltip("启动或停止 " + svc.Name)
			if m.busy[svc.ID] || !installed {
				sw = sw.Disabled(true).Opacity(0.55)
			}
			if installed && !m.busy[svc.ID] && running != m.status[svc.ID].Running {
				m.toggleService(svc.ID, running)
			}
		}
	})
	if row.Clicked() {
		m.openService(svc.ID)
	}
}

func (m *Model) modals() {
	p := m.palette

	if m.conflictOpen {
		ui.Modal(&m.conflictOpen, m.conflictTitle, ui.ModalSpec{Width: 560}, func() {
			ui.Wrap(m.conflictText).FillWidth().FontSize(m.fs(13)).Color(p.text)
		}, func() {
			if m.button("关闭", gfx.Icon{}).Clicked() {
				m.conflictOpen = false
			}
			if m.accentButton("去改端口").Clicked() {
				id := m.conflictID
				m.conflictOpen = false
				m.openServiceTab(id, "config")
			}
		})
	}

	if m.confirm {
		ui.Modal(&m.confirm, "卸载版本", ui.ModalSpec{Width: 420}, func() {
			ui.Text("确定卸载 " + serviceName(m.rmSvc) + " " + m.rmVer + "？").FontSize(m.fs(14))
			ui.Text("安装目录会被删除，数据目录会保留。").FontSize(m.fs(14)).
				Color(p.muted)
		}, func() {
			if m.button("取消", gfx.Icon{}).Clicked() {
				m.confirm = false
			}
			if m.dangerButton("卸载").Clicked() {
				m.removeVersion(m.rmSvc, m.rmVer)
				m.confirm = false
			}
		})
	}

	if m.siteConfirm {
		ui.Modal(&m.siteConfirm, "删除网站", ui.ModalSpec{Width: 420}, func() {
			ui.Text("确定删除网站 " + m.siteOriginal + "？").FontSize(m.fs(14))
			ui.Text("只会删除 Nginx 配置，网站目录里的代码会保留。").FontSize(m.fs(14)).
				Color(p.muted)
		}, func() {
			if m.button("取消", gfx.Icon{}).Clicked() {
				m.siteConfirm = false
			}
			if m.dangerButton("删除").Clicked() {
				if err := m.eng.RemoveSite(m.siteOriginal); err != nil {
					m.toast("删除失败", err.Error(), "error")
				} else {
					m.toast("已删除网站", m.siteOriginal, "")
					m.siteEditing = false
				}
				m.siteConfirm = false
			}
		})
	}
}

func (m *Model) metric(label, value, hint string, color gfx.Color) {
	p := m.palette
	m.card().Grow(1).Height(102).Gap(2).Children(func() {
		ui.Text(label).FontSize(m.fs(12)).Color(p.muted)
		ui.Text(value).FontSize(m.fs(20)).Bold().Color(color).MaxLines(1)
		ui.Text(hint).FontSize(m.fs(12)).Color(p.faint).MaxLines(1)
	})
}

func (m *Model) statusText(id string) {
	label, color := m.serviceStateLabel(id)
	m.pill(label, color)
}

func (m *Model) countLabel(n int, suffix string) {
	ui.Text(strconv.Itoa(n) + " " + suffix).FontSize(m.fs(12)).Color(m.palette.faint)
}

func (m *Model) jobBanner() {
	if !m.job.Active {
		return
	}
	p := m.palette
	ui.Row().FillWidth().Pad(12).Radius(cardRadius).Background(p.soft).Gap(10).
		Items(ui.Center).Children(func() {
		ui.Spinner().Size(14, 14)
		ui.Text(fmt.Sprintf("%s %s · %s", serviceName(m.job.Service), m.job.Version, m.job.Stage)).
			FontSize(m.fs(14)).Grow(1)
		ui.Text(fmt.Sprintf("%.0f%%", m.job.Percent*100)).FontSize(m.fs(14)).
			Color(p.accent)
		if m.quietButton("取消", gfx.Icon{}).Clicked() {
			m.cancelInstall()
		}
	})
}
