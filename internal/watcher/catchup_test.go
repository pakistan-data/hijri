package watcher

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type fetchFunc func(url string) ([]byte, error)

func (f fetchFunc) Fetch(_ context.Context, u string) ([]byte, error) { return f(u) }

// feedsAt serves the two configured feeds with a sighting article, and an empty
// result for every Google News query, which it also records.
func feedsAt(queries *[]string) Fetcher {
	var mu sync.Mutex
	return fetchFunc(func(u string) ([]byte, error) {
		switch u {
		case "https://a.example/feed":
			return fixture("a", "https://a.example/article"), nil
		case "https://b.example/feed":
			return fixture("b", "https://b.example/article"), nil
		case "https://a.example/article", "https://b.example/article":
			// Body enrichment fetches article URLs; they are not searches.
			return []byte(`<rss version="2.0"><channel><title>a</title></channel></rss>`), nil
		}
		parsed, err := url.Parse(u)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		defer mu.Unlock()
		*queries = append(*queries, parsed.Query().Get("q"))
		return []byte(`<rss version="2.0"><channel><title>q</title></channel></rss>`), nil
	})
}

// The fixture set's newest month is 1448-06 (2026-11-12), so the watch for
// 1448-07 ends with 14 December. The fixture articles are dated 10 December.
func TestRunCatchesUpAfterAMissedMonth(t *testing.T) {
	var queries []string
	w := NewWatcher(twoFeedConfig(), feedsAt(&queries))
	res, err := w.Run(context.Background(), testSet(t), time.Date(2026, 12, 20, 10, 0, 0, 0, pktLoc))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "proposed" || !res.CatchUp || res.Agreement == nil {
		t.Fatalf("status = %q, catch_up = %v; want a catch-up proposal", res.Status, res.CatchUp)
	}
	if got := res.Agreement.Date.String(); got != "2026-12-11" {
		t.Errorf("date = %s, want 2026-12-11", got)
	}
	if !strings.Contains(res.PRBody(), "Catch-up run") {
		t.Error("the pull request must say it is a catch-up run")
	}
	if len(queries) == 0 {
		t.Fatal("no Google News search was made")
	}
	for _, q := range queries {
		if !strings.Contains(q, "after:2026-12-09 before:2026-12-16") || strings.Contains(q, "when:") {
			t.Errorf("query %q does not search the missed announcement's days", q)
		}
	}
}

// An overdue run keeps the whole announcement window when filtering
// items, so its Google News queries must cover it too: the recent search
// would drop day-29 reports from the queries 72 hours after they were
// published, before catch-up starts. The due run keeps the recent search —
// the window search is for watches the window has moved past.
func TestRunOverdueSearchesTheAnnouncementWindow(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	f := fetchFunc(func(u string) ([]byte, error) {
		switch u {
		case "https://a.example/feed":
			return noise("a", "https://a.example/article"), nil
		case "https://b.example/feed":
			return noise("b", "https://b.example/article"), nil
		}
		parsed, err := url.Parse(u)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		defer mu.Unlock()
		queries = append(queries, parsed.Query().Get("q"))
		return []byte(`<rss version="2.0"><channel><title>q</title></channel></rss>`), nil
	})
	w := NewWatcher(twoFeedConfig(), f)

	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "no-announcement" {
		t.Fatalf("due run: status = %q, want no-announcement", res.Status)
	}
	if len(queries) == 0 {
		t.Fatal("due run: no Google News search was made")
	}
	for _, q := range queries {
		if !strings.Contains(q, "when:3d") {
			t.Errorf("due run: query %q does not use the recent search", q)
		}
	}

	queries = nil
	res, err = w.Run(context.Background(), testSet(t), overdueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "overdue" || res.CatchUp {
		t.Fatalf("overdue run: status = %q, catch_up = %v; want overdue without catch-up",
			res.Status, res.CatchUp)
	}
	if len(queries) == 0 {
		t.Fatal("overdue run: no Google News search was made")
	}
	for _, q := range queries {
		if !strings.Contains(q, "after:2026-12-09 before:2026-12-16") || strings.Contains(q, "when:") {
			t.Errorf("overdue run: query %q does not search the announcement window", q)
		}
	}
}

// A missed run must not pick up a later year's article with the same
// month-day: the catch-up window's fixed end excludes it even when the
// run happens shortly after it was published.
func TestRunCatchUpIgnoresNextYearsNews(t *testing.T) {
	nextYear := func(link string) []byte {
		return []byte(strings.ReplaceAll(string(fixture("x", link)), "10 Dec 2026", "10 Dec 2027"))
	}
	w := NewWatcher(twoFeedConfig(), fetchFunc(func(u string) ([]byte, error) { return nextYear(u), nil }))
	res, err := w.Run(context.Background(), testSet(t), time.Date(2027, 12, 10, 18, 0, 0, 0, pktLoc))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status == "proposed" || !res.CatchUp || res.ExcludedItems != len(res.Items) {
		t.Errorf("status = %q, catch_up = %v, excluded %d of %d; want every item excluded",
			res.Status, res.CatchUp, res.ExcludedItems, len(res.Items))
	}
}

// Only news from the missed window counts: the date patterns carry no year, so
// an article from another time must not be able to match.
func TestRunCatchUpIgnoresNewsOutsideTheWindow(t *testing.T) {
	stale := func(link string) []byte {
		return []byte(strings.ReplaceAll(string(fixture("x", link)), "10 Dec 2026", "10 Dec 2025"))
	}
	w := NewWatcher(twoFeedConfig(), fetchFunc(func(u string) ([]byte, error) {
		return stale(u), nil
	}))
	res, err := w.Run(context.Background(), testSet(t), time.Date(2027, 2, 1, 10, 0, 0, 0, pktLoc))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status == "proposed" || !res.CatchUp || res.ExcludedItems != len(res.Items) {
		t.Errorf("status = %q, excluded %d of %d; want every item excluded",
			res.Status, res.ExcludedItems, len(res.Items))
	}
}

func TestCatchUpStartsWhenTheWatchEnds(t *testing.T) {
	set := testSet(t)
	for _, c := range []struct {
		now     time.Time
		catchUp bool
	}{
		{time.Date(2026, 12, 14, 23, 59, 0, 0, pktLoc), false},
		{time.Date(2026, 12, 15, 0, 0, 0, 0, pktLoc), true},
	} {
		res, err := NewWatcher(twoFeedConfig(), mockFetcher{}).Run(context.Background(), set, c.now)
		if err != nil {
			t.Fatal(err)
		}
		if res.CatchUp != c.catchUp || res.Status != "overdue" {
			t.Errorf("%s: status = %q, catch_up = %v; want overdue, %v", c.now, res.Status, res.CatchUp, c.catchUp)
		}
	}
}

func TestGoogleNewsCanBeSwitchedOff(t *testing.T) {
	c, err := LoadConfig(writeConfig(t, "google_news: false\nfeeds:\n"+oneFeed))
	if err != nil {
		t.Fatal(err)
	}
	if got := BuildSources(c, rajab); len(got) != 1 || strings.Contains(got[0].URL, "news.google.com") {
		t.Errorf("sources = %v, want the one configured feed", got)
	}
	if _, err := LoadConfig(writeConfig(t, "google_news: false\nfeeds:\n"+oneFeed+"    enabled: false\n")); err == nil {
		t.Error("nothing to read must be an error")
	}
	def, err := LoadConfig(writeConfig(t, "feeds:\n"+oneFeed))
	if err != nil {
		t.Fatal(err)
	}
	if !def.UsesGoogleNews() {
		t.Error("google_news must default to true")
	}
}
