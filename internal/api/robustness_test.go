package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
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
		"endless delay":   {MaxDelayTicks: 1 << 63},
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

func TestServer_CannotReadOutsideTracesDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "traces")
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(root, "secret.jsonl"), []byte(`{"event_id":77}`), 0o644)
	srv := NewServer(newTestManager(t, dir))
	for _, id := range []string{"..%2Fsecret", "%2e%2e%2fsecret", "..%5Csecret", "x%2F..%2F..%2Fsecret", filepathEscape(filepath.Join(root, "secret"))} {
		for _, suffix := range []string{"", "/export"} {
			w := httptest.NewRecorder()
			srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/runs/"+id+suffix, nil))
			if w.Code == 200 {
				t.Errorf("%s%s returned %s", id, suffix, w.Body)
			}
		}
	}
}

func filepathEscape(p string) string { return strings.ReplaceAll(p, "/", "%2F") }

func TestLocalOnly(t *testing.T) {
	h := LocalOnly(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for _, c := range []struct {
		method, host, origin string
		want                 int
	}{
		{"GET", "localhost:8080", "", 200},
		{"GET", "127.0.0.1:8080", "", 200},
		{"GET", "[::1]:8080", "", 200},
		{"GET", "192.168.1.5:8080", "", 200},
		{"GET", "evil.example", "", 403}, // DNS rebinding
		{"POST", "evil.example", "http://evil.example", 403},
		{"POST", "localhost:8080", "https://evil.example", 403},
		{"POST", "localhost:8080", "null", 403},
		{"POST", "localhost:8080", "http://localhost:8080", 200},
		{"POST", "localhost:8080", "", 200},
	} {
		r := httptest.NewRequest(c.method, "/api/runs/x/stop", nil)
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%+v: got %d", c, w.Code)
		}
	}
}

func TestManager_LimitsActiveRuns(t *testing.T) {
	m := newTestManager(t, t.TempDir())
	var ids []string
	for i := 0; i < maxActiveRuns; i++ {
		s, err := m.StartRun(StartRunRequest{Seed: "1", MaxEvents: maxEventsPerRun})
		if err != nil {
			t.Fatal(err)
		}
		m.Pause(s.ID)
		ids = append(ids, s.ID)
	}
	if _, err := m.StartRun(StartRunRequest{MaxEvents: 100}); !errors.Is(err, ErrTooManyRuns) {
		t.Fatalf("expected ErrTooManyRuns, got %v", err)
	}
	m.Stop(ids[0])
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := m.StartRun(StartRunRequest{Seed: "1", MaxEvents: 100}); err == nil {
			return
		}
		if time.Now().After(end) {
			t.Fatal("stopping a run did not make room for another")
		}
	}
}

func TestManager_ListingDoesNotTouchActiveRuns(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)
	s, err := m.StartRun(StartRunRequest{Seed: "1", MaxEvents: maxEventsPerRun})
	if err != nil {
		t.Fatal(err)
	}
	for { // until there is a trace that a scan could pick up
		if info, err := os.Stat(filepath.Join(dir, s.ID+".jsonl")); err == nil && info.Size() > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	m.Pause(s.ID)
	if runs, err := m.ListRuns(); err != nil || len(runs) != 1 || runs[0].Status != StatusPaused {
		t.Fatalf("got %+v, %v", runs, err)
	}
	if _, err := os.Stat(filepath.Join(dir, s.ID+".summary.json")); err == nil {
		t.Fatal("a summary was stored for an unfinished run")
	}
}

func TestManager_StreamedExportEqualsExport(t *testing.T) {
	m := newTestManager(t, t.TempDir())
	id := finishedRun(t, m, StartRunRequest{Seed: "1", MaxEvents: 500})
	out, err := m.Export(id)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	NewServer(m).ServeHTTP(w, httptest.NewRequest("GET", "/api/runs/"+id+"/export", nil))
	var got, want interface{}
	data, _ := json.Marshal(out)
	json.Unmarshal(data, &want)
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("documents differ (%v)", err)
	}
}

func TestHistory_AfterRestart(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir)
	id := finishedRun(t, m, StartRunRequest{Seed: "1", MaxEvents: 300})
	m.StopAll()
	if s, ok := newTestManager(t, dir).GetSummary(id); !ok || s.EventCount != 300 {
		t.Fatalf("a run of an earlier session: %+v, %v", s, ok)
	}

	// The process died mid-run: no summary, and a half-written last line.
	path := filepath.Join(dir, id+".jsonl")
	data, _ := os.ReadFile(path)
	os.WriteFile(path, data[:len(data)/2], 0o644)
	os.Remove(filepath.Join(dir, id+".summary.json"))
	if s, _ := newTestManager(t, dir).GetSummary(id); s.Status != StatusStopped {
		t.Fatalf("an interrupted run is shown as %q", s.Status)
	}
	if out, err := newTestManager(t, dir).Export(id); err != nil || len(out.Events) == 0 {
		t.Fatalf("export of an interrupted run: %d events, %v", len(out.Events), err)
	}
}
