// Command mini-dst is the double-clickable entry point: one self-contained
// executable that starts the simulation server, serves the embedded web UI,
// and opens a browser at it. No terminal work, no separate frontend process.
//
// cmd/server remains the scriptable entry point (fixed port, no browser, no
// surprises). This one exists to be run by a human with a mouse, so its
// defaults are chosen for that: pick a free port rather than failing on a
// busy one, keep data next to the executable rather than in whatever
// directory the shell happened to be in, and never exit silently.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"mini-dst/internal/api"
	visualization "mini-dst/pkg/visualization"
)

// Ports tried in order before giving up. 8080 is the documented default, so
// a user who has read the README still lands where they expect.
const (
	firstPort = 8080
	portTries = 20
)

func main() {
	port := flag.Int("port", 0, "HTTP port (0 = pick the first free port from 8080)")
	tracesDir := flag.String("traces-dir", "", "Where to store run traces (default: ./traces beside the executable)")
	open := flag.Bool("open", true, "Open a browser window on startup")
	flag.Parse()

	if err := run(*port, *tracesDir, *open); err != nil {
		fmt.Fprintf(os.Stderr, "\nERROR: %v\n", err)
		waitForExit()
		os.Exit(1)
	}
}

func run(port int, tracesDir string, open bool) error {
	// Fail early and clearly if the UI was never built, rather than serving
	// a 404 that looks like a routing bug.
	frontendFS, err := fs.Sub(visualization.DistFS, "dist")
	if err != nil {
		return fmt.Errorf("mounting embedded frontend: %w", err)
	}
	if _, err := fs.Stat(frontendFS, "index.html"); err != nil {
		return errors.New("the web UI is not embedded in this build.\n" +
			"Build it first:  cd pkg/visualization && npm install && npm run build\n" +
			"then rebuild:    go build -o mini-dst.exe ./cmd/mini-dst")
	}

	if tracesDir == "" {
		tracesDir = defaultTracesDir()
	}
	if err := os.MkdirAll(tracesDir, 0o755); err != nil {
		return fmt.Errorf("creating traces dir %q: %w", tracesDir, err)
	}

	listener, actualPort, err := listen(port)
	if err != nil {
		return err
	}

	mgr := api.NewManager(tracesDir)
	apiServer := api.NewServer(mgr)

	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer)
	mux.Handle("/", api.SPAHandler(frontendFS))

	srv := &http.Server{Handler: api.LocalOnly(mux)}
	url := fmt.Sprintf("http://localhost:%d", actualPort)

	banner(url, tracesDir)

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	if open {
		// Best-effort: a failure to launch a browser is not a failure to
		// run the server, and the URL is printed either way.
		go openBrowser(url)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		return fmt.Errorf("server: %w", err)
	case <-ctx.Done():
		fmt.Println("\nShutting down…")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	mgr.StopAll() // so every trace is complete on disk
	fmt.Println("Stopped. Traces kept in", tracesDir)
	return nil
}

// listen binds the requested port, or scans upward from 8080 when port is 0.
// Scanning matters for the double-click case: a second launch, or any other
// process on 8080, would otherwise make the app die instantly with a message
// nobody sees.
func listen(port int) (net.Listener, int, error) {
	if port != 0 {
		l, err := net.Listen("tcp", "localhost:"+strconv.Itoa(port))
		if err != nil {
			return nil, 0, fmt.Errorf("port %d is not available: %w", port, err)
		}
		return l, port, nil
	}

	for p := firstPort; p < firstPort+portTries; p++ {
		if portAnswers(p) {
			continue
		}
		l, err := net.Listen("tcp", "localhost:"+strconv.Itoa(p))
		if err == nil {
			return l, p, nil
		}
	}
	return nil, 0, fmt.Errorf("no free port in range %d-%d", firstPort, firstPort+portTries-1)
}

// portAnswers reports whether something is already serving on this port.
//
// A successful Listen is not enough on its own. We bind 127.0.0.1 rather than
// all interfaces (this tool has no auth and should not be reachable from the
// LAN), and an existing 0.0.0.0 listener does NOT prevent that bind from
// succeeding on Windows. Without this probe the app can start "successfully"
// on a port another server is already answering, and the browser then shows
// that other server's UI — which looks exactly like the app shipping a stale
// frontend.
func portAnswers(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 250*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// defaultTracesDir puts data beside the executable. A double-clicked program
// inherits whatever working directory the shell chose, so using "./traces"
// directly would scatter run data in unpredictable places.
func defaultTracesDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "traces"
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Join(filepath.Dir(exe), "traces")
}

func banner(url, tracesDir string) {
	line := "──────────────────────────────────────────────────────────"
	fmt.Println()
	fmt.Println(line)
	fmt.Println("  MINI-DST — deterministic simulation testing")
	fmt.Println(line)
	fmt.Println("  Open:    ", url)
	fmt.Println("  Traces:  ", tracesDir)
	fmt.Println()
	fmt.Println("  Press Ctrl+C to stop (or just close this window).")
	fmt.Println(line)
	fmt.Println()
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// rundll32 avoids `cmd /c start`, whose argument quoting mangles URLs
		// containing & and which briefly flashes a second console window.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// waitForExit keeps the console window open long enough to read an error.
// A double-clicked program that fails would otherwise flash and vanish.
func waitForExit() {
	fmt.Fprintln(os.Stderr, "\nPress Enter to close…")
	var b [1]byte
	_, _ = os.Stdin.Read(b[:])
}
