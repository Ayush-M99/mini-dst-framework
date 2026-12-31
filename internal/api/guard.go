package api

import (
	"net"
	"net/http"
	"os"
	"strings"
)

// LocalOnly protects a server that has no authentication from the web pages its
// user visits. Such a page can make the browser send requests here in two ways:
//
//   - directly, from its own origin: refused for anything that changes state;
//   - by pointing its own domain name at this machine (DNS rebinding), which
//     makes it look same-origin: refused because the Host header still carries
//     that name.
//
// Reaching the server by IP address, as localhost or by this machine's own name
// keeps working.
func LocalOnly(next http.Handler) http.Handler {
	self, _ := os.Hostname()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !trustedHost(r.Host, self) {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameSite(r) {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func trustedHost(hostport, self string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return strings.EqualFold(host, "localhost") ||
		net.ParseIP(host) != nil ||
		(self != "" && (strings.EqualFold(host, self) || strings.EqualFold(host, self+".local")))
}

// validRunID reports whether id can be a run's name. IDs become file names, so
// anything that could leave the traces directory is refused.
func validRunID(id string) bool {
	if id == "" || len(id) > 200 || strings.HasPrefix(id, ".") {
		return false
	}
	return !strings.ContainsAny(id, `/\:`+"\x00")
}
