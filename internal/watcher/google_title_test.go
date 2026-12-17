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
