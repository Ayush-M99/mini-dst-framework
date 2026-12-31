package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func finishedRun(t *testing.T, m *Manager, req StartRunRequest) string {
	t.Helper()
	s, err := m.StartRun(req)
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if got, _ := m.GetSummary(s.ID); got.FinishedAt != nil {
			return s.ID
		}
	}
	t.Fatal("run did not finish")
	return ""
}

func TestManager_FinishedRunKeepsStatusAndAllEvents(t *testing.T) {
	m := newTestManager(t, t.TempDir())
	id := finishedRun(t, m, StartRunRequest{Seed: "1", MaxEvents: 20000})
	before, _ := m.GetSummary(id)
	if before.EventCount != 20000 {
		t.Errorf("summary reports %d of 20000 events", before.EventCount)
	}
	if out, err := m.Export(id); err != nil || len(out.Events) != 20000 {
		t.Errorf("export has %d of 20000 events (%v)", len(out.Events), err)
	}
	m.Pause(id)
	m.Resume(id)
	if after, _ := m.GetSummary(id); after.Status != before.Status {
		t.Errorf("status changed from %s to %s after the run ended", before.Status, after.Status)
	}
}

func TestManager_LateSubscriberIsNotLeftWaiting(t *testing.T) {
	m := newTestManager(t, t.TempDir())
	id := finishedRun(t, m, StartRunRequest{Seed: "1", MaxEvents: 300})
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		ch, replay, unsubscribe, _ := m.Subscribe(id)
		if n := len(replay); n > 0 && replay[n-1].Type == "done" {
			if _, open := <-ch; open {
				t.Fatal("expected a closed channel")
			}
			return
		}
		unsubscribe()
		if time.Now().After(end) {
			t.Fatal("no done message in the replay")
		}
	}
}

func TestManager_RejectsImpossibleRequests(t *testing.T) {
	m := newTestManager(t, t.TempDir())
	for name, req := range map[string]StartRunRequest{
		"drop above 1":    {DropProbability: 1.5},
		"negative drop":   {DropProbability: -0.1},
		"too many nodes":  {Nodes: 1 << 30},
		"unknown bug":     {InjectBug: "nope"},
		"too many events": {MaxEvents: 1 << 60},
	} {
		if _, err := m.StartRun(req); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestServer_RefusesOtherSites(t *testing.T) {
	srv := NewServer(newTestManager(t, t.TempDir()))
	for origin, want := range map[string]int{
		"https://evil.example":  403,
		"http://localhost:3000": 201,
		"http://127.0.0.1:3000": 201,
		"http://example.com":    201, // httptest's own host: same site
		"":                      201,
	} {
		r := httptest.NewRequest("POST", "/api/runs", strings.NewReader(`{"seed":"1","maxEvents":100}`))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("origin %q: got %d, want %d", origin, w.Code, want)
		}
	}
}
