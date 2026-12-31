package data

import (
	"os"
	"testing"
	"time"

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

// A confirmed month starts today or tomorrow PKT at the latest; a newer
// anchor in the committed data would be a forecast served as confirmed.
// This is the CI gate: refresh refuses future anchors at runtime, and
// audit.Check stays time-free for files under review.
func TestLatestAnchorIsNotInTheFuture(t *testing.T) {
	s, err := overrides.Parse(OverridesJSON())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	last, ok := s.Latest()
	if !ok {
		t.Fatal("no entries in embedded overrides")
	}
	n := time.Now().In(time.FixedZone("PKT", 5*3600))
	tomorrow := date.Date{Year: n.Year(), Month: int(n.Month()), Day: n.Day()}.AddDays(1)
	if last.Start.ToJDN() > tomorrow.ToJDN() {
		t.Errorf("latest anchor %s starts %s, later than tomorrow %s", last.Hijri, last.Start, tomorrow)
	}
}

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
	reviews := loadReviews(t)

	for _, err := range audit.Check(s) {
		t.Error(err)
	}
	for _, err := range CheckPreviewSlugs(s, reviews) {
		t.Error(err)
	}
	for _, err := range CheckStaleReviews(s, reviews) {
		t.Error(err)
	}
}

// CheckPreviewSlugs flags a source whose URL reads like a preview of the
// meeting, and passes it once a review entry says the article was rewritten
// after the announcement. The check lives in slugs.go so cmd/hijri-audit runs
// it against any file too; this pins the behaviour against a synthetic set.
func TestCheckPreviewSlugs(t *testing.T) {
	const preview = "https://www.app.com.pk/national/ruet-e-hilal-committee-meeting-underway-for-shaban-moon/"
	s, err := overrides.Parse([]byte(`{
		"1448-07-01": {"date": "2026-12-11", "sources": [
			"` + preview + `",
			"https://www.jang.com.pk/shaban-moon-sighting"
		]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	errs := CheckPreviewSlugs(s, SourceReviews{})
	if len(errs) != 1 {
		t.Fatalf("got %v, want the meeting-underway URL flagged", errs)
	}
	reviews := SourceReviews{PreviewSlugs: map[string]string{
		preview: "article rewritten after the announcement",
	}}
	if errs := CheckPreviewSlugs(s, reviews); len(errs) != 0 {
		t.Fatalf("got %v, want no problems once reviewed", errs)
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
