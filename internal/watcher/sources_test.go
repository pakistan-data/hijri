package watcher

import (
	"strings"
	"testing"

	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

func TestBuildSources(t *testing.T) {
	cfg := &Config{Feeds: []Feed{{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true}}}
	got := BuildSources(cfg, overrides.HijriMonth{Year: 1448, Month: 7})

	google, direct := 0, 0
	for _, f := range got {
		if strings.Contains(f.URL, "news.google.com") {
			google++
			if strings.Contains(f.URL, "ur-PK") {
				t.Errorf("Urdu feed must not be built: %s", f.URL)
			}
			if !strings.Contains(f.URL, "when%3A3d") {
				t.Errorf("missing when:3d window: %s", f.URL)
			}
		} else {
			direct++
		}
	}
	if want := len(hijri.MonthQueryNames(7)) + 1; google != want {
		t.Errorf("google feeds = %d, want %d (one per query name + committee)", google, want)
	}
	if direct != 1 {
		t.Errorf("direct feeds = %d, want 1", direct)
	}
}
