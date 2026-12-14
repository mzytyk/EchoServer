package appui

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// palette 保存页面需要的语义颜色，作为 Viva 主题的补充。
type palette struct {
	bg        gfx.Color
	sidebar   gfx.Color
	card      gfx.Color
	soft      gfx.Color
	tile      gfx.Color
	tileHover gfx.Color
	selected  gfx.Color
	hover     gfx.Color
	line      gfx.Color
	text      gfx.Color
	muted     gfx.Color
	faint     gfx.Color
	accent    gfx.Color
	success   gfx.Color
	warning   gfx.Color
	danger    gfx.Color
	onAccent  gfx.Color
	// 开关在浅色卡片和深色表面上都要清楚，不能和背景融在一起。
	switchOff     gfx.Color
	switchThumb   gfx.Color
	switchThumbOn gfx.Color
}

func buildTheme(dark bool, fontMain, fontAux float32) (gfx.Theme, palette) {
	t := gfx.LightTheme()
	p := palette{
		bg:        hex(0xf7f7f6),
		sidebar:   hex(0xf3f3f2),
		card:      hex(0xffffff),
		soft:      hex(0xededec),
		tile:      hex(0xe7e7e5),
		tileHover: hex(0xffffff),
		selected:  hex(0xe3e3e1),
		hover:     hex(0xe9e9e7),
		line:      hex(0xe5e5e3),
		text:      hex(0x1d1d1d),
		muted:     hex(0x6a6a6a),
		faint:     hex(0x9a9a9a),
		accent:    hex(0x1a1a1a),
		success:   hex(0x2f9e6e),
		warning:   hex(0xb9802f),
		danger:    hex(0xdc4c4c),
		onAccent:  hex(0xffffff),

		switchOff:     hex(0xc7c7c3),
		switchThumb:   hex(0xffffff),
		switchThumbOn: hex(0xffffff),
	}
	if dark {
		p = palette{
			bg:        hex(0x151515),
			sidebar:   hex(0x111111),
			card:      hex(0x1c1c1c),
			soft:      hex(0x252525),
			tile:      hex(0x303030),
			tileHover: hex(0x3c3c3c),
			selected:  hex(0x2d2d2d),
			hover:     hex(0x282828),
			line:      hex(0x303030),
			text:      hex(0xededed),
			muted:     hex(0xa3a3a3),
			faint:     hex(0x777777),
			accent:    hex(0xf0f0f0),
			success:   hex(0x4ade80),
			warning:   hex(0xe0a83b),
			danger:    hex(0xf07171),
			onAccent:  hex(0x111111),

			switchOff:     hex(0x3d3d3d),
			switchThumb:   hex(0xd7d7d7),
			switchThumbOn: hex(0x111111),
		}
	}

	t.Background = p.bg
	t.Foreground = p.text
	t.Card = p.card
	t.CardForeground = p.text
	t.CardElevated = p.card
	t.Popover = p.card
	t.PopoverForeground = p.text
	t.Muted = p.soft
	t.MutedForeground = p.muted
	t.Border = p.line
	t.Hover = p.soft
	t.Input = p.soft
	t.Primary = p.accent
	t.PrimaryForeground = p.onAccent
	t.Selection = p.accent
	t.SelectionForeground = p.onAccent
	t.Secondary = p.soft
	t.SecondaryForeground = p.text
	t.Accent = p.soft
	t.AccentForeground = p.text
	t.Ring = p.accent
	t.Success = p.success
	t.Danger = p.danger
	t.DangerForeground = hex(0xffffff)
	t.Warning = p.warning
	t.Chart = [5]gfx.Color{p.accent, p.warning, hex(0x5b8def), hex(0xa56bff), p.danger}
	t.Metrics = gfx.DefaultMetrics()
	t.Metrics.ControlHeight = 30
	t.Metrics.RadiusControl = 8
	t.Metrics.RadiusSurface = 8
	t.Metrics.PadSurface = 16
	t.Metrics.PadControlX = 11
	t.Metrics.GapItem = 8

	t.Metrics.FontSizeM = fontMain
	t.Metrics.FontSizeS = fontAux
	t.Metrics.FontSizeL = fontMain
	return t, p
}

func hex(v uint32) gfx.Color { return gfx.RGB24(v) }

// WindowControls 让标题栏右侧的最小化、最大化、关闭按钮跟随当前主题。
func (m *Model) WindowControls() app.WindowControlsStyle {
	p := m.palette
	return app.WindowControlsStyle{
		Foreground:      p.text,
		Hover:           p.soft,
		Pressed:         p.selected,
		Close:           hex(0xc42b1c),
		CloseForeground: hex(0xffffff),
		Minimize:        "最小化",
		Maximize:        "最大化",
		Restore:         "还原",
		CloseName:       "关闭",
	}
}

// WindowBorder 让 Windows 11 的窗口细边框和当前页面底色一致。
func (m *Model) WindowBorder() app.Color {
	c := m.palette.bg
	return app.Color{
		Red: float64(c.Red), Green: float64(c.Green),
		Blue: float64(c.Blue), Alpha: float64(c.Alpha),
	}
}
