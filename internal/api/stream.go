package api

import (
	"net/http"

	"github.com/gorilla/websocket"
)

// CheckOrigin allows all origins: this is a local single-user dev tool
// (no auth, no multi-tenant concerns), not a public-facing service.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ch, replay, unsubscribe, ok := s.mgr.Subscribe(id)
	if !ok {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	defer unsubscribe()

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	for _, msg := range replay {
		if conn.WriteJSON(msg) != nil {
			return
		}
	}
	for msg := range ch {
		if conn.WriteJSON(msg) != nil {
			return
		}
	}
}
