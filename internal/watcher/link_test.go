package watcher

import (
	"testing"

	"github.com/mmcdole/gofeed"
)

func TestIsGoogleLink(t *testing.T) {
	for link, want := range map[string]bool{
		"https://news.google.com/rss/articles/x":          true,
		"https://NEWS.GOOGLE.COM/rss/articles/x":          true,
		"http://news.google.com/rss/articles/x":           true,
		"https://www.dawn.com/news/news.google.com/story": false,
		"https://evil.example/news.google.com/rss/x":      false,
		"https://news.google.com.evil.example/rss/x":      false,
		"https://news.google.com@evil.example/rss/x":      false,
		"not a url": false,
	} {
		if got := isGoogleLink(link); got != want {
			t.Errorf("isGoogleLink(%q) = %v, want %v", link, got, want)
		}
	}
}

// A direct link whose path mentions Google News is not a Google News item:
// its summary is evidence and its " - Outlet" suffix is part of the headline.
func TestExtractDirectLinkMentioningGoogleNews(t *testing.T) {
	it := Item{Publisher: "Dawn", Link: "https://dawn.example/news.google.com/story",
		Title:   "Rajab moon: committee statement",
		Summary: "Ruet-e-Hilal Committee says first Rajab on December 11."}
	got := Extract([]Item{it}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("got %+v, want one sighting for %s", got, d11)
	}
}

func TestExtractPublisherIgnoresTitleSuffixOnDirectLink(t *testing.T) {
	if got := extractPublisher(&gofeed.Item{Link: "https://dawn.example/news.google.com/x", Title: "Moon sighted - Other Outlet"}, "Dawn"); got != "Dawn" {
		t.Errorf("extractPublisher on direct link = %q, want feed publisher", got)
	}
}
