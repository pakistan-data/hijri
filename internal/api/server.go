// Package api is the HTTP interface to a hijri.Resolver: routing, request
// parsing, the JSON response types, cache headers and the error envelope.
package api

import (
	"net/http"
	"time"

	_ "time/tzdata"

	"github.com/pakistan-data/hijri/internal/hijri"
)

// Server wires the resolver to net/http.
type Server struct {
	resolver *hijri.Resolver
	now      func() time.Time
	version  string
}

// Option customises a Server.
type Option func(*Server)

// WithClock overrides time.Now (for tests).
func WithClock(now func() time.Time) Option { return func(s *Server) { s.now = now } }

// WithVersion sets the build version reported by /v1/meta.
func WithVersion(v string) Option { return func(s *Server) { s.version = v } }

// New constructs a Server. The resolver owns the data snapshot (including the
// raw JSON and its hash) and may be swapped at runtime by internal/refresh.
func New(resolver *hijri.Resolver, opts ...Option) *Server {
	s := &Server{resolver: resolver, now: time.Now}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Handler returns the routed, middleware-wrapped http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /v1/meta", s.handleMeta)
	mux.HandleFunc("GET /v1/today", s.handleToday)
	mux.HandleFunc("GET /v1/convert", s.handleConvert)
	mux.HandleFunc("GET /v1/hijri/{yyyy}", s.handleHijriYear)
	mux.HandleFunc("GET /v1/hijri/{yyyy}/{mm}", s.handleHijriMonth)
	mux.HandleFunc("GET /v1/hijri/{yyyy}/{mm}/{dd}", s.handleHijriDay)
	mux.HandleFunc("GET /v1/gregorian/{yyyy}", s.handleGregorianYear)
	mux.HandleFunc("GET /v1/gregorian/{yyyy}/{mm}", s.handleGregorianMonth)
	mux.HandleFunc("GET /v1/overrides", s.handleOverrides)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)

	// Files a browser asks for on its own. They are not part of the API: not
	// in the index, not in openapi.json.
	mux.HandleFunc("GET /favicon.ico", assetHandler("image/x-icon", faviconICO))
	mux.HandleFunc("GET /favicon.svg", assetHandler("image/svg+xml", faviconSVG))
	mux.HandleFunc("GET /apple-touch-icon.png", assetHandler("image/png", appleTouchIcon))
	mux.HandleFunc("GET /robots.txt", assetHandler("text/plain; charset=utf-8", []byte(robotsTXT)))

	// Catch-all: JSON envelope for unknown routes, 405 for non-GET methods.
	// (OPTIONS is answered earlier by corsMiddleware.)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD, OPTIONS")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed",
				"only GET, HEAD and OPTIONS are supported", "")
			return
		}
		writeError(w, http.StatusNotFound, "not_found", "no such route", "")
	})

	return chain(mux, loggingMiddleware, recoverMiddleware, securityHeaders, corsMiddleware, canonicalURL)
}
