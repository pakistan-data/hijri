package data

import (
	"net/url"
	"os"
	"regexp"
	"testing"

	"github.com/pakistan-data/hijri/internal/audit"
	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/overrides"
)

func TestOverridesParse(t *testing.T) {
	s, err := overrides.Parse(OverridesJSON())
	if err != nil {
		t.Fatalf("embedded overrides are invalid: %v", err)
	}

	first, _ := s.First()
	last, _ := s.Latest()
	t.Logf("entries: %d", s.Len())
	t.Logf("range:   %s (%s)  →  %s (%s)", first.Hijri, first.Start, last.Hijri, last.Start)

	var complete int
	entries := s.Entries()
	for i := 0; i+1 < len(entries); i++ {
		months := (entries[i+1].Hijri.Year*12 + entries[i+1].Hijri.Month) -
			(entries[i].Hijri.Year*12 + entries[i].Hijri.Month)
		if months == 1 {
			complete++
		}
	}
	t.Logf("complete months (start and successor confirmed): %d", complete)

	// The backfill is 25 months and the data only grows, so fewer means
	// truncation. The floor is fixed; new months don't touch it.
	const minEntries = 25
	if s.Len() < minEntries {
		t.Errorf("expected at least %d entries, got %d", minEntries, s.Len())
	}
	if backfillStart := (date.Date{Year: 2025, Month: 1, Day: 2}); backfillStart.Less(first.Start) {
		t.Errorf("first anchor starts %s, want %s or earlier (the 1446-07 backfill)", first.Start, backfillStart)
	}
}

var previewSlug = regexp.MustCompile(`(?i)meeting|underway|meets-for|to-meet|will-meet`)

func loadReviews(t *testing.T) SourceReviews {
	t.Helper()
	raw, err := os.ReadFile("source_reviews.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseSourceReviews(raw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestOverridesContinuity is separate from TestOverridesIntegrity because the
// watcher's draft pull requests must pass it before the source audit can pass.
func TestOverridesContinuity(t *testing.T) {
	s, err := overrides.Parse(OverridesJSON())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	entries := s.Entries()
	for i := 1; i < len(entries); i++ {
		days := entries[i].Start.ToJDN() - entries[i-1].Start.ToJDN()
		if days < 29 || days > 30 {
			t.Errorf("%s → %s: %d days between anchors, want 29-30",
				entries[i-1].Hijri, entries[i].Hijri, days)
		}
	}
}

func TestOverridesIntegrity(t *testing.T) {
	s, err := overrides.Parse(OverridesJSON())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	entries := s.Entries()
	reviews := loadReviews(t)

	for _, err := range audit.Check(s) {
		t.Error(err)
	}

	for _, e := range entries {
		for _, src := range e.Sources {
			u, err := url.Parse(src)
			if err != nil {
				t.Errorf("%s: bad source URL %q: %v", e.Hijri, src, err)
				continue
			}
			if previewSlug.MatchString(u.Path) && reviews.PreviewSlugs[src] == "" {
				t.Errorf("%s: %s looks like a preview; open it, and if the article confirms "+
					"the start date, add the URL to preview_slugs in source_reviews.json", e.Hijri, src)
			}
		}
	}
}

// A month whose start is 29 days after the previous anchor means the moon was
// sighted on the 29th; 30 days means it was not. A source whose slug says the
// opposite is either a mislabelled headline or a wrong entry. The check itself
// lives in slugs.go so cmd/hijri-audit can run it against any file; this test
// pins it against the embedded data.
func TestSourceSlugsAgreeWithMonthLength(t *testing.T) {
	s, err := overrides.Parse(OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range CheckSourceSlugs(s, loadReviews(t)) {
		t.Error(err)
	}
}
