package appui

import (
	"github.com/vivaui/viva/ui"

	"echoserver/internal/appui/icons"
	"echoserver/internal/envx"
)

func (m *Model) hostsPage() {
	if !m.hostsLoaded {
		m.loadHosts()
	}
	p := m.palette
	m.pageFrame(func() {
		m.pageHead("HOSTS", "把本地域名指向 127.0.0.1，保存后立即生效")
		m.card().Grow(1).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(10).Children(func() {
				ui.Icon(icons.Network).Size(16, 16).Color(p.muted)
				ui.Text("系统 hosts").FontSize(m.fs(14)).Bold()
				ui.Text(envx.HostsPath()).FontSize(m.fs(12)).Color(p.faint).
					Grow(1).MaxLines(1)
				if m.quietButton("打开目录", icons.FolderOpen).Clicked() {
					m.openFolder(hostsDir())
				}
				if m.quietButton("重新载入", icons.RefreshCw).Clicked() {
					m.loadHosts()
				}
				if m.accentButton("保存").Clicked() {
					m.saveHosts()
				}
			})
			ui.Text("每行一条：IP 域名，例如 127.0.0.1 blog.local；# 开头为注释。Windows 保存需要管理员权限，保存时会自动请求提权。").
				FontSize(m.fs(12)).Color(p.faint)
			m.hairline()
			if m.hostsErr != "" {
				ui.Text(m.hostsErr).FontSize(m.fs(14)).Color(p.danger)
			}
			ui.TextArea(&m.hostsText, "hosts 内容", "在此编辑 hosts 文件").
				FillWidth().Grow(1).MinHeight(200).FontSize(m.fs(14))
		})
	})
}
