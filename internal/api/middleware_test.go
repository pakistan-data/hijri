package api

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecoverMiddleware(t *testing.T) {
	h := chain(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }),
		loggingMiddleware, recoverMiddleware,
	)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal"`) {
		t.Errorf("got %d %q, want 500 with the JSON envelope", rec.Code, rec.Body.String())
	}
}

// A panic after the handler has started writing must not append a JSON
// envelope to the partial body.
func TestRecoverAfterPartialWrite(t *testing.T) {
	h := chain(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("partial"))
			panic("boom")
		}),
		loggingMiddleware, recoverMiddleware,
	)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Body.String() != "partial" {
		t.Errorf("body = %q, want it left untouched", rec.Body.String())
	}
}

// http.ErrAbortHandler is a deliberate abort, so it must reach
// net/http instead of being turned into a 500.
func TestRecoverRepanicsAbortHandler(t *testing.T) {
	h := chain(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }),
		loggingMiddleware, recoverMiddleware,
	)
	defer func() {
		err, ok := recover().(error)
		if !ok || !errors.Is(err, http.ErrAbortHandler) {
			t.Errorf("recovered %v, want http.ErrAbortHandler to be re-panicked", err)
		}
	}()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	t.Errorf("handler returned (status %d); the abort must propagate", rec.Code)
}

// Healthy probes are logged at debug level, everything else, including
// a failing probe, at info.
func TestLoggingQuietForHealthyProbes(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil))) // info and above
	defer slog.SetDefault(prev)

	h := loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("down") {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	for _, path := range []string{"/healthz", "/readyz", "/readyz?down=1", "/v1/meta"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	log := buf.String()
	for path, want := range map[string]bool{
		"path=/healthz": false, // healthy probe: silent
		"path=/v1/meta": true,  // real traffic
		"status=503":    true,  // a failing probe is still logged
	} {
		if got := strings.Contains(log, path); got != want {
			t.Errorf("log contains %q = %v, want %v\n%s", path, got, want, log)
		}
	}
	if n := strings.Count(log, "path=/readyz"); n != 1 {
		t.Errorf("logged %d /readyz line(s), want only the failing one\n%s", n, log)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	want := map[string]string{
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		"Referrer-Policy":         "no-referrer",
		"X-Frame-Options":         "DENY",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}
