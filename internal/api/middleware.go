package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Middleware wraps a handler.
type Middleware func(http.Handler) http.Handler

func chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// recoverMiddleware catches panics, logs them, and returns a 500 with the
// standard JSON error envelope. It runs *inside* loggingMiddleware so a
// panic still produces a request log line (with status 500).
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				slog.Error("panic in handler",
					"path", r.URL.Path, "panic", v)
				if sw, ok := w.(*statusWriter); ok && sw.wrote {
					// Headers are already out; appending a JSON envelope
					// would just corrupt the partial body.
					return
				}
				writeError(w, http.StatusInternalServerError,
					"internal", "internal server error", "")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// loggingMiddleware logs one line per request. A healthy probe (/healthz or
// /readyz answering below 400) is logged at debug level only: a platform that
// probes every few seconds would otherwise bury the lines that matter, such as
// the refresh messages. A failing probe is still logged at info.
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		level := slog.LevelInfo
		if (r.URL.Path == "/healthz" || r.URL.Path == "/readyz") && sw.status < http.StatusBadRequest {
			level = slog.LevelDebug
		}
		slog.Log(r.Context(), level, "http",
			"method", r.Method,
			"path", r.URL.Path,
			"query", r.URL.RawQuery,
			"status", sw.status,
			"dur_ms", time.Since(start).Milliseconds(),
		)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "If-None-Match")
		w.Header().Set("Access-Control-Expose-Headers", "ETag")
		w.Header().Set("Access-Control-Max-Age", "86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// securityHeaders marks every response JSON-only by default (the browser
// landing page replaces the CSP): nothing on it may be framed, scripted or
// loaded, and no Referer is sent onward. HSTS is left to the TLS terminator
// (Vercel or the CDN), which knows whether the deployment is HTTPS-only.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// statusWriter records the status code for logging.
//
// Unwrap lets http.ResponseController reach the underlying writer, which is
// how http.Flusher, http.Hijacker, etc. keep working through the middleware.
type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.status = status
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// allowedQuery lists the query keys each route accepts. Any other key, a
// repeated key, or any query on another route is a 400, so the key space of
// every cacheable URL stays finite. Health probes are exempt.
var allowedQuery = map[string][]string{
	"/v1/convert": {"from", "date"},
	"/v1/today":   {"tz"},
}

// knownRoute reports whether path names one of the API's routes (allowing any
// fixed-width value in the path parameters). Unknown paths are left to the mux
// so they get its 404/405 JSON envelope even when they carry a query string.
func knownRoute(path string) bool {
	switch path {
	case "/", "/v1/meta", "/v1/today", "/v1/convert", "/v1/overrides", "/healthz", "/readyz",
		"/favicon.ico", "/favicon.svg", "/apple-touch-icon.png", "/robots.txt":
		return true
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) < 2 || parts[0] != "v1" {
		return false
	}
	for _, p := range parts[2:] {
		if p == "" {
			return false
		}
	}
	switch parts[1] {
	case "hijri":
		return len(parts) >= 3 && len(parts) <= 5
	case "gregorian":
		return len(parts) >= 3 && len(parts) <= 4
	}
	return false
}

// canonicalURL rejects URL spellings that would be a second cache entry for
// an existing value: percent-encoded paths, "//" segments, and unknown or
// repeated query keys. Non-canonical query order or escaping on a valid query
// redirects to the canonical URL instead of answering 400. A query on "/" is
// redirected to the clean URL too, because share links add tracking parameters
// to the landing page. Dot-prefixed paths ("/.env", "/v1/./meta",
// "/.well-known/...") are not routes: they answer 404 like any unknown path,
// before ServeMux can clean a "/." segment with a 301 and an HTML body.
func canonicalURL(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A wrong method is a 405 from the mux even when the query is invalid;
		// method validation comes before parameter validation.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		// RawPath is set only when the encoded path differs from the default
		// encoding of Path, so every canonical route has RawPath == "".
		if r.URL.RawPath != "" || strings.Contains(r.URL.Path, "//") {
			writeError(w, http.StatusBadRequest, "bad_path", "path is not in canonical form", "")
			return
		}
		if strings.Contains(r.URL.Path, "/.") {
			writeError(w, http.StatusNotFound, "not_found", "no such route", "")
			return
		}
		if (r.URL.RawQuery != "" || r.URL.ForceQuery) && r.URL.Path != "/healthz" && r.URL.Path != "/readyz" {
			if !knownRoute(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			if r.URL.Path == "/" {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, "/", http.StatusFound)
				return
			}
			// ParseQuery skips empty segments, so "?&", "a=b&" and a bare "?"
			// would each be one more spelling of the same query.
			rq := r.URL.RawQuery
			if r.URL.ForceQuery || strings.HasPrefix(rq, "&") || strings.HasSuffix(rq, "&") || strings.Contains(rq, "&&") {
				writeError(w, http.StatusBadRequest, "bad_param", "malformed query string", "")
				return
			}
			q, err := url.ParseQuery(rq)
			if err != nil {
				writeError(w, http.StatusBadRequest, "bad_param", "malformed query string", "")
				return
			}
			allowed := allowedQuery[r.URL.Path]
			for k, v := range q {
				if len(v) != 1 || !slices.Contains(allowed, k) {
					writeError(w, http.StatusBadRequest, "bad_param",
						"unsupported or repeated query parameter", k)
					return
				}
			}
			// A request that fails input validation gets a no-store error from
			// the handler, so it cannot occupy a cache entry; let the handler
			// report its specific error instead of rewriting it as bad_param.
			// Equivalent spellings of a valid query redirect to the canonical
			// URL, so clients that percent-encode "/" or reorder parameters
			// still work while sharing one cache entry.
			if maySucceed(r.URL.Path, q) {
				if canonical := canonicalQuery(allowed, q); rq != canonical {
					w.Header().Set("Cache-Control", "no-store")
					http.Redirect(w, r, r.URL.Path+"?"+canonical, http.StatusPermanentRedirect)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// maySucceed reports whether the query values on path are syntactically valid
// enough to reach a cacheable response. It mirrors the handlers' cheap input
// checks and is only used to decide whether the query spelling matters.
func maySucceed(path string, q url.Values) bool {
	switch path {
	case "/v1/convert":
		from, dateStr := q.Get("from"), q.Get("date")
		if from != "gregorian" && from != "hijri" {
			return false
		}
		_, _, _, err := parseYMD(dateStr)
		return err == nil
	case "/v1/today":
		if !q.Has("tz") {
			return false
		}
		return plausibleZoneName(q.Get("tz"))
	default:
		return false
	}
}

// canonicalQuery spells a query with the route's keys in their declared order
// and values in one canonical escaping, so equivalent spellings share one URL.
func canonicalQuery(keys []string, q url.Values) string {
	var b strings.Builder
	for _, k := range keys {
		v, ok := q[k]
		if !ok {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(canonicalQueryValue(v[0]))
	}
	return b.String()
}

// canonicalQueryValue leaves "/" literal, matching documented zone names such
// as Asia/Karachi; url.QueryEscape would spell it %2F.
func canonicalQueryValue(v string) string {
	return strings.ReplaceAll(url.QueryEscape(v), "%2F", "/")
}
