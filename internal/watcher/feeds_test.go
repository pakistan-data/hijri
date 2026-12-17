package watcher

import (
	"net/url"
	"testing"
)

// The shipped feeds.yaml must load under the watcher's own strict rules, and
// each feed's publisher must resolve to the same identity as its URL's host.
// Otherwise a typo (or an unaliased name) would make one outlet count as two
// sources, or a direct feed and its Google News twin look independent.
func TestShippedFeedsHaveCanonicalPublishers(t *testing.T) {
	cfg, err := LoadConfig("../../feeds.yaml")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range cfg.Feeds {
		if seen[f.URL] {
			t.Errorf("duplicate feed URL %s", f.URL)
		}
		seen[f.URL] = true

		u, err := url.Parse(f.URL)
		if err != nil {
			t.Errorf("%s: %v", f.URL, err)
			continue
		}
		pub, host := CanonicalPublisher(f.Publisher), CanonicalPublisher(u.Hostname())
		if pub != host {
			t.Errorf("%s: publisher %q resolves to %q, but the host resolves to %q",
				f.URL, f.Publisher, pub, host)
		}
	}
}
