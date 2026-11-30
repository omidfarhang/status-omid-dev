package ui

import (
	"embed"
	"io/fs"
)

// Dist holds the built Vite SPA (web/dist contents).
//
//go:embed all:dist
var dist embed.FS

// FS returns the SPA filesystem rooted at dist/.
func FS() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
