package watcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPFetcher(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ok" || r.Header.Get("User-Agent") == "" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("<rss/>"))
	}))
	defer srv.Close()

	f := NewHTTPFetcher()
	body, err := f.Fetch(context.Background(), srv.URL+"/ok")
	if err != nil || string(body) != "<rss/>" {
		t.Fatalf("Fetch = %q, %v", body, err)
	}
	if _, err := f.Fetch(context.Background(), srv.URL+"/missing"); err == nil {
		t.Error("a 404 must be an error")
	}
}

// A feed must not be redirected to plain HTTP.
func TestHTTPFetcherRefusesHTTPRedirect(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<rss/>"))
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL, http.StatusFound)
	}))
	defer secure.Close()

	f := NewHTTPFetcher()
	f.Client.Transport = secure.Client().Transport // trust the test certificate only
	if _, err := f.Fetch(context.Background(), secure.URL); err == nil {
		t.Fatal("a redirect to http must be refused")
	}
}

// An oversized feed is an error, never a silently shortened one.
func TestHTTPFetcherRejectsOversizedFeed(t *testing.T) {
	var size int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, size))
	}))
	defer srv.Close()
	f := NewHTTPFetcher()

	size = maxFeedBytes
	if body, err := f.Fetch(context.Background(), srv.URL); err != nil || len(body) != maxFeedBytes {
		t.Fatalf("a feed of exactly the cap: %d bytes, %v", len(body), err)
	}
	size = maxFeedBytes + 1
	if _, err := f.Fetch(context.Background(), srv.URL); err == nil {
		t.Fatal("a feed over the cap must be an error")
	}
}

func TestHTTPFetcherUserAgentCarriesTheVersion(t *testing.T) {
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got <- r.UserAgent()
	}))
	defer srv.Close()
	f := NewHTTPFetcher()
	f.Version = "v1.2.3"
	if _, err := f.Fetch(context.Background(), srv.URL); err != nil {
		t.Fatal(err)
	}
	if ua := <-got; !strings.HasPrefix(ua, "hijri-api-watcher/v1.2.3 ") {
		t.Errorf("User-Agent = %q", ua)
	}
}
