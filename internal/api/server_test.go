package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestServer_StartListGetRun(t *testing.T) {
	srv := NewServer(newTestManager(t, t.TempDir()))

	body, _ := json.Marshal(StartRunRequest{Seed: "111", Nodes: 3, MaxEvents: 300})
	req := httptest.NewRequest(http.MethodPost, "/api/runs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/runs: status %d, body %s", rec.Code, rec.Body.String())
	}
	var started RunSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil {
		t.Fatalf("decode start response: %v", err)
	}
	if started.ID == "" {
		t.Fatal("expected non-empty run ID")
	}

	// GET /api/runs/{id}
	req2 := httptest.NewRequest(http.MethodGet, "/api/runs/"+started.ID, nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GET /api/runs/{id}: status %d", rec2.Code)
	}

	// GET /api/runs
	req3 := httptest.NewRequest(http.MethodGet, "/api/runs", nil)
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("GET /api/runs: status %d", rec3.Code)
	}
	var list []RunSummary
	if err := json.Unmarshal(rec3.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 run in list, got %d", len(list))
	}
}

func TestServer_GetUnknownRunIs404(t *testing.T) {
	srv := NewServer(newTestManager(t, t.TempDir()))
	req := httptest.NewRequest(http.MethodGet, "/api/runs/nope", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestServer_PauseResumeStop(t *testing.T) {
	srv := NewServer(newTestManager(t, t.TempDir()))

	body, _ := json.Marshal(StartRunRequest{Seed: "222", Nodes: 3, MaxEvents: 100000})
	req := httptest.NewRequest(http.MethodPost, "/api/runs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var started RunSummary
	json.Unmarshal(rec.Body.Bytes(), &started)

	for _, action := range []string{"pause", "resume", "stop"} {
		req := httptest.NewRequest(http.MethodPost, "/api/runs/"+started.ID+"/"+action, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s: status %d, body %s", action, rec.Code, rec.Body.String())
		}
	}
}

func TestServer_ExportEndpoint(t *testing.T) {
	srv := NewServer(newTestManager(t, t.TempDir()))

	body, _ := json.Marshal(StartRunRequest{Seed: "333", Nodes: 3, MaxEvents: 300})
	req := httptest.NewRequest(http.MethodPost, "/api/runs", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var started RunSummary
	json.Unmarshal(rec.Body.Bytes(), &started)

	time.Sleep(500 * time.Millisecond) // let the run reach a terminal state

	req2 := httptest.NewRequest(http.MethodGet, "/api/runs/"+started.ID+"/export", nil)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("export: status %d, body %s", rec2.Code, rec2.Body.String())
	}
}
