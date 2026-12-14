package main

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"echoserver/internal/appui"
	"echoserver/internal/envx"
)

func main() {
	eng, err := envx.OpenDefault()
	if err != nil {
		log.Fatal(err)
	}

	m := appui.New(eng)
	defer m.Close()

	icon := appui.WindowIcon(eng.Root())
	if m.Dark() {
		app.SetNativeAppearance(app.AppearanceDark)
	} else {
		app.SetNativeAppearance(app.AppearanceLight)
	}

	delivery, invalidator := new(app.Delivery), new(app.Invalidator)
	m.SetWake(delivery.Post, invalidator.Invalidate)

	page := ui.NewPage(ui.PageConfig{
		View:        m.View,
		Theme:       m.Theme(),
		Invalidator: invalidator,
	})
	bg := m.Background()
	config := desktop.Configure(page, app.Config{
		Title:          "EchoServer",
		Class:          "EchoServer",
		Icon:           icon,
		Width:          1220,
		Height:         800,
		MinWidth:       960,
		MinHeight:      700,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: 40,
		Invalidator:    invalidator,
		Delivery:       delivery,
		WindowControls: m.WindowControls,
		WindowBorderColor: func() app.Color {
			return m.WindowBorder()
		},
		ClearColor: app.Color{
			Red: float64(bg.Red), Green: float64(bg.Green),
			Blue: float64(bg.Blue), Alpha: float64(bg.Alpha),
		},
	})

	var canvas gfx.Canvas
	if err := app.RunCanvas(config, &canvas); err != nil {
		log.Fatal(err)
	}
}
