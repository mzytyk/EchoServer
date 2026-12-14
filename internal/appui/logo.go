package appui

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/app/iconpng"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/tools/winpkg"
	"github.com/vivaui/viva/ui"

	"echoserver/assets"
)

// windowIcon 把唯一的 assets/icon.png 解码成窗口图标。
var windowIcon = sync.OnceValue(func() app.WindowIcon {
	icon, err := iconpng.DecodeFit(assets.Icon, 512)
	if err != nil {
		panic("appui: 内置图标无法解码: " + err.Error())
	}
	return icon
})

// logoBitmap 把同一份 assets/icon.png 转成预乘 BGRA 位图，供界面内绘制应用 Logo。
var logoBitmap = sync.OnceValue(func() gfx.Bitmap {
	src := windowIcon()
	pix := make([]byte, len(src.RGBA))
	for i := 0; i < len(src.RGBA); i += 4 {
		r, g, b, a := uint32(src.RGBA[i]), uint32(src.RGBA[i+1]), uint32(src.RGBA[i+2]), uint32(src.RGBA[i+3])
		if a < 255 {
			r = (r*a + 127) / 255
			g = (g*a + 127) / 255
			b = (b*a + 127) / 255
		}
		pix[i+0] = byte(b)
		pix[i+1] = byte(g)
		pix[i+2] = byte(r)
		pix[i+3] = byte(a)
	}
	return gfx.Bitmap{
		Pix:     pix,
		Width:   src.Size,
		Height:  src.Size,
		Stride:  src.Size * 4,
		ID:      1,
		Version: 1,
	}
})

// WindowIcon 返回窗口图标，并在 Windows 上按内容摘要写出任务栏用的 .ico。
func WindowIcon(dataRoot string) app.WindowIcon {
	icon := windowIcon()
	if runtime.GOOS != "windows" || os.Getenv("VIVA_HEADLESS") != "" {
		return icon
	}
	path, err := writeICO(filepath.Join(dataRoot, "icons"), icon)
	if err != nil {
		log.Printf("任务栏图标未写入：%v", err)
		return icon
	}
	icon.ResourcePath = path
	return icon
}

func writeICO(dir string, icon app.WindowIcon) (string, error) {
	src := &image.NRGBA{
		Pix:    icon.RGBA,
		Stride: icon.Size * 4,
		Rect:   image.Rect(0, 0, icon.Size, icon.Size),
	}
	data, _, err := winpkg.EncodeICO(src)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	name := fmt.Sprintf("icon-%x.ico", sum[:8])
	path, err := filepath.Abs(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	if prev, err := os.ReadFile(path); err == nil && bytes.Equal(prev, data) {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".icon-*.ico")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", err
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		lower := strings.ToLower(entry.Name())
		if entry.Name() != name && strings.HasPrefix(lower, "icon-") && strings.HasSuffix(lower, ".ico") {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
	return path, nil
}

// appLogo 在标题栏和关于页直接绘制同一份 icon.png，并按系统图标比例裁出圆角。
func (m *Model) appLogo(size float32) {
	ui.Image(logoBitmap()).Size(size, size).Radius(size * 0.22)
}
