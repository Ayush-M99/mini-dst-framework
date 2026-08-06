package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// SPAHandler serves a built single-page app from fsys, falling back to
// index.html for any path that is not a real file.
//
// The frontend uses history-API routing (/runner, /logs/<id>), so a plain
// http.FileServer 404s on every deep link and on every reload of one — the
// client-side router never gets a chance to run. Requests that carry a file
// extension still 404, so a genuinely missing asset is reported as missing
// instead of silently returning HTML.
//
// Shared by cmd/server and cmd/mini-dst; both serve the same embedded build.
func SPAHandler(fsys fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(fsys))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if _, err := fs.Stat(fsys, name); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		index, err := fs.ReadFile(fsys, "index.html")
		if err != nil {
			http.Error(w, "frontend not built", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The HTML shell must never be cached: it references hashed asset
		// filenames that change on every rebuild.
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(index)
	})
}
