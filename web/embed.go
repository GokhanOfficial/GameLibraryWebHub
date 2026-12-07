// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web embeds the built single-page app.
package web

import (
	"embed"
	"io/fs"
)

// dist holds the Vite build output. The directory always contains a .gitkeep
// so the binary builds before the frontend has been built.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the built app rooted at the contents of web/dist.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // unreachable: "dist" is embedded above
	}
	return sub
}
