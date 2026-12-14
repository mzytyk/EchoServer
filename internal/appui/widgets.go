package appui

import (
	"math"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"

	"echoserver/internal/appui/icons"
)

const (
	cardRadius    = 8
	rowRadius     = 8
	controlRadius = 8
)

func (m *Model) card() ui.Box {
	p := m.palette
	return ui.Column().FillWidth().Background(p.card).Radius(cardRadius).
		Border(1, p.line).Pad(16).Gap(10)
}

func (m *Model) cardTitle(title, subtitle string) {
	p := m.palette
	ui.Column().FillWidth().Gap(3).Children(func() {
		ui.Text(title).FontSize(m.fs(14)).Bold().Color(p.text)
		if subtitle != "" {
			ui.Text(subtitle).FontSize(m.fs(12)).Color(p.muted)
		}
	})
}

func (m *Model) hairline() {
	ui.Divider().FillWidth()
}

func (m *Model) pill(text string, color gfx.Color) ui.Box {
	bg := color
	bg.Alpha = 0.12
	return ui.Row().Height(19).PadX(7).Radius(9.5).Background(bg).
		Items(ui.Center).Children(func() {
		ui.Text(text).FontSize(m.fs(12)).Color(color)
	})
}

func (m *Model) statusDot(color gfx.Color, size float32) {
	ui.Column().Size(size, size).Radius(size / 2).Background(color)
}

func (m *Model) iconTile(icon gfx.Icon, size float32) {
	p := m.palette
	ui.Column().Size(size, size).Radius(controlRadius).Background(p.soft).
		Items(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(icon).Size(size*0.52, size*0.52).Color(p.accent)
	})
}

// serviceIcon 画服务图标。
func (m *Model) serviceIcon(id string, size float32) {
	m.serviceIconTile(id, size, ui.Box{}, false, false)
}

func (m *Model) serviceIconIn(id string, size float32, parent ui.Box, selected bool) {
	m.serviceIconTile(id, size, parent, true, selected)
}

// navSelected 用灰色底表示选中，服务图标在选中行换成白色底座。
func (m *Model) navSelected(row ui.Box) ui.Box {
	p := m.palette
	return row.Background(p.selected).Hover(ui.Look{}.Background(p.selected))
}

func (m *Model) serviceIconTile(id string, size float32, parent ui.Box, inherit, selected bool) {
	p := m.palette
	tileBg := p.tile
	if selected {
		tileBg = p.card
	}
	tile := ui.Column().Size(size, size).Radius(controlRadius).Background(tileBg).
		Items(ui.Center).Justify(ui.Center).Transition().
		Hover(ui.Look{}.Background(p.tileHover))
	if inherit {
		tile = tile.StateFrom(parent)
	}
	tile.Children(func() {
		// 图标取底座 60% 的偶数边长，避免四边留白出现半像素。
		target := size * 0.6
		markSize := float32(math.Round(float64(target)/2) * 2)
		if int(markSize)%2 != int(size)%2 {
			markSize--
		}
		switch id {
		case "nginx":
			ui.Icon(icons.BrandNginx).Size(markSize, markSize)
			return
		case "php":
			ui.Icon(icons.BrandPHP).Size(markSize, markSize)
			return
		case "go":
			ui.Icon(icons.BrandGo).Size(markSize, markSize)
			return
		case "mysql":
			ui.Icon(icons.BrandMySQL).Size(markSize, markSize)
			return
		case "redis":
			ui.Icon(icons.BrandRedis).Size(markSize, markSize)
			return
		case "nodejs", "node":
			ui.Icon(icons.BrandNodejs).Size(markSize, markSize)
			return
		case "python":
			ui.Icon(icons.BrandPython).Size(markSize, markSize)
			return
		}
		ui.Icon(icons.Server).Size(markSize, markSize).Color(p.accent)
	})
}

// handPointer 让控件显示手型光标，符合桌面应用的可点击预期。
func handPointer(b ui.Box, label string) ui.Box {
	id := b.ActionID()
	if id.IsZero() {
		return b
	}
	return b.HitWith(id, label, gfx.HitOptions{
		Role:   gfx.RoleButton,
		Cursor: gfx.PointerCursorHand,
	})
}

func (m *Model) actionButton(label string, icon gfx.Icon, variant components.ButtonVariant) ui.Box {
	b := ui.Button(label).Variant(variant).Height(26).MinWidth(60).PadX(10).Radius(controlRadius).
		FontSize(m.fs(13)).TextCenter()
	if len(icon.Commands) > 0 {
		b = b.Children(func() {
			ui.Row().Gap(5).Items(ui.Center).Children(func() {
				ui.Icon(icon).Size(13, 13)
				ui.Text(label).FontSize(m.fs(13))
			})
		})
	}
	return handPointer(b, label)
}

func (m *Model) button(label string, icon gfx.Icon) ui.Box {
	return m.actionButton(label, icon, components.ButtonOutline)
}

func (m *Model) accentButton(label string) ui.Box {
	return m.actionButton(label, gfx.Icon{}, components.ButtonDefault)
}

func (m *Model) dangerButton(label string) ui.Box {
	return m.actionButton(label, gfx.Icon{}, components.ButtonDestructive)
}

func (m *Model) quietButton(label string, icon gfx.Icon) ui.Box {
	return m.actionButton(label, icon, components.ButtonGhost)
}

func (m *Model) iconButton(label string, icon gfx.Icon) ui.Box {
	b := ui.Button(label).Variant(components.ButtonGhost).Icon(icon).IconOnly().
		Size(30, 30).Radius(controlRadius).Tooltip(label)
	return handPointer(b, label)
}

func (m *Model) titleIconButton(label string, icon gfx.Icon) ui.Box {
	b := ui.Button(label).Variant(components.ButtonGhost).Icon(icon).IconOnly().
		Size(26, 26).Radius(controlRadius).Tooltip(label).
		ButtonRecipe(m.titleIconRecipe)
	return handPointer(b, label)
}

// titleIconRecipe 让标题栏图标静置时保持低调，悬停和按下时变成主文字色。
func (m *Model) titleIconRecipe(t gfx.Theme, v style.Variant, s gfx.State) style.ButtonLook {
	look := components.ButtonRecipe(t, v, s)
	look.Foreground = m.palette.muted
	if s.Hovered || s.Pressed {
		look.Foreground = m.palette.text
	}
	return look
}

// switchControl 是全应用统一的开关。
func (m *Model) switchControl(value *bool, label string) ui.Box {
	p := m.palette
	track, thumb := p.switchOff, p.switchThumb
	justify := ui.Start
	if *value {
		track, thumb, justify = p.accent, p.switchThumbOn, ui.End
	}
	b := ui.Row().Size(36, 20).Radius(10).PadX(2).Items(ui.Center).Justify(justify).
		Background(track).Transition().
		HitWith(ui.ID(), label, gfx.HitOptions{
			Role: gfx.RoleSwitch, Checked: *value, Cursor: gfx.PointerCursorHand,
		})
	b.Children(func() {
		ui.Column().Size(16, 16).Radius(8).Background(thumb)
	})
	if b.Clicked() {
		*value = !*value
	}
	return b
}

func (m *Model) field(label string, body func()) {
	ui.Column().FillWidth().Gap(6).Children(func() {
		if label != "" {
			ui.Text(label).FontSize(m.fs(14)).Color(m.palette.muted)
		}
		body()
	})
}

func (m *Model) pageHead(title, subtitle string) {
	p := m.palette
	ui.Row().FillWidth().Items(ui.Center).Children(func() {
		ui.Column().Grow(1).Gap(2).Children(func() {
			ui.Text(title).FontSize(m.fs(14)).Bold().Color(p.text)
			if subtitle != "" {
				ui.Text(subtitle).FontSize(m.fs(12)).Color(p.muted)
			}
		})
	})
}

func (m *Model) emptyState(icon gfx.Icon, title, hint string) {
	p := m.palette
	ui.Column().FillWidth().Grow(1).Items(ui.Center).Justify(ui.Center).
		Gap(8).PadY(40).Children(func() {
		ui.Icon(icon).Size(26, 26).Color(p.faint)
		ui.Text(title).FontSize(m.fs(14)).Color(p.muted)
		if hint != "" {
			ui.Text(hint).FontSize(m.fs(12)).Color(p.faint)
		}
	})
}

func (m *Model) pageScroll(body func()) {
	ui.Scroll().Grow(1).FillWidth().Children(func() {
		ui.Column().FillWidth().PadSides(24, 22, 24, 22).Gap(16).Children(body)
	})
}

// pageFrame 是内页画布，上下留白一致。
func (m *Model) pageFrame(body func()) {
	ui.Column().FillWidth().FillHeight().MinWidth(0).
		PadSides(22, 24, 22, 24).Gap(16).Children(body)
}

// contentWidth 返回页面可用宽度：窗口宽度减去侧栏和左右内边距。
func (m *Model) contentWidth() float32 {
	side := float32(212 + 1)
	if m.sidebarCollapsed {
		side = 56 + 1
	}
	w := ui.PageBounds().Width - side - 48
	if w < 320 {
		return 320
	}
	return w
}

// compact 表示窗口已经窄到放不下两列表单。
func (m *Model) compact() bool { return m.contentWidth() < 780 }

func (m *Model) serviceStateLabel(id string) (string, gfx.Color) {
	st := m.status[id]
	if st.Running {
		return "运行中", m.palette.success
	}
	if len(m.versions[id]) == 0 {
		return "未安装", m.palette.faint
	}
	return "已停止", m.palette.muted
}
