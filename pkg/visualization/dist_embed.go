// Package visualization embeds the built frontend (pkg/visualization/dist,
// produced by `npm run build`) so cmd/server can serve it directly from
// the Go binary with no separate static file server.
package visualization

import "embed"

//go:embed all:dist
var DistFS embed.FS
