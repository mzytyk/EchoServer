// Package assets 嵌入程序运行时需要的静态资源。
package assets

import _ "embed"

// Icon 是唯一的应用图标，窗口、安装包和界面 Logo 都从它生成。
//
//go:embed icon.png
var Icon []byte
