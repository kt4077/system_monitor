package main

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icon.png
var iconPNG []byte

//go:embed resources/tray.png
var trayPNG []byte

var appIcon ui.ImageSource

func init() {
	if src, err := ui.DecodeImage(iconPNG); err == nil {
		appIcon = src
	}
}
