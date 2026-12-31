package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestStream_DeliversBatchAndDoneOverWebSocket(t *testing.T) {
	srv := NewServer(newTestManager(t, t.TempDir()))
	ts := httptest.NewServer(srv)
	defer ts.Close()

	summary, err := srv.mgr.StartRun(StartRunRequest{Seed: "444", Nodes: 3, MaxEvents: 300})
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/runs/" + summary.ID + "/stream"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	sawBatch, sawDone := false, false
	for !sawDone {
		var msg Message
		if err := conn.ReadJSON(&msg); err != nil {
			t.Fatalf("ReadJSON: %v", err)
		}
		if msg.Type == "batch" {
			sawBatch = true
		}
		if msg.Type == "done" {
			sawDone = true
		}
	}
	if !sawBatch {
		t.Error("expected at least one batch message before done")
	}
}

func TestStream_UnknownRunIs404(t *testing.T) {
	srv := NewServer(newTestManager(t, t.TempDir()))
	ts := httptest.NewServer(srv)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/runs/nope/stream"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected dial to fail for an unknown run")
	}
	if resp == nil || resp.StatusCode != 404 {
		status := -1
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("expected HTTP 404 before upgrade, got %d", status)
	}
}
