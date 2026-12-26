package watcher

import (
	"testing"

	"github.com/mmcdole/gofeed"
)

func TestSplitGoogleTitle(t *testing.T) {
	long := "Rajab moon sighted - first Rajab on Friday as the committee announces"
	for _, c := range []struct{ in, headline, outlet string }{
		{"Rajab moon sighted in Pakistan - Dawn", "Rajab moon sighted in Pakistan", "Dawn"},
		{"Rajab moon sighted - 24 News HD", "Rajab moon sighted", "24 News HD"},
		{long, long, ""}, // 8 words: not an outlet
		{"Rajab moon sighted - Friday, Dec 11", "Rajab moon sighted - Friday, Dec 11", ""}, // punctuation
		{"Rajab moon sighted", "Rajab moon sighted", ""},
	} {
		h, o := splitGoogleTitle(c.in)
		if h != c.headline || o != c.outlet {
			t.Errorf("splitGoogleTitle(%q) = (%q, %q), want (%q, %q)", c.in, h, o, c.headline, c.outlet)
		}
	}
}

func TestExtractPublisherUsesSameSplit(t *testing.T) {
	g := "https://news.google.com/rss/articles/x"
	for title, want := range map[string]string{
		"Rajab moon sighted - Dawn": "Dawn",
		"Rajab moon sighted - first Rajab on Friday as the committee announces": "Google News",
		"Rajab moon sighted": "Google News",
	} {
		got := extractPublisher(&gofeed.Item{Link: g, Title: title}, "Google News (EN)")
		if got != want {
			t.Errorf("extractPublisher(%q) = %q, want %q", title, got, want)
		}
	}
}

// A Google News feed normally links through news.google.com, but a direct
// publisher URL in that feed still carries a "Headline - Outlet" title. The
// feed label identifies it as Google News, so the outlet suffix must win over
// the feed publisher.
func TestExtractPublisherGoogleFeedWithDirectLink(t *testing.T) {
	direct := "https://www.dawn.com/news/1"
	cases := []struct {
		name, link, feedPublisher, title, want string
	}{
		{"direct link in Google feed with outlet", direct, "Google News (EN)", "Rajab moon sighted in Pakistan - Dawn", "Dawn"},
		// The title suffix heuristic fails, but the direct link's host
		// names the outlet unambiguously, so it is used instead of
		// discarding the item as an aggregator.
		{"direct link in Google feed without outlet", direct, "Google News (UR)", "Rajab moon sighted in Pakistan", "dawn.com"},
		{"ordinary feed keeps feed publisher", direct, "dawn.com", "Rajab moon sighted in Pakistan - Other Outlet", "dawn.com"},
		{"Google link in ordinary feed uses outlet", "https://news.google.com/rss/articles/x", "dawn.com", "Rajab moon sighted in Pakistan - Other Outlet", "Other Outlet"},
		{"lookalike link is not a Google link", "https://example.com/news.google.com/article", "dawn.com", "Rajab moon sighted in Pakistan - Other Outlet", "dawn.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := extractPublisher(&gofeed.Item{Link: c.link, Title: c.title}, c.feedPublisher)
			if got != c.want {
				t.Errorf("extractPublisher(%q, %q) = %q, want %q", c.title, c.link, got, c.want)
			}
		})
	}
}
