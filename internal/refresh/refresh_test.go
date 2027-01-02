package refresh

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// Inline fixture: this test must not depend on the real, growing overrides.json.
const baseFixture = `{
  "1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1", "https://b.example/2"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://c.example/3", "https://d.example/4"]}
}`

func TestOnce(t *testing.T) {
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	resolver := hijri.NewResolver(base, nil)

	var doc map[string]any
	if err := json.Unmarshal([]byte(baseFixture), &doc); err != nil {
		t.Fatal(err)
	}
	withRajab := func(date string, sources ...string) []byte {
		doc["1448-07-01"] = map[string]any{"date": date, "sources": sources}
		b, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	body := withRajab("2026-12-11", "https://e.example/5", "https://f.example/6")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	r := New(srv.URL, resolver)
	r.client = srv.Client()
	ctx := context.Background()
	latestMonth := func() int { l, _ := resolver.Latest(); return l.Hijri.Month }

	if err := r.Once(ctx); err != nil {
		t.Fatalf("good update: %v", err)
	}
	if latestMonth() != 7 {
		t.Fatalf("latest month = %d, want 7", latestMonth())
	}

	body = withRajab("2026-12-12", "https://news.google.com/rss/articles/x", "https://f.example/6")
	if err := r.Once(ctx); err == nil {
		t.Error("google redirect sources must be rejected")
	}

	body = withRajab("2026-12-12", "https://e.example/5", "https://f.example/6")
	if err := r.Once(ctx); err != nil {
		t.Fatalf("same-month correction must be accepted: %v", err)
	}
	if l, _ := resolver.Latest(); l.Start.Day != 12 {
		t.Errorf("latest start = %s, want 2026-12-12", l.Start)
	}

	body = []byte(`{`)
	if err := r.Once(ctx); err == nil {
		t.Error("invalid JSON must be rejected")
	}

	body = []byte(baseFixture)
	if err := r.Once(ctx); err == nil {
		t.Error("roll back must be refused")
	}

	delete(doc, "1448-05-01")
	body = withRajab("2026-12-12", "https://e.example/5", "https://f.example/6")
	if err := r.Once(ctx); err == nil {
		t.Error("dropping an existing month must be refused")
	}
	if latestMonth() != 7 {
		t.Errorf("latest = %d after rejected updates, want 7", latestMonth())
	}
}

func TestRedact(t *testing.T) {
	got := Redact("https://user:pw@raw.example/x/overrides.json?token=SECRET#frag")
	if got != "https://raw.example/x/overrides.json" {
		t.Errorf("Redact = %q", got)
	}
	if got := Redact("://bad"); got != "(unparseable url)" {
		t.Errorf("Redact(bad) = %q", got)
	}
}

func TestOnceDoesNotLeakURL(t *testing.T) {
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	r := New("https://127.0.0.1:1/x?token=SECRET", hijri.NewResolver(base, nil))
	err = r.Once(context.Background())
	if err == nil {
		t.Fatal("want a connection error")
	}
	if strings.Contains(err.Error(), "SECRET") {
		t.Errorf("error leaks the URL: %v", err)
	}
}

// Every way a remote file can be refused or ignored leaves the
// current data untouched.
func TestOnceLeavesDataUntouched(t *testing.T) {
	newResolver := func(t *testing.T) *hijri.Resolver {
		t.Helper()
		base, err := overrides.Parse([]byte(baseFixture))
		if err != nil {
			t.Fatal(err)
		}
		return hijri.NewResolver(base, nil)
	}
	serve := func(h http.HandlerFunc) (*Refresher, *hijri.Resolver, func()) {
		srv := httptest.NewTLSServer(h)
		res := newResolver(t)
		r := New(srv.URL, res)
		r.client.Transport = srv.Client().Transport // keep CheckRedirect, trust the test cert
		return r, res, srv.Close
	}

	t.Run("non-200", func(t *testing.T) {
		r, res, done := serve(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		defer done()
		before := res.Raw()
		if err := r.Once(context.Background()); err == nil {
			t.Error("a 500 must be an error")
		}
		if string(res.Raw()) != string(before) {
			t.Error("data changed after a 500")
		}
	})

	// Auth and lookup failures must name the variables to check, so an
	// expired token is diagnosable from the "overrides refresh failed" log line.
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		t.Run(fmt.Sprintf("%d names the token", code), func(t *testing.T) {
			r, res, done := serve(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
			defer done()
			before := res.Raw()
			err := r.Once(context.Background())
			if err == nil || !strings.Contains(err.Error(), "OVERRIDES_TOKEN") ||
				!strings.Contains(err.Error(), "OVERRIDES_URL") {
				t.Errorf("err = %v, want a hint naming OVERRIDES_URL and OVERRIDES_TOKEN", err)
			}
			if string(res.Raw()) != string(before) {
				t.Errorf("data changed after a %d", code)
			}
		})
	}

	t.Run("500 carries no token hint", func(t *testing.T) {
		r, _, done := serve(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		defer done()
		if err := r.Once(context.Background()); err == nil || strings.Contains(err.Error(), "OVERRIDES_TOKEN") {
			t.Errorf("err = %v, want a plain status error without the token hint", err)
		}
	})

	t.Run("304", func(t *testing.T) {
		r, _, done := serve(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotModified) })
		defer done()
		if err := r.Once(context.Background()); err != nil {
			t.Errorf("304 is not an error: %v", err)
		}
	})

	t.Run("over 1 MiB", func(t *testing.T) {
		r, res, done := serve(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"pad":"` + strings.Repeat("x", 1<<20) + `"}`))
		})
		defer done()
		before := res.Raw()
		err := r.Once(context.Background())
		if err == nil || !strings.Contains(err.Error(), "exceed") {
			t.Errorf("err = %v, want an explicit size error", err)
		}
		if string(res.Raw()) != string(before) {
			t.Error("data changed after an oversized body")
		}
	})

	t.Run("redirect with bearer to another host", func(t *testing.T) {
		target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotModified)
		}))
		defer target.Close()
		r, res, done := serve(func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, target.URL, http.StatusFound)
		})
		defer done()
		r = r.WithBearer("s3cr3t-value")
		r.bearerHost = strings.TrimPrefix(r.url, "https://")
		before := res.Raw()
		err := r.Once(context.Background())
		if err == nil || !strings.Contains(err.Error(), "refusing redirect") {
			t.Errorf("err = %v, want a refusal for a redirect away from the bearer host", err)
		}
		if strings.Contains(err.Error(), "s3cr3t-value") {
			t.Errorf("error leaks the token: %v", err)
		}
		if string(res.Raw()) != string(before) {
			t.Error("data changed after a refused redirect")
		}
	})

	t.Run("redirect to http", func(t *testing.T) {
		plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(baseFixture))
		}))
		defer plain.Close()
		r, _, done := serve(func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, plain.URL, http.StatusFound)
		})
		defer done()
		if err := r.Once(context.Background()); err == nil {
			t.Error("a redirect to http must be refused")
		}
	})
}

func TestOnceSendsBearer(t *testing.T) {
	ch := make(chan string, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ch <- r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	r := New(srv.URL, hijri.NewResolver(base, nil)).WithBearer("tok")
	r.client.Transport = srv.Client().Transport
	r.bearerHost = strings.TrimPrefix(srv.URL, "https://") // the test server stands in for api.github.com
	if err := r.Once(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := <-ch; got != "Bearer tok" {
		t.Errorf("Authorization = %q", got)
	}
}

// An older month cannot be rewritten, even when the file is otherwise
// valid and contiguous (here 1448-05 moves a day later and 1448-07 is added).
func TestOnceRefusesOlderMonthRewrite(t *testing.T) {
	const rewritten = `{
  "1448-05-01": {"date": "2026-10-14", "sources": ["https://a.example/1", "https://b.example/2"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://c.example/3", "https://d.example/4"]},
  "1448-07-01": {"date": "2026-12-11", "sources": ["https://e.example/5", "https://f.example/6"]}
}`
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	resolver := hijri.NewResolver(base, nil)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(rewritten))
	}))
	defer srv.Close()
	r := New(srv.URL, resolver)
	r.client.Transport = srv.Client().Transport

	before := resolver.Raw()
	err = r.Once(context.Background())
	if err == nil || !strings.Contains(err.Error(), "rewrite 1448-05") {
		t.Fatalf("err = %v, want a refusal naming 1448-05", err)
	}
	if string(resolver.Raw()) != string(before) {
		t.Error("data changed after a refused rewrite")
	}
}

// OVERRIDES_TOKEN is only sent to api.github.com. Any other host is
// refused before a request is made, and the token never appears in the error.
func TestOnceRefusesToSendBearerToOtherHosts(t *testing.T) {
	hit := make(chan struct{}, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hit <- struct{}{}
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	r := New(srv.URL, hijri.NewResolver(base, nil)).WithBearer("s3cr3t-value")
	r.client.Transport = srv.Client().Transport

	err = r.Once(context.Background())
	if err == nil || !strings.Contains(err.Error(), "OVERRIDES_TOKEN") || !strings.Contains(err.Error(), "OVERRIDES_URL") {
		t.Fatalf("err = %v, want a refusal naming OVERRIDES_TOKEN and OVERRIDES_URL", err)
	}
	if strings.Contains(err.Error(), "s3cr3t-value") {
		t.Errorf("error leaks the token: %v", err)
	}
	select {
	case <-hit:
		t.Error("a request was sent even though the token must not go to this host")
	default:
	}
}

// A 200 without an ETag must not clear the validator already known.
func TestOncePreservesETagWhenHeaderMissing(t *testing.T) {
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	var gotIfNoneMatch string
	calls := 0
	r := New("https://overrides.invalid/overrides.json", hijri.NewResolver(base, nil))
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		gotIfNoneMatch = req.Header.Get("If-None-Match")
		h := http.Header{}
		if calls == 1 {
			h.Set("ETag", `"v1"`)
		}
		return &http.Response{
			StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(strings.NewReader(baseFixture)),
		}, nil
	})
	ctx := context.Background()
	if err := r.Once(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Once(ctx); err != nil {
		t.Fatal(err)
	}
	if gotIfNoneMatch != `"v1"` {
		t.Errorf("second request If-None-Match = %q, want %q", gotIfNoneMatch, `"v1"`)
	}
}

// roundTripFunc stands in for the network, so these tests need no server.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// polled builds a Refresher whose every request answers with status and is
// reported on the returned channel.
func polled(t *testing.T, status int) (*Refresher, <-chan struct{}) {
	t.Helper()
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	hits := make(chan struct{}, 64)
	r := New("https://overrides.invalid/overrides.json", hijri.NewResolver(base, nil))
	r.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		select {
		case hits <- struct{}{}:
		default:
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: http.NoBody}, nil
	})
	return r, hits
}

// waitForHits runs r until it has made n requests. The timeout is far longer
// than any healthy run needs, so a slow machine cannot fail the test.
func waitForHits(t *testing.T, r *Refresher, hits <-chan struct{}, every time.Duration, n int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { r.Run(ctx, every); close(done) }()
	defer func() { cancel(); <-done }()
	timeout := time.After(30 * time.Second)
	for i := range n {
		select {
		case <-hits:
		case <-timeout:
			t.Fatalf("Run made %d request(s), want %d", i, n)
		}
	}
}

// Run does not fetch on entry. main runs Once first (bounded, before
// listening), so a second fetch here would double the startup request. With the
// context already cancelled, Run returns before its first tick, so no timing is
// involved: any request it makes is made on entry.
func TestRunDoesNotFetchOnEntry(t *testing.T) {
	r, hits := polled(t, http.StatusNotModified)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.Run(ctx, time.Hour)
	if n := len(hits); n != 0 {
		t.Errorf("Run made %d request(s) before its first tick, want 0", n)
	}
}

// The ticker still drives the poll.
func TestRunPollsOnTicker(t *testing.T) {
	r, hits := polled(t, http.StatusNotModified)
	waitForHits(t, r, hits, 20*time.Millisecond, 2)
}

// A remote file whose two sources have one owner fails the audit, so it must
// not replace the data being served.
func TestOnceRefusesSingleOwnerSources(t *testing.T) {
	const oneOwner = `{
  "1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1", "https://b.example/2"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://c.example/3", "https://d.example/4"]},
  "1448-07-01": {"date": "2026-12-11", "sources": ["https://www.app.com.pk/5", "https://www.radio.gov.pk/6"]}
}`
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	resolver := hijri.NewResolver(base, nil)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(oneOwner))
	}))
	defer srv.Close()
	r := New(srv.URL, resolver)
	r.client.Transport = srv.Client().Transport

	err = r.Once(context.Background())
	if err == nil || !strings.Contains(err.Error(), "share one owner") {
		t.Fatalf("err = %v, want a shared-owner refusal", err)
	}
	if string(resolver.Raw()) != baseFixture {
		t.Error("data changed after a refused refresh")
	}
}

// Older months' start dates are protected, but not their sources. A
// source link that rotted can be replaced at runtime; the start dates and the
// latest month must stay as they were.
func TestOnceAcceptsOlderMonthSourceChange(t *testing.T) {
	const fixed = `{
  "1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1-moved", "https://b.example/2"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://c.example/3", "https://d.example/4"]},
  "1448-07-01": {"date": "2026-12-11", "sources": ["https://e.example/5", "https://f.example/6"]}
}`
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	resolver := hijri.NewResolver(base, nil)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(fixed))
	}))
	defer srv.Close()
	r := New(srv.URL, resolver)
	r.client.Transport = srv.Client().Transport

	if err := r.Once(context.Background()); err != nil {
		t.Fatalf("a source-only change to an older month must be accepted: %v", err)
	}
	ov, ok := resolver.Lookup(1448, 5)
	if !ok || ov.Sources[0] != "https://a.example/1-moved" {
		t.Errorf("1448-05 sources = %v, want the replaced link", ov.Sources)
	}
	if l, _ := resolver.Latest(); l.Hijri.Month != 7 {
		t.Errorf("latest month = %d, want 7", l.Hijri.Month)
	}
}

// The first success, and the first one after a failure, log one
// "overrides source reachable" line; steady state stays silent.
func TestOnceLogsReachableOnceAndAfterRecovery(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(baseFixture))
	}))
	defer srv.Close()
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	r := New(srv.URL, hijri.NewResolver(base, nil))
	r.client.Transport = srv.Client().Transport

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)
	count := func() int { return strings.Count(buf.String(), "overrides source reachable") }
	ctx := context.Background()

	if err := r.Once(ctx); err == nil {
		t.Fatal("want the 500 to be an error")
	}
	if n := count(); n != 0 {
		t.Errorf("logged %d reachable line(s) after a failure, want 0", n)
	}
	fail.Store(false)
	for i := 0; i < 2; i++ {
		if err := r.Once(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(); n != 1 {
		t.Errorf("logged %d reachable line(s) after two successes, want exactly 1", n)
	}
	fail.Store(true)
	_ = r.Once(ctx)
	fail.Store(false)
	if err := r.Once(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 2 {
		t.Errorf("logged %d reachable line(s) after a recovery, want 2", n)
	}
}

// A failed refresh is retried after retryFirst, not after a full period.
func TestRunRetriesSoonAfterFailure(t *testing.T) {
	r, hits := polled(t, http.StatusInternalServerError)
	r.retryFirst = 20 * time.Millisecond
	waitForHits(t, r, hits, time.Hour, 2)
}

// The bearer host check treats an explicit default port as the same host,
// while a lookalike or a non-default port is not.
func TestBearerHostAllowedIgnoresDefaultPort(t *testing.T) {
	r := &Refresher{}
	for _, host := range []string{"api.github.com", "api.github.com:443"} {
		if !r.bearerHostAllowed(host) {
			t.Errorf("bearerHostAllowed(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"api.github.com:8443", "api.github.com.evil.example", "evil.github.com", "github.com", ""} {
		if r.bearerHostAllowed(host) {
			t.Errorf("bearerHostAllowed(%q) = true, want false", host)
		}
	}
	// A test bearer host with its own port still matches only that port.
	r.bearerHost = "127.0.0.1:1234"
	if !r.bearerHostAllowed("127.0.0.1:1234") || r.bearerHostAllowed("127.0.0.1:5678") {
		t.Error("bearerHost with a port must match only that port")
	}
}

// A token to api.github.com:443 must be sent, not refused for its port.
func TestOnceSendsBearerToGitHubWithExplicitPort(t *testing.T) {
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	var auth, accept string
	r := New("https://api.github.com:443/repos/pakistan-data/hijri/contents/internal/data/overrides.json", hijri.NewResolver(base, nil)).WithBearer("tok")
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		auth = req.Header.Get("Authorization")
		accept = req.Header.Get("Accept")
		return &http.Response{StatusCode: http.StatusNotModified, Header: http.Header{}, Body: http.NoBody}, nil
	})
	if err := r.Once(context.Background()); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer tok" {
		t.Errorf("Authorization = %q, want %q", auth, "Bearer tok")
	}
	if accept != "application/vnd.github.raw+json" {
		t.Errorf("Accept = %q, want the GitHub raw media type", accept)
	}
}

// With no current data there is no baseline to roll back from, so the
// first valid remote file is accepted as-is.
func TestOnceAcceptsFirstSetWhenCurrentEmpty(t *testing.T) {
	empty, err := overrides.Parse([]byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resolver := hijri.NewResolver(empty, nil)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(baseFixture))
	}))
	defer srv.Close()
	r := New(srv.URL, resolver)
	r.client.Transport = srv.Client().Transport

	if err := r.Once(context.Background()); err != nil {
		t.Fatalf("first set on empty current data must be accepted: %v", err)
	}
	if l, ok := resolver.Latest(); !ok || l.Hijri.Month != 6 {
		t.Errorf("Latest = %+v, %v; want 1448-06", l, ok)
	}
}

// Refresh moves the front forward only: a remote file adding a month
// before the earliest confirmed one is refused, even when it is otherwise
// valid and contiguous.
func TestOnceRefusesBackfillBeforeFirstMonth(t *testing.T) {
	const backfilled = `{
  "1448-04-01": {"date": "2026-09-14", "sources": ["https://a.example/0", "https://b.example/0"]},
  "1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1", "https://b.example/2"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://c.example/3", "https://d.example/4"]},
  "1448-07-01": {"date": "2026-12-11", "sources": ["https://e.example/5", "https://f.example/6"]}
}`
	base, err := overrides.Parse([]byte(baseFixture))
	if err != nil {
		t.Fatal(err)
	}
	resolver := hijri.NewResolver(base, nil)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(backfilled))
	}))
	defer srv.Close()
	r := New(srv.URL, resolver)
	r.client.Transport = srv.Client().Transport

	before := resolver.Raw()
	err = r.Once(context.Background())
	if err == nil || !strings.Contains(err.Error(), "backfill 1448-04") {
		t.Fatalf("err = %v, want a refusal naming the backfilled month", err)
	}
	if string(resolver.Raw()) != string(before) {
		t.Error("data changed after a refused backfill")
	}
}

// A month can be confirmed once the committee has met on day 29, one or
// two days before it starts: a 29-day month starts the day after the
// meeting, a 30-day month the day after that. Before 17:00 PKT on day
// 29 the committee has not met yet. The clocks are fixed UTC instants,
// so this also pins the UTC-to-PKT conversion in CheckAnnounced.
func TestOnceRefusesFutureAnchor(t *testing.T) {
	// 2027-01-01 13:00 UTC is 18:00 PKT on day 29 of the previous month.
	n := time.Date(2027, 1, 1, 13, 0, 0, 0, time.UTC)
	today := date.Date{Year: 2027, Month: 1, Day: 1} // in PKT
	build := func(d07 date.Date, gap int) (base, remote []byte) {
		d06, d05 := d07.AddDays(-gap), d07.AddDays(-gap-30)
		base = []byte(fmt.Sprintf(`{
  "1448-05-01": {"date": "%s", "sources": ["https://a.example/1", "https://b.example/2"]},
  "1448-06-01": {"date": "%s", "sources": ["https://c.example/3", "https://d.example/4"]}
}`, d05, d06))
		remote = []byte(fmt.Sprintf(`{
  "1448-05-01": {"date": "%s", "sources": ["https://a.example/1", "https://b.example/2"]},
  "1448-06-01": {"date": "%s", "sources": ["https://c.example/3", "https://d.example/4"]},
  "1448-07-01": {"date": "%s", "sources": ["https://e.example/5", "https://f.example/6"]}
}`, d05, d06, d07))
		return base, remote
	}
	run := func(t *testing.T, now time.Time, d07 date.Date, gap int) (*Refresher, *hijri.Resolver) {
		t.Helper()
		base, remote := build(d07, gap)
		parsed, err := overrides.Parse(base)
		if err != nil {
			t.Fatal(err)
		}
		resolver := hijri.NewResolver(parsed, nil)
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(remote)
		}))
		t.Cleanup(srv.Close)
		r := New(srv.URL, resolver)
		r.client.Transport = srv.Client().Transport
		// Pin the refresher to the fixed UTC instant, unconverted.
		r.now = func() time.Time { return now }
		return r, resolver
	}

	// A 29-day month is announced on the meeting day, the day before it starts.
	r, resolver := run(t, n, today.AddDays(1), 29)
	if err := r.Once(context.Background()); err != nil {
		t.Fatalf("a 29-day anchor starting tomorrow must be accepted: %v", err)
	}
	if l, _ := resolver.Latest(); l.Start != today.AddDays(1) {
		t.Errorf("latest start = %s, want %s", l.Start, today.AddDays(1))
	}

	// A 30-day month is announced two days before it starts.
	r, resolver = run(t, n, today.AddDays(2), 30)
	if err := r.Once(context.Background()); err != nil {
		t.Fatalf("a 30-day anchor two days ahead must be accepted: %v", err)
	}
	if l, _ := resolver.Latest(); l.Start != today.AddDays(2) {
		t.Errorf("latest start = %s, want %s", l.Start, today.AddDays(2))
	}

	// One day further out, the committee has not met yet.
	r, resolver = run(t, n, today.AddDays(3), 30)
	before := resolver.Raw()
	err := r.Once(context.Background())
	if err == nil || !strings.Contains(err.Error(), "cannot be announced before") {
		t.Fatalf("err = %v, want a refusal of the future anchor", err)
	}
	if string(resolver.Raw()) != string(before) {
		t.Error("data changed after a refused future anchor")
	}

	// Rajab 1448 starts 2026-12-11, so day 29 is 2027-01-08: a 30-day
	// Shaban starting 2027-01-10 is announced on the evening of day 29,
	// not at midnight PKT. 15:00 UTC is 20:00 PKT; 11:59 UTC is 16:59.
	r, resolver = run(t, time.Date(2027, 1, 8, 15, 0, 0, 0, time.UTC), date.Date{Year: 2027, Month: 1, Day: 10}, 30)
	if err := r.Once(context.Background()); err != nil {
		t.Fatalf("a 30-day anchor at 20:00 PKT on day 29 must be accepted: %v", err)
	}
	if l, _ := resolver.Latest(); l.Start != (date.Date{Year: 2027, Month: 1, Day: 10}) {
		t.Errorf("latest start = %s, want 2027-01-10", l.Start)
	}
	r, resolver = run(t, time.Date(2027, 1, 8, 11, 59, 0, 0, time.UTC), date.Date{Year: 2027, Month: 1, Day: 10}, 30)
	before = resolver.Raw()
	if err := r.Once(context.Background()); err == nil || !strings.Contains(err.Error(), "cannot be announced before") {
		t.Fatalf("err = %v, want a refusal before the meeting hour", err)
	}
	if string(resolver.Raw()) != string(before) {
		t.Error("data changed after a refused future anchor")
	}
}

// The retry delay doubles after every failure up to the poll period; the
// first failure after boot starts at retryFirst and the next waits twice that.
func TestNextRetryDoubles(t *testing.T) {
	const every = 15 * time.Minute
	retry := time.Minute
	var waits []time.Duration
	for range 6 {
		var wait time.Duration
		wait, retry = nextRetry(retry, every)
		waits = append(waits, wait)
	}
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, every, every}
	for i := range want {
		if waits[i] != want[i] {
			t.Fatalf("waits = %v, want %v", waits, want)
		}
	}
}
