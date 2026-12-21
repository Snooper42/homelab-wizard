// Package web is the desktop app's frontend: HTML, CSS, and the
// JavaScript in dist/app.js, compiled from the TypeScript in src/. The
// desktop app shows it in its window, and homelab serve shows the same
// screens on a phone.
package web

import (
	"embed"
	"io/fs"
)

// app.js and style.css are built, not committed. They are named here so a
// build without them stops ("no matching files found") rather than ship a
// blank page: make frontend builds them.
//
//go:embed all:dist dist/app.js dist/style.css
var dist embed.FS

// Files is the frontend, index.html at its root.
func Files() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}
