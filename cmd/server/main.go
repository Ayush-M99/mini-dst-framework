package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"

	"mini-dst/internal/api"
	visualization "mini-dst/pkg/visualization"
)

func main() {
	port := flag.String("port", "8080", "HTTP port to listen on")
	tracesDir := flag.String("traces-dir", "./traces", "Directory to store and scan run traces")
	flag.Parse()

	if err := os.MkdirAll(*tracesDir, 0755); err != nil {
		log.Fatalf("creating traces dir: %v", err)
	}

	mgr := api.NewManager(*tracesDir)
	apiServer := api.NewServer(mgr)

	frontendFS, err := fs.Sub(visualization.DistFS, "dist")
	if err != nil {
		log.Fatalf("mounting embedded frontend: %v", err)
	}
	fileServer := http.FileServer(http.FS(frontendFS))

	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer)
	mux.Handle("/", spaHandler(frontendFS, fileServer))

	addr := ":" + *port
	fmt.Printf("mini-dst server listening on %s (traces dir: %s)\n", addr, *tracesDir)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// spaHandler serves the embedded build, falling back to index.html for any
// path that isn't a real file. The frontend uses history-API routing
// (/runner, /history, /logs/<id>), so a plain http.FileServer 404s on every
// deep link and on every browser reload of one — the client-side router
// never gets a chance to run. Real missing assets still 404 through the
// file server, because those requests carry a file extension.
func spaHandler(fsys fs.FS, fileServer http.Handler) http.Handler {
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
