package watcher

import "testing"

// Only the exact Google News labels and language variants configured in
// feeds.yaml count as an aggregator; a real outlet whose name merely starts
// with those words must remain its own source.
func TestIsAggregator(t *testing.T) {
	cases := []struct {
		pub  string
		want bool
	}{
		{"", true},
		{"news.google.com", true},
		{"google news", true},
		{"google news (en)", true},
		{"google news (ur)", true},
		{"google news (en) extra", false},
		{"google news.com", false},
		{"google news network", false},
		{"dawn.com", false},
	}
	for _, c := range cases {
		if got := isAggregator(c.pub); got != c.want {
			t.Errorf("isAggregator(%q) = %v, want %v", c.pub, got, c.want)
		}
	}
	if !isAggregator(CanonicalPublisher("Google News (EN)")) {
		t.Error("the configured Google News feed label must canonicalize to an aggregator")
	}
}
