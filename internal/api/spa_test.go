package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// The SPA fallback is the difference between deep links working and every
// reload of /runner returning "404 page not found". It is shared by both
// binaries, so it gets its own test rather than being verified by curl.
func TestSPAHandler(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html>shell")},
		"assets/app-abc123.js": {Data: []byte("console.log(1)")},
		"favicon.svg":          {Data: []byte("<svg/>")},
	}
	h := SPAHandler(fsys)

	cases := []struct {
		name     string
		path     string
		wantCode int
		wantBody string
	}{
		{"root serves the shell", "/", http.StatusOK, "<!doctype html>shell"},
		{"client route falls back to the shell", "/runner", http.StatusOK, "<!doctype html>shell"},
		{"nested client route falls back", "/logs/run-123", http.StatusOK, "<!doctype html>shell"},
		{"real asset is served", "/assets/app-abc123.js", http.StatusOK, "console.log(1)"},
		{"missing asset 404s rather than returning HTML", "/assets/gone.js", http.StatusNotFound, ""},
		{"missing file with extension 404s", "/nope.css", http.StatusNotFound, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if rec.Code != tc.wantCode {
				t.Fatalf("%s: got %d, want %d", tc.path, rec.Code, tc.wantCode)
			}
			if tc.wantBody != "" && rec.Body.String() != tc.wantBody {
				t.Errorf("%s: body = %q, want %q", tc.path, rec.Body.String(), tc.wantBody)
			}
		})
	}
}

// A cached shell would keep pointing at asset filenames from a previous
// build, which looks like a broken deploy.
func TestSPAHandlerDoesNotCacheTheShell(t *testing.T) {
	h := SPAHandler(fstest.MapFS{"index.html": {Data: []byte("shell")}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/history", nil))

	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

// Path traversal must not escape the embedded filesystem.
func TestSPAHandlerRejectsTraversal(t *testing.T) {
	h := SPAHandler(fstest.MapFS{"index.html": {Data: []byte("shell")}})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/../../secret.txt", nil)
	h.ServeHTTP(rec, req)

	// path.Clean collapses the traversal; the request must never resolve to
	// anything outside fsys. Either the shell (extensionless) or a 404 is
	// acceptable — leaking a file is not.
	if rec.Code == http.StatusOK && rec.Body.String() != "shell" {
		t.Errorf("traversal returned unexpected content: %q", rec.Body.String())
	}
}
