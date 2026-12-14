package appui

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"

	"echoserver/internal/appui/icons"
	"echoserver/internal/envx"
)

func (m *Model) servicePage() {
	svc, ok := envx.LookupService(m.svc)
	if !ok {
		m.pageFrame(func() {
			m.pageHead("服务", "未找到这个服务")
		})
		return
	}
	if m.svcTab == "" {
		m.svcTab = "status"
	}

	m.pageFrame(func() {
		p := m.palette
		ui.Row().FillWidth().Gap(12).Items(ui.Center).PadRight(4).Children(func() {
			m.serviceIcon(svc.ID, 36)
			ui.Column().Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row().Gap(8).Items(ui.Center).Children(func() {
					ui.Text(svc.Name).FontSize(m.fs(14)).Bold().Color(p.text)
					m.statusText(svc.ID)
				})
				ui.Text(serviceBlurb(svc.ID)).FontSize(m.fs(12)).Color(p.muted).
					MaxLines(1).Ellipsis()
			})
			if m.iconButton("打开安装目录", icons.FolderOpen).Clicked() {
				m.openInstallDir(svc.ID)
			}
			if svc.Kind == envx.KindServer {
				installed := len(m.versions[svc.ID]) > 0
				on, busy := m.switchState(svc.ID, m.serviceRunning(svc.ID))
				switch {
				case busy:
					m.actionButton("处理中…", gfx.Icon{}, components.ButtonOutline).Disabled(true)
				case on:
					if m.actionButton("停止", icons.CircleStop, components.ButtonOutline).Clicked() {
						m.toggleService(svc.ID, false)
					}
				case !installed:
					m.actionButton("启动", icons.Play, components.ButtonDefault).
						Disabled(true).Opacity(0.55).Tooltip("请先在版本页安装一个版本")
				default:
					if m.actionButton("启动", icons.Play, components.ButtonDefault).Clicked() {
						m.toggleService(svc.ID, true)
					}
				}
			}
		})

		m.jobBanner()

		ui.Row().Grow(1).FillWidth().Gap(18).Items(ui.Stretch).Children(func() {
			m.serviceSidebar()
			ui.Column().Grow(1).FillHeight().MinWidth(0).Children(func() {
				switch m.svcTab {
				case "status":
					m.serviceStatus(svc)
				case "config":
					m.serviceConfig(svc)
				case "logs":
					m.serviceLogs(svc)
				default:
					m.serviceVersions(svc)
				}
			})
		})
	})
}

func serviceBlurb(id string) string {
	switch id {
	case "php":
		return "开源通用脚本语言"
	case "mysql":
		return "开源关系型数据库"
	case "redis":
		return "内存键值数据库"
	case "nginx":
		return "高性能 Web 服务器"
	case "nodejs":
		return "JavaScript 运行时"
	case "go":
		return "开源编程语言"
	case "python":
		return "通用编程语言"
	}
	return "本地开发服务"
}

// serviceSidebar 是服务内页的二级侧边栏。
func (m *Model) serviceSidebar() {
	p := m.palette
	m.card().Width(176).FillHeight().Children(func() {
		items := []struct {
			id    string
			label string
			icon  gfx.Icon
		}{
			{"status", "状态", icons.Gauge},
			{"versions", "版本", icons.Box},
			{"config", "配置", icons.FolderCog},
			{"logs", "日志", icons.Logs},
		}
		for _, item := range items {
			id, label, icon := item.id, item.label, item.icon
			selected := m.svcTab == id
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
				m.svcTab = id
				if id == "logs" && m.svc == "mysql" && m.logKind == "慢查询日志" {
					m.loadSlowLog()
				}
			}
		}
	})
}

func (m *Model) serviceVersions(svc envx.Service) {
	installed := m.eng.InstalledVersions(svc.ID)
	active := m.eng.Active(svc.ID)
	releases := m.eng.Releases(svc.ID)
	installedSet := map[string]bool{}
	for _, v := range installed {
		installedSet[v] = true
	}

	ui.Row().Grow(1).FillWidth().Gap(18).Items(ui.Stretch).Children(func() {
		m.card().Basis(0).Grow(1).FillHeight().Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Children(func() {
				ui.Text("已安装版本").FontSize(m.fs(14)).Bold().Grow(1)
			})
			if len(installed) == 0 {
				m.emptyState(icons.Box, "还没有安装版本", "从右侧可安装版本里选择一个")
			} else {
				ui.Scroll().Grow(1).FillWidth().AlwaysScrollbars().Children(func() {
					ui.Column().FillWidth().PadRight(12).Gap(6).Children(func() {
						for i, v := range installed {
							version := v
							ui.KeyInt(i)
							row := ui.Row().FillWidth().Height(48).Radius(controlRadius).
								Background(m.palette.soft)
							if version == active {
								selectedBg := m.palette.card
								ring := m.palette.selected
								if m.dark {
									selectedBg = m.palette.selected
									ring = m.palette.line
								}
								row = row.Background(selectedBg).Draw(func(d *ui.DrawContext) {
									r := d.Rect
									r.X, r.Y = r.X+0.5, r.Y+0.5
									r.Width, r.Height = r.Width-1, r.Height-1
									d.Canvas.RoundedBorder(r, controlRadius, 1, ring, gfx.Color{})
								})
							}
							row.Children(func() {
								ui.Row().Grow(1).FillHeight().PadX(14).Gap(10).Items(ui.Center).Children(func() {
									ui.Row().Grow(1).MinWidth(0).Gap(8).Items(ui.Center).Children(func() {
										ui.Text(version).FontSize(m.fs(14)).Bold()
										if version == active {
											ui.Row().Gap(5).Items(ui.Center).Children(func() {
												ui.Column().Size(5, 5).Radius(2.5).
													Background(m.palette.success)
												ui.Text("当前").FontSize(m.fs(12)).
													Color(m.palette.success).Bold()
											})
										}
									})
									if version != active {
										if m.actionButton("设为当前", gfx.Icon{}, components.ButtonOutline).
											Width(72).TextCenter().Clicked() {
											m.switchVersion(svc.ID, version)
										}
									}
									if handPointer(ui.Button("卸载").Variant(components.ButtonGhost).
										Destructive().Height(26).Width(60).Radius(controlRadius).FontSize(m.fs(13)).
										TextCenter(), "卸载").Clicked() {
										m.rmSvc, m.rmVer, m.confirm = svc.ID, version, true
									}
								})
							})
						}
					})
				})
			}
			ui.Row().Gap(8).Children(func() {
				if m.button("打开安装目录", icons.FolderOpen).Clicked() {
					m.openInstallDir(svc.ID)
				}
			})
		})

		m.card().Basis(0).Grow(1).FillHeight().Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Children(func() {
				ui.Text("可安装版本").FontSize(m.fs(14)).Bold().Grow(1)
				state := m.fetchState[svc.ID]
				switch state {
				case "fetching":
					ui.Row().Gap(6).Items(ui.Center).Children(func() {
						ui.Spinner().Size(12, 12)
						ui.Text("获取中…").FontSize(m.fs(12)).Color(m.palette.muted)
					})
				default:
					if handPointer(ui.Button("刷新").Variant(components.ButtonGhost).Height(26).
						PadX(8), "刷新").Clicked() {
						m.fetchService(svc.ID)
					}
				}
			})
			ui.Row().FillWidth().PadRight(12).Children(func() {
				ui.TextField(&m.versionSearch, "搜索版本", "输入版本号筛选").FillWidth().
					Height(34).Background(m.palette.soft).Border(0, gfx.Color{})
			})

			query := strings.ToLower(strings.TrimSpace(m.versionSearch))
			totalMatched := 0
			for _, rel := range releases {
				if query != "" && !strings.Contains(strings.ToLower(rel.Version), query) {
					continue
				}
				totalMatched++
			}

			ui.Scroll().Grow(1).FillWidth().AlwaysScrollbars().Children(func() {
				ui.Column().FillWidth().PadRight(12).Gap(6).Children(func() {
					if len(releases) == 0 {
						if m.fetchState[svc.ID] == "error" {
							ui.Text("版本获取失败，请检查网络后点「刷新」").FontSize(m.fs(14)).
								Color(m.palette.danger)
						} else {
							ui.Text("正在从官方源获取版本清单…").FontSize(m.fs(14)).
								Color(m.palette.muted)
						}
						return
					}
					if totalMatched == 0 {
						ui.Text("没有匹配的版本").FontSize(m.fs(14)).Color(m.palette.muted)
						return
					}
					n := 0
					for _, rel := range releases {
						if query != "" && !strings.Contains(strings.ToLower(rel.Version), query) {
							continue
						}
						if n >= 30 {
							break
						}
						idx := n
						n++
						r := rel
						ui.KeyInt(idx)
						installed := installedSet[r.Version]
						installing := m.job.Active && m.job.Service == svc.ID && m.job.Version == r.Version
						rowBackground := m.palette.soft
						if installed {
							rowBackground = m.palette.selected
						}
						ui.Row().FillWidth().Height(46).PadX(10).Radius(controlRadius).Gap(8).
							Items(ui.Center).Background(rowBackground).Children(func() {
							stability := envx.Stability(svc.ID, r.Version)
							ui.Column().Grow(1).MinWidth(0).Gap(1).Children(func() {
								ui.Text(r.Version).FontSize(m.fs(14)).Bold()
								meta := r.Arch()
								if stability != "" {
									if meta != "" {
										meta += " · " + stability
									} else {
										meta = stability
									}
								}
								if meta != "" {
									ui.Text(meta).FontSize(m.fs(12)).Color(m.palette.faint)
								}
							})
							switch {
							case installing:
								ui.Row().Height(26).Gap(6).PadX(8).Items(ui.Center).Children(func() {
									ui.Spinner().Size(12, 12)
									ui.Text("安装中").FontSize(m.fs(12)).Color(m.palette.muted)
								})
							case installed:
								m.versionPill("已安装", m.palette.muted)
							default:
								if m.accentButton("安装").Clicked() {
									m.install(svc.ID, r.Version, r.URL)
								}
							}
						})
					}
					if totalMatched > 30 {
						ui.Text("共 " + strconv.Itoa(totalMatched) + " 个版本，已显示前 30 个，可输入版本号筛选").
							FontSize(m.fs(12)).Color(m.palette.faint)
					}
				})
			})
		})
	})
}

func (m *Model) versionPill(text string, color gfx.Color) ui.Box {
	bg := color
	bg.Alpha = 0.12
	return ui.Row().Width(60).Height(26).Radius(controlRadius).Background(bg).
		Items(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(text).FontSize(m.fs(13)).Color(color)
	})
}

func (m *Model) loadSlowLog() {
	m.slowLogLoaded = true
	path := m.eng.L.LogFile("mysql-slow")
	lines, err := readTailLines(path, 256<<10, 800)
	if err != nil && !os.IsNotExist(err) {
		m.slowLogLines = []string{"读取慢查询日志失败：" + err.Error()}
		return
	}
	m.slowLogLines = lines
}

func (m *Model) serviceLogs(svc envx.Service) {
	p := m.palette
	slow := svc.ID == "mysql" && m.logKind == "慢查询日志"
	path := m.eng.L.LogFile(svc.ID)
	lines := m.eng.Logs.Snapshot(svc.ID)
	if slow {
		path = m.eng.L.LogFile("mysql-slow")
		if !m.slowLogLoaded {
			m.loadSlowLog()
		}
		lines = m.slowLogLines
	}
	m.card().FillHeight().Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
			if svc.ID == "mysql" {
				before := m.logKind
				ui.Select(&m.logKind, []string{"运行日志", "慢查询日志"}, nil).Width(132)
				if m.logKind != before && m.logKind == "慢查询日志" {
					m.loadSlowLog()
				}
			}
			ui.Text(filepath.Base(path)).FontSize(m.fs(12)).Color(p.faint).Grow(1)
			if slow {
				if m.quietButton("刷新", icons.RefreshCw).Clicked() {
					m.loadSlowLog()
				}
			} else if m.quietButton("清空", gfx.Icon{}).Clicked() {
				m.eng.Logs.Clear(svc.ID)
			}
			if m.button("打开日志目录", icons.FolderOpen).Clicked() {
				m.openFolder(m.eng.L.LogDir())
			}
		})
		m.hairline()
		if len(lines) == 0 {
			if slow {
				m.emptyState(icons.Logs, "暂无慢查询日志", "执行超过 2 秒的 SQL 后会写入 logs\\mysql-slow.log")
				return
			}
			m.emptyState(icons.Logs, "暂无日志", "启动服务后，标准输出与错误输出会显示在这里")
			return
		}
		ui.Scroll().FillWidth().Grow(1).Follow(true).Children(func() {
			ui.Column().FillWidth().Gap(1).Children(func() {
				for _, line := range lines {
					ui.Wrap(line).FillWidth().FontSize(m.fs(12)).Color(logColor(line, p))
				}
			})
		})
	})
}

func (m *Model) serviceConfig(svc envx.Service) {
	p := m.palette
	ui.Scroll().Grow(1).FillWidth().Children(func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			if svc.Kind == envx.KindServer {
				m.card().Children(func() {
					m.cardTitle("监听端口", "改动会同步到已安装版本的配置；正在运行的服务需要重启")
					ui.Row().FillWidth().Items(ui.Center).Gap(10).Children(func() {
						ui.TextField(&m.svcPort, "端口", "8080").Width(120)
						ui.Text("当前 " + strconv.Itoa(m.eng.Port(svc.ID))).FontSize(m.fs(12)).
							Color(p.faint).Grow(1)
						if m.accentButton("保存").Clicked() {
							m.saveServicePort(svc.ID)
						}
					})
				})
				m.accessCard(svc)
			}

			if svc.Kind == envx.KindServer {
				m.serviceOptimizeCards(svc)
			} else {
				m.runtimeQuickCard(svc)
			}

			m.card().Children(func() {
				m.cardTitle("写入用户环境变量", "勾选后，该服务当前版本的目录会加入当前用户的环境变量")
				ui.Row().FillWidth().Items(ui.Center).Gap(12).Children(func() {
					ui.Column().Grow(1).Gap(2).Children(func() {
						ui.Text("命令行可直接调用").FontSize(m.fs(14))
						ui.Text("新开终端后可直接执行 php / mysql / go / python；不勾选则不影响系统环境").
							FontSize(m.fs(12)).Color(p.faint)
					})
					on := m.eng.PathOn(svc.ID)
					before := on
					m.switchControl(&on, "写入 PATH")
					if on != before {
						m.toggleServicePath(svc.ID, on)
					}
				})
			})

			m.card().Children(func() {
				m.cardTitle("目录", "路径会随当前版本变化，可直接打开")
				version := m.eng.Active(svc.ID)
				installPath := m.eng.L.CurrentLink(svc.ID)
				if version != "" {
					installPath = m.eng.L.InstallDir(svc.ID, version)
				}
				m.pathRow("安装目录", installPath, func() {
					m.openFolder(installPath)
				})
				if svc.Kind == envx.KindServer {
					m.pathRow("数据目录", m.eng.L.DataDir(svc.ID), func() {
						m.openFolder(m.eng.L.DataDir(svc.ID))
					})
				}
				m.pathRow("日志目录", m.eng.L.LogDir(), func() {
					m.openFolder(m.eng.L.LogDir())
				})
			})
		})
	})
}

func (m *Model) pathRow(label, path string, open func()) {
	p := m.palette
	ui.Row().FillWidth().Height(32).PadX(8).Gap(8).Radius(controlRadius).
		Items(ui.Center).Hover(ui.Look{}.Background(p.soft)).Children(func() {
		ui.Text(label).FontSize(m.fs(12)).Color(p.muted).Width(68)
		ui.Text(path).FontSize(m.fs(12)).Color(p.faint).Grow(1).MaxLines(1).Ellipsis()
		if m.iconButton("打开"+label, icons.FolderOpen).Clicked() {
			open()
		}
	})
}

func (m *Model) accessCard(svc envx.Service) {
	if svc.ID != "mysql" && svc.ID != "redis" {
		return
	}
	p := m.palette
	port := strconv.Itoa(m.eng.Port(svc.ID))
	m.card().Children(func() {
		m.cardTitle("默认连接信息", "默认只监听本机；装好并启动后即可直接连接")
		ui.Row().FillWidth().Gap(32).Items(ui.Start).Children(func() {
			item := func(label, value string) {
				ui.Column().Gap(2).Children(func() {
					ui.Text(label).FontSize(m.fs(12)).Color(p.faint)
					ui.Text(value).FontSize(m.fs(14)).Color(p.text)
				})
			}
			item("地址", "127.0.0.1:"+port)
			if svc.ID == "mysql" {
				item("账号", "root")
				item("密码", "空（直接回车）")
				return
			}
			item("密码", "无")
			item("说明", "只监听本机")
		})
	})
}

func (m *Model) saveServicePort(id string) {
	port, err := strconv.Atoi(strings.TrimSpace(m.svcPort))
	if err != nil || port < 1 || port > 65535 {
		m.notify("端口必须是 1-65535 之间的整数", false)
		return
	}
	for _, svc := range envx.Services() {
		if svc.ID != id && m.eng.Port(svc.ID) == port {
			m.notify("端口已被 "+svc.Name+" 占用", false)
			return
		}
	}
	if err := m.eng.SetPort(id, port); err != nil {
		m.notify("保存失败："+err.Error(), false)
		return
	}
	m.svcPort = strconv.Itoa(port)
	m.notify("端口已保存，重启服务后生效", true)
}

func (m *Model) toggleServicePath(id string, on bool) {
	if err := m.eng.SetPathOn(id, on); err != nil {
		m.notify("更新 PATH 失败："+err.Error(), false)
		return
	}
	if on {
		m.notify("已写入用户环境变量，新开的终端生效", true)
	} else {
		m.notify("已从用户环境变量移除", true)
	}
}

func logColor(line string, p palette) gfx.Color {
	low := strings.ToLower(line)
	switch {
	case strings.Contains(low, "error"), strings.Contains(low, "failed"), strings.Contains(low, "fatal"):
		return p.danger
	case strings.Contains(low, "warn"):
		return p.warning
	case strings.Contains(low, "ready"), strings.Contains(low, "started"), strings.Contains(low, "success"):
		return p.success
	}
	return p.muted
}

// readTailLines 只读日志末尾一段，避免慢查询日志很大时整文件载入。
func readTailLines(path string, maxBytes int64, maxLines int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	start := info.Size() - maxBytes
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return nil, err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if start > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines, nil
}
