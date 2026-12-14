package appui

import (
	"fmt"
	"strconv"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/chart"

	"echoserver/internal/appui/icons"
	"echoserver/internal/envx"
)

var (
	memoryColor = gfx.RGB24(0x2f9e6e)
	cpuColor    = gfx.RGB24(0x0b7fa8)
)

func (m *Model) dashboardPage() {
	services := dashboardServices()
	running, servers := 0, 0
	var cpu, mem float32
	for _, svc := range services {
		if svc.Kind == envx.KindServer {
			servers++
			if m.status[svc.ID].Running {
				running++
			}
		}
		cpu += m.cpu[svc.ID]
		mem += m.mem[svc.ID]
	}

	m.pageScroll(func() {
		m.pageHead("概览", "本地开发环境状态与服务")
		ui.Row().FillWidth().Gap(12).Children(func() {
			m.metric("运行中", strconv.Itoa(running)+" / "+strconv.Itoa(servers),
				"常驻服务进程", m.palette.success)
			m.metric("网站", strconv.Itoa(len(m.eng.Sites())), nginxHint(m), m.palette.accent)
			m.metric("CPU", fmt.Sprintf("%.1f%%", cpu), "全部服务合计", cpuColor)
			m.metric("内存", fmt.Sprintf("%.0f MB", mem), "全部服务合计", memoryColor)
		})

		ui.Row().FillWidth().Items(ui.Center).Children(func() {
			ui.Text("服务").FontSize(m.fs(14)).Bold().Grow(1)
			ui.Text(strconv.Itoa(len(services)) + " 个").FontSize(m.fs(12)).
				Color(m.palette.faint)
		})
		ui.Grid(280).Gap(12).Children(func() {
			for _, svc := range services {
				m.serviceCard(svc)
			}
		})
	})
}

// dashboardServices 保持与侧栏一致的服务顺序。
func dashboardServices() []envx.Service {
	order := []string{"nginx", "mysql", "redis", "php", "nodejs", "go", "python"}
	out := make([]envx.Service, 0, len(order))
	for _, id := range order {
		if svc, ok := envx.LookupService(id); ok {
			out = append(out, svc)
		}
	}
	return out
}

func nginxHint(m *Model) string {
	if m.status["nginx"].Running {
		return "Nginx 运行中"
	}
	return "Nginx 未运行"
}

func (m *Model) serviceCard(svc envx.Service) {
	p := m.palette
	st := m.status[svc.ID]
	active := m.eng.Active(svc.ID)
	installed := active != ""
	if !installed {
		active = "未安装"
	}
	stateColor := p.faint
	if st.Running || (svc.Kind == envx.KindRuntime && installed) {
		stateColor = p.success
	}

	card := m.card().Gap(10).
		HitWith(ui.ID(), svc.Name, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
		Transition().
		Hover(ui.Look{}.Background(p.hover)).
		Pressed(ui.Look{}.Background(p.line))
	card.Children(func() {
		ui.Row().FillWidth().Gap(9).Items(ui.Center).Children(func() {
			m.serviceIconIn(svc.ID, 32, card, false)
			ui.Column().Grow(1).Gap(0).Children(func() {
				ui.Text(svc.Name).FontSize(m.fs(14)).Bold().Color(p.text)
				ui.Text(serviceKind(svc)).FontSize(m.fs(12)).Color(p.faint).MaxLines(1)
			})
			if svc.Kind == envx.KindServer {
				running := st.Running
				sw := m.switchControl(&running, "启动或停止 "+svc.Name).
					Tooltip("启动或停止 " + svc.Name)
				if m.busy[svc.ID] || !installed {
					sw = sw.Disabled(true).Opacity(0.55)
				}
				if installed && !m.busy[svc.ID] && running != st.Running {
					m.toggleService(svc.ID, running)
				}
			}
		})

		ui.Row().FillWidth().Gap(7).Items(ui.Center).Children(func() {
			m.statusDot(stateColor, 6)
			m.pill(active, p.muted)
			if svc.Kind == envx.KindServer {
				m.pill(strconv.Itoa(m.eng.Port(svc.ID)), p.muted)
			} else if installed && m.eng.PathOn(svc.ID) {
				m.pill("PATH", p.success)
			}
			ui.Row().Grow(1)
		})

		switch {
		case svc.Kind == envx.KindRuntime:
			title, hint := "命令行工具", "点击安装并管理本地版本"
			if installed {
				title = "已就绪"
				if m.eng.PathOn(svc.ID) {
					hint = "已写入用户 PATH，可在终端直接调用"
				} else {
					hint = "按需调用 · 可在配置中写入 PATH"
				}
			}
			ui.Column().FillWidth().Height(98).Radius(controlRadius).Background(p.bg).
				Items(ui.Center).Justify(ui.Center).Gap(2).Children(func() {
				ui.Text(title).FontSize(m.fs(12)).Color(p.muted)
				ui.Text(hint).FontSize(m.fs(11)).Color(p.faint)
			})
		case !st.Running:
			ui.Column().FillWidth().Height(98).Radius(controlRadius).Background(p.bg).
				Items(ui.Center).Justify(ui.Center).Gap(2).Children(func() {
				ui.Text("未运行").FontSize(m.fs(12)).Color(p.muted)
				ui.Text("启动服务后显示资源趋势").FontSize(m.fs(11)).Color(p.faint)
			})
		default:
			ui.Row().FillWidth().Gap(8).Children(func() {
				m.metricSpark("CPU", icons.Cpu, fmt.Sprintf("%.0f%%", m.cpu[svc.ID]), cpuColor,
					m.serviceMetricChart(svc.ID, "cpu", cpuColor, m.cpuHist[svc.ID], 100))
				m.metricSpark("内存", icons.MemoryStick, fmt.Sprintf("%.0f MB", m.mem[svc.ID]), memoryColor,
					m.serviceMetricChart(svc.ID, "mem", memoryColor, m.memHist[svc.ID], 128))
			})
		}
	})
	if card.Clicked() {
		m.openService(svc.ID)
	}
}

func serviceKind(svc envx.Service) string {
	switch svc.ID {
	case "nginx":
		return "Web 服务器"
	case "mysql":
		return "数据库"
	case "redis":
		return "缓存与消息队列"
	case "php", "nodejs", "go", "python":
		return "语言与运行时"
	}
	if svc.Kind == envx.KindServer {
		return "服务"
	}
	return "工具"
}

func (m *Model) metricSpark(label string, icon gfx.Icon, value string, color gfx.Color, view *chart.AreaChartView) {
	p := m.palette
	ui.Column().Basis(0).Grow(1).MinWidth(0).Height(98).Gap(1).Pad(10).Radius(8).
		Background(p.bg).Children(func() {
		ui.Row().Gap(4).Items(ui.Center).Children(func() {
			ui.Icon(icon).Size(12, 12).Color(color)
			ui.Text(label).FontSize(m.fs(11)).Color(p.muted)
		})
		ui.Text(value).FontSize(m.fs(19)).Bold().Color(color).MaxLines(1)
		chart.View(label+" 趋势", view).FillWidth().Height(34)
	})
}

func (m *Model) serviceMetricChart(id, key string, color gfx.Color, values []float32, fullScale float32) *chart.AreaChartView {
	cacheKey := id + ":" + key
	view := m.svcCharts[cacheKey]
	if view == nil {
		view = &chart.AreaChartView{}
		m.svcCharts[cacheKey] = view
	}
	points := normalizeSeries(smoothSeries(values, 5), fullScale)
	xs := make([]float32, len(points))
	for i := range xs {
		xs[i] = float32(i)
	}
	opacity := float32(0.20)
	if m.dark {
		opacity = 0.14
	}
	view.Chart = components.AreaChart{
		Series: []components.ChartSeries{{
			Key:   key,
			Label: key,
			Color: color,
			AreaStyle: &components.ChartAreaStyle{
				Opacity: opacity,
			},
		}},
		X:           xs,
		Values:      [][]float32{points},
		Curve:       components.ChartCurveMonotone,
		Fill:        components.ChartFillGradient,
		StrokeWidth: 1.6,
		XAxis:       components.ChartAxis{Hidden: true},
		YAxis:       components.ChartAxis{Hidden: true, Fixed: true, Min: 0, Max: 100},
		Grid:        components.ChartGridNone,
		Legend:      components.ChartLegendNone,
		HideTooltip: true,
		Version:     m.tick,
		Label:       serviceName(id) + " " + key + " 趋势",
	}
	return view
}

func normalizeSeries(values []float32, fullScale float32) []float32 {
	if len(values) == 0 {
		return []float32{0}
	}
	max := fullScale
	for _, v := range values {
		if v > max {
			max = v
		}
	}
	if max < 1 {
		max = 1
	}
	out := make([]float32, len(values))
	for i, v := range values {
		out[i] = clampPercent(v / max * 100)
	}
	return out
}

func smoothSeries(values []float32, window int) []float32 {
	if window < 2 || len(values) < 3 {
		return values
	}
	half := window / 2
	out := make([]float32, len(values))
	for i := range values {
		var sum float32
		var n int
		for j := i - half; j <= i+half; j++ {
			if j >= 0 && j < len(values) {
				sum += values[j]
				n++
			}
		}
		out[i] = sum / float32(n)
	}
	return out
}

func clampPercent(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
