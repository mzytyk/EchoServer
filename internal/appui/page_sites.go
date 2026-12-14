package appui

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"echoserver/internal/appui/icons"
	"echoserver/internal/envx"
)

func (m *Model) sitesPage() {
	sites := m.eng.Sites()
	m.pageFrame(func() {
		m.pageHead("网站", "一个域名对应一个 Nginx server 块，配置写入 server/nginx")
		ui.Row().Grow(1).FillWidth().Gap(18).Items(ui.Stretch).Children(func() {
			m.card().Width(330).FillHeight().Children(func() {
				ui.Row().FillWidth().Items(ui.Center).Children(func() {
					ui.Text("网站列表").FontSize(m.fs(14)).Bold().Grow(1)
					m.countLabel(len(sites), "个")
					if m.iconButton("新建网站", icons.Plus).Clicked() {
						m.newSite()
					}
				})
				if len(sites) == 0 {
					m.emptyState(icons.Globe, "还没有网站", "点右上角加号添加本地域名")
					return
				}
				ui.Scroll().Grow(1).FillWidth().Scrollbars().Children(func() {
					ui.Column().FillWidth().Gap(4).Children(func() {
						for i, s := range sites {
							site := s
							ui.KeyInt(i)
							selected := m.siteEditing && strings.EqualFold(m.siteOriginal, site.Domain)
							b := ui.Button(site.Name).Variant(components.ButtonGhost).
								FillWidth().Height(54).PadX(8).Radius(controlRadius).Justify(ui.Start).Clip()
							if selected {
								b = b.Background(m.palette.soft)
							}
							b.Children(func() {
								ui.Row().FillWidth().Gap(10).Items(ui.Center).Children(func() {
									m.iconTile(icons.Globe, 28)
									ui.Column().Grow(1).MinWidth(0).Gap(1).Children(func() {
										ui.Text(site.Name).FontSize(m.fs(14)).Bold().
											MaxLines(1).Ellipsis()
										ui.Text(site.Domain + " : " + strconv.Itoa(site.Port)).
											FontSize(m.fs(12)).Color(m.palette.faint).MaxLines(1).Ellipsis()
									})
								})
							})
							b = handPointer(b, site.Name)
							if b.Clicked() {
								m.editSite(site)
							}
						}
					})
				})
			})

			ui.Column().Grow(1).FillHeight().Children(func() {
				if !m.siteEditing {
					m.card().FillHeight().Children(func() {
						m.emptyState(icons.Globe, "选择一个网站进行配置", "也可以新建一个本地域名")
					})
					return
				}
				m.siteForm()
			})
		})
	})
}

func (m *Model) siteForm() {
	p := m.palette
	m.card().FillHeight().Children(func() {
		m.cardTitle("网站配置", "自定义域名需在 HOST 里指向 127.0.0.1；多个不同域名可共用 80 端口")
		m.hairline()

		ui.Scroll().Grow(1).FillWidth().Scrollbars().Children(func() {
			ui.Column().FillWidth().Gap(10).Children(func() {
				m.field("网站名称", func() {
					ui.TextField(&m.siteName, "网站名称", "例如 本地博客").FillWidth()
				})
				if m.compact() {
					m.field("域名", func() {
						ui.TextField(&m.siteDomain, "域名", "例如 blog.local").FillWidth()
					})
					m.field("PHP 版本", func() { m.phpSelect() })
				} else {
					ui.Row().FillWidth().Gap(16).Children(func() {
						ui.Column().Grow(1).Children(func() {
							m.field("域名", func() {
								ui.TextField(&m.siteDomain, "域名", "例如 blog.local").FillWidth()
							})
						})
						ui.Column().Width(180).Children(func() {
							m.field("PHP 版本", func() { m.phpSelect() })
						})
					})
				}
				if m.compact() {
					m.field("端口", func() {
						ui.TextField(&m.sitePort, "端口", "80").FillWidth()
					})
					m.field("网站目录", func() { m.siteDirField() })
				} else {
					ui.Row().FillWidth().Gap(16).Children(func() {
						ui.Column().Width(150).Children(func() {
							m.field("端口", func() {
								ui.TextField(&m.sitePort, "端口", "80").FillWidth()
							})
						})
						ui.Column().Grow(1).Children(func() {
							m.field("网站目录", func() { m.siteDirField() })
						})
					})
				}
				m.field("运行目录（相对网站目录）", func() {
					ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
						ui.TextField(&m.siteRunDir, "运行目录", "public").Grow(1)
						if m.iconButton("打开运行目录", icons.FolderOpen).Clicked() {
							m.openFolder(m.siteDocRoot())
						}
					})
				})
				m.field("Rewrite 规则（写入 server 块）", func() {
					ui.TextArea(&m.siteRewrite, "Rewrite 规则", "例如 ThinkPHP 的伪静态规则").
						FillWidth().Height(100).FontSize(m.fs(14))
				})
				if m.siteErr != "" {
					ui.Text(m.siteErr).FontSize(m.fs(14)).Color(p.danger)
				}
			})
		})

		m.hairline()
		ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.Flow().Grow(1).Gap(8).Children(func() {
				if m.siteOriginal != "" {
					if m.quietButton("打开网站", icons.ExternalLink).Clicked() {
						m.openURL(siteURL(m.siteDomain, m.sitePort))
					}
					if m.quietButton("配置目录", icons.FileCode).Clicked() {
						m.openFolder(m.eng.L.VhostDir())
					}
					if m.dangerButton("删除").Clicked() {
						m.siteConfirm = true
					}
				}
			})
			if m.button("取消", gfx.Icon{}).Clicked() {
				m.siteEditing = false
				m.siteErr = ""
			}
			if m.accentButton("保存").Clicked() {
				m.saveSite()
			}
		})
	})
}

func siteURL(domain, port string) string {
	domain = strings.TrimSpace(domain)
	port = strings.TrimSpace(port)
	if port == "" || port == "80" {
		return "http://" + domain
	}
	return "http://" + domain + ":" + port
}

func (m *Model) siteDirField() {
	ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
		ui.TextField(&m.siteWebsite, "网站目录", "例如 D:\\projects").Grow(1)
		if m.iconButton("打开网站目录", icons.FolderOpen).Clicked() {
			m.openFolder(m.siteWebsitePath())
		}
	})
}

func (m *Model) phpSelect() {
	opts := []string{""}
	opts = append(opts, m.eng.InstalledVersions("php")...)
	if !containsFold(opts, m.sitePHP) {
		opts = append(opts, m.sitePHP)
	}
	label := func(v string) string {
		if v == "" {
			if cur := m.eng.Active("php"); cur != "" {
				return "跟随当前（" + cur + "）"
			}
			return "跟随当前"
		}
		return "PHP " + v
	}
	ui.Select(&m.sitePHP, opts, label).FillWidth()
}

func (m *Model) siteWebsitePath() string {
	if dir := strings.TrimSpace(m.siteWebsite); dir != "" {
		return dir
	}
	return m.eng.L.WebDir()
}

func (m *Model) siteDocRoot() string {
	if strings.TrimSpace(m.siteWebsite) == "" {
		return m.eng.L.WebDir()
	}
	return envx.Site{WebsiteDir: m.siteWebsite, RunDir: m.siteRunDir, Root: m.siteWebsite}.DocRoot()
}

func (m *Model) newSite() {
	m.siteEditing = true
	m.siteOriginal = ""
	m.siteName = ""
	m.siteDomain = ""
	m.siteWebsite = ""
	m.siteRunDir = "public"
	m.siteRewrite = ""
	m.sitePort = strconv.Itoa(m.eng.Port("nginx"))
	m.sitePHP = ""
	m.siteErr = ""
}

func (m *Model) editSite(s envx.Site) {
	m.siteEditing = true
	m.siteOriginal = s.Domain
	m.siteName = s.Name
	m.siteDomain = s.Domain
	m.siteWebsite = s.WebsiteDir
	if m.siteWebsite == "" {
		m.siteWebsite = s.Root
	}
	m.siteRunDir = s.RunDir
	if m.siteRunDir == "" {
		m.siteRunDir = "."
	}
	m.siteRewrite = s.Rewrite
	m.sitePort = strconv.Itoa(s.Port)
	m.sitePHP = s.PHP
	m.siteErr = ""
}

func (m *Model) saveSite() {
	port, err := strconv.Atoi(strings.TrimSpace(m.sitePort))
	if err != nil {
		m.siteErr = "端口必须是数字"
		return
	}
	s := envx.Site{
		Name:       m.siteName,
		Domain:     m.siteDomain,
		WebsiteDir: m.siteWebsite,
		RunDir:     m.siteRunDir,
		Rewrite:    m.siteRewrite,
		Port:       port,
		PHP:        m.sitePHP,
	}
	if err := m.eng.SaveSite(m.siteOriginal, s); err != nil {
		m.siteErr = err.Error()
		return
	}
	m.siteErr = ""
	m.siteOriginal = strings.ToLower(strings.TrimSpace(s.Domain))
	m.siteDomain = m.siteOriginal
	m.siteEditing = false
	m.toast("网站已保存", m.siteOriginal+" · 重启 Nginx 后生效", "")
}

func containsFold(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}
