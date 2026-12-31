package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"

	"mini-dst/internal/api"
	visualization "mini-dst/pkg/visualization"
)

func main() {
	host := flag.String("host", "127.0.0.1", "Address to listen on. There is no authentication: use 0.0.0.0 only on a network you trust")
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

	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer)
	mux.Handle("/", api.SPAHandler(frontendFS))

	addr := net.JoinHostPort(*host, *port)
	fmt.Printf("mini-dst server listening on %s (traces dir: %s)\n", addr, *tracesDir)
	log.Fatal(http.ListenAndServe(addr, api.LocalOnly(mux)))
}
