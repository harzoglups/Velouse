// Package webui embeds the compiled SvelteKit site (built by `npm run build`
// in web/, output in dist/). On a fresh clone dist/ only holds .gitkeep and
// Available reports false.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS returns the site files.
func FS() fs.FS {
	sub, _ := fs.Sub(dist, "dist")
	return sub
}

// Available reports whether a built site is embedded.
func Available() bool {
	_, err := fs.Stat(FS(), "index.html")
	return err == nil
}
