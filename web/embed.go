// Package web holds the site, built by "pnpm build".
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Files returns the files of the site. It has no index.html when the site was not built before the program.
func Files() (fs.FS, error) { return fs.Sub(dist, "dist") }
