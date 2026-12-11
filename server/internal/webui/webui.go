// Package webui serves the compiled web UI embedded into the server binary.
//
// The web app in /web builds into ./dist (see web/vite.config.ts). When it
// hasn't been built, a short page explains how to build it.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var files embed.FS

const notBuiltPage = `<!doctype html><meta charset="utf-8"><title>Hamstr</title>
<body style="font-family:system-ui;background:#141a2e;color:#ece8f5;padding:3rem;max-width:40rem">
<h1>The Hamstr web UI isn't built yet</h1>
<p>The API is running. To build the web UI, run <code>npm ci &amp;&amp; npm run build</code>
in the <code>web</code> folder and restart the server, or use the Docker image.</p>`

// Handler serves static files and falls back to index.html so the
// single-page app can handle its own routes.
func Handler() http.Handler {
	dist, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err)
	}
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(notBuiltPage))
		})
	}

	fileServer := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}

		if _, err := fs.Stat(dist, name); err != nil {
			// Unknown path: let the app route it.
			r = r.Clone(r.Context())
			r.URL.Path = "/"
			name = "index.html"
		}

		if strings.HasPrefix(name, "assets/") {
			// Vite puts a content hash in asset file names, so they never change.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}
