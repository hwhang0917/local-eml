package web

import "embed"

//go:embed all:dist
var DistFS embed.FS

// AppIcon is the 64px app icon, for the tray icon of the desktop app.
//
//go:embed public/icon-64.png
var AppIcon []byte
