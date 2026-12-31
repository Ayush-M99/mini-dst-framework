package api

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/gorilla/websocket"
)

// There is no authentication, so sameSite is what stops any web page the user
// happens to visit from connecting to this server through their browser.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     sameSite,
}

// sameSite accepts requests without an Origin (not from a browser page), from
// the page this server serves, and from any page on this machine, which covers
// the Vite dev server on its own port.
func sameSite(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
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
