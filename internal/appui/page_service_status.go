package appui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"

	"echoserver/internal/envx"
)

type statusStat struct {
	label string
	value string
	hint  string
}

type statusRow struct {
	label string
	value string
	note  string
}

// serviceStatus 汇总进程、端口、资源和目录信息。
func (m *Model) serviceStatus(svc envx.Service) {
	st := m.status[svc.ID]
	active := m.eng.Active(svc.ID)

	ui.Scroll().Grow(1).FillWidth().Children(func() {
		ui.Column().FillWidth().Gap(12).Children(func() {
			m.card().Children(func() {
				m.cardTitle("运行概览", "进程、端口与资源占用 · 每 2 秒刷新")
				m.hairline()
				m.statusStats(svc, st, active)
			})

			m.card().Children(func() {
				m.cardTitle("运行信息", "端口监听状态来自本机探测")
				m.statusTable(m.statusRows(svc, st, active))
			})
		})
	})
}

func (m *Model) statusStats(svc envx.Service, st envx.Status, active string) {
	stats := []statusStat{}
	if svc.Kind == envx.KindRuntime {
		commandState, commandHint := runtimeCommandState(active)
		stats = append(stats,
			statusStat{"当前版本", emptyDash(active), "已安装版本"},
			statusStat{"版本数量", strconv.Itoa(len(m.versions[svc.ID])), "本地版本"},
			statusStat{"命令状态", commandState, commandHint},
			statusStat{"资源占用", "-", "不常驻进程"},
		)
	} else {
		stats = append(stats,
			statusStat{"启动时间", statusSince(st), "最近一次启动"},
			statusStat{"运行时长", statusUptime(st), "进程持续运行"},
			statusStat{"PID", statusPID(st), "进程号"},
			statusStat{"端口", strconv.Itoa(st.Port), statusListen(st)},
			statusStat{"CPU", fmt.Sprintf("%.1f%%", m.cpu[svc.ID]), "单核占比"},
			statusStat{"内存", fmt.Sprintf("%.0f MB", m.mem[svc.ID]), "工作集"},
		)
	}
	m.statGrid(stats)
}

// runtimeCommandState 返回命令状态与对应说明。
func runtimeCommandState(active string) (string, string) {
	if active == "" {
		return "-", "尚未安装"
	}
	return "可使用", "PATH / 安装目录"
}

func emptyDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}

func statusSince(st envx.Status) string {
	if !st.Running || st.Since.IsZero() {
		return "-"
	}
	return st.Since.Local().Format("01-02 15:04:05")
}

func statusUptime(st envx.Status) string {
	if !st.Running || st.Since.IsZero() {
		return "-"
	}
	return formatUptime(time.Since(st.Since))
}

func formatUptime(d time.Duration) string {
	if d < 0 {
		return "-"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60
	if days > 0 {
		return fmt.Sprintf("%d 天 %d 小时", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%d 小时 %d 分", hours, minutes)
	}
	if minutes > 0 {
		return fmt.Sprintf("%d 分 %d 秒", minutes, seconds)
	}
	return fmt.Sprintf("%d 秒", seconds)
}

func statusPID(st envx.Status) string {
	if !st.Running || st.PID == 0 {
		return "-"
	}
	return strconv.Itoa(st.PID)
}

func statusListen(st envx.Status) string {
	if !st.Running {
		return "未运行"
	}
	if st.Listening {
		return "正在监听"
	}
	return "尚未监听"
}

func (m *Model) statGrid(stats []statusStat) {
	p := m.palette
	cols := 4
	if m.compact() {
		cols = 2
	}
	for i := 0; i < len(stats); i += cols {
		start := i
		ui.Row().FillWidth().Gap(8).Children(func() {
			for j := start; j < start+cols; j++ {
				if j >= len(stats) {
					ui.Column().Basis(0).Grow(1)
					continue
				}
				item := stats[j]
				ui.Column().Basis(0).Grow(1).MinWidth(0).MinHeight(62).Gap(2).
					PadSides(10, 10, 10, 10).Radius(controlRadius).Background(p.bg).Children(func() {
					ui.Text(item.label).FontSize(m.fs(11)).Color(p.faint).MaxLines(1)
					ui.Text(item.value).FontSize(m.fs(18)).Bold().Color(p.text).MaxLines(1).Ellipsis()
					if item.hint != "" {
						ui.Text(item.hint).FontSize(m.fs(10)).Color(p.muted).MaxLines(1).Ellipsis()
					}
				})
			}
		})
	}
}

func (m *Model) statusRows(svc envx.Service, st envx.Status, active string) []statusRow {
	rows := []statusRow{}
	if svc.Kind == envx.KindRuntime {
		path := ""
		installDir := ""
		configDir := ""
		if active != "" {
			installDir = m.eng.L.InstallDir(svc.ID, active)
			configDir = m.eng.L.ConfigDir(svc.ID, active)
			path = svc.Binary(installDir)
		}
		pathOn := "未加入"
		if m.eng.PathOn(svc.ID) {
			pathOn = "已加入"
		}
		rows = append(rows,
			statusRow{"运行方式", "按需调用", "命令行运行时，不启动常驻进程"},
			statusRow{"当前版本", emptyDash(active), "由“版本”页切换"},
			statusRow{"可执行文件", emptyDash(path), "当前版本的实际路径"},
			statusRow{"PATH", pathOn, "新开终端后生效"},
			statusRow{"安装目录", emptyDash(installDir), "当前版本目录"},
			statusRow{"配置目录", emptyDash(configDir), "版本相关配置"},
		)
		return rows
	}

	rows = append(rows,
		statusRow{"进程状态", statusProcess(st), statusProcessNote(st)},
		statusRow{"启动时间", statusFullSince(st), "本地时间"},
		statusRow{"运行时长", statusUptime(st), "持续运行时间"},
		statusRow{"监听端口", strconv.Itoa(st.Port), statusListen(st)},
		statusRow{"CPU", fmt.Sprintf("%.1f%%", m.cpu[svc.ID]), "单核占用"},
		statusRow{"内存", fmt.Sprintf("%.0f MB", m.mem[svc.ID]), "工作集"},
	)
	return rows
}

func statusProcess(st envx.Status) string {
	if st.Running {
		return "运行中"
	}
	return "已停止"
}

func statusProcessNote(st envx.Status) string {
	if st.Err != "" {
		return st.Err
	}
	if st.Running {
		return "EchoServer 托管的进程"
	}
	return "未启动"
}

func statusFullSince(st envx.Status) string {
	if !st.Running || st.Since.IsZero() {
		return "-"
	}
	return st.Since.Local().Format("2006-01-02 15:04:05")
}

func (m *Model) statusTable(rows []statusRow) {
	p := m.palette
	for _, row := range rows {
		item := row
		ui.Row().FillWidth().Height(34).PadX(10).Gap(10).Items(ui.Center).
			Radius(controlRadius).Background(p.card).Children(func() {
			ui.Text(item.label).FontSize(m.fs(12)).Color(p.muted).Width(96)
			ui.Text(item.value).FontSize(m.fs(12)).Color(p.text).Grow(1).MinWidth(0).MaxLines(1).Ellipsis()
			if item.note != "" && !m.compact() {
				ui.Text(item.note).FontSize(m.fs(12)).Color(p.faint).Width(220).
					MaxLines(1).Ellipsis()
			}
		})
	}
}
