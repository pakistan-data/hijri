package data

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strings"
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

	// The backfill starts at 1446-07 (2025-01-02) and reaches 1448-07 (25
	// months). Data only grows (the runtime refresh refuses to drop a month),
	// so a shorter file, or one that starts later, is a truncation. Later
	// backfills may start earlier; this floor then stays true. Bump this
	// floor whenever a month is added, or the check below goes stale and a
	// truncation to the old floor passes.
	const minEntries = 25
	if s.Len() < minEntries {
		t.Errorf("expected at least %d entries, got %d", minEntries, s.Len())
	}
	if backfillStart := (date.Date{Year: 2025, Month: 1, Day: 2}); backfillStart.Less(first.Start) {
		t.Errorf("first anchor starts %s, want %s or earlier (the 1446-07 backfill)", first.Start, backfillStart)
	}
}

var previewSlug = regexp.MustCompile(`(?i)meeting|underway|meets-for|to-meet|will-meet`)

// sourceReviews lists the source URLs a person has opened and accepted although
// the wording of the URL trips one of the checks below. It is data, so a data
// pull request never has to edit Go code. Each value records why.
type sourceReviews struct {
	// PreviewSlugs: the URL reads like a preview ("meeting underway"), but the
	// publisher rewrote the article after the announcement and it confirms the
	// month start.
	PreviewSlugs map[string]string `json:"preview_slugs"`
	// DirectionSlugs: the URL says "sighted" or "not sighted" against the month
	// length the anchors imply, but the article gives the same start date.
	DirectionSlugs map[string]string `json:"direction_slugs"`
}

func loadReviews(t *testing.T) sourceReviews {
	t.Helper()
	raw, err := os.ReadFile("source_reviews.json")
	if err != nil {
		t.Fatal(err)
	}
	var r sourceReviews
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("source_reviews.json: %v", err)
	}
	for _, m := range []map[string]string{r.PreviewSlugs, r.DirectionSlugs} {
		for src, reason := range m {
			if strings.TrimSpace(reason) == "" {
				t.Errorf("source_reviews.json: %s has no reason", src)
			}
		}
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

// slugDirection guesses from a URL slug whether it reports a sighting:
// +1 sighted, -1 not sighted, 0 unknown.
func slugDirection(path string) int {
	p := strings.ToLower(path)
	switch {
	case strings.Contains(p, "not-sighted") || strings.Contains(p, "no-sighting"):
		return -1
	case strings.Contains(p, "sighted"):
		return 1
	}
	return 0
}

// A month whose start is 29 days after the previous anchor means the moon was
// sighted on the 29th; 30 days means it was not. A source whose slug says the
// opposite is either a mislabelled headline or a wrong entry.
func TestSourceSlugsAgreeWithMonthLength(t *testing.T) {
	s, err := overrides.Parse(OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	entries := s.Entries()
	reviews := loadReviews(t)
	for i := 1; i < len(entries); i++ {
		gap := entries[i].Start.ToJDN() - entries[i-1].Start.ToJDN()
		want := -1 // 30 days: not sighted
		if gap == 29 {
			want = 1
		}
		for _, src := range entries[i].Sources {
			u, err := url.Parse(src)
			if err != nil {
				continue
			}
			if got := slugDirection(u.Path); got != 0 && got != want {
				if reason := reviews.DirectionSlugs[src]; reason != "" {
					t.Logf("%s: %s contradicts the %d-day gap (reviewed: %s)",
						entries[i].Hijri, src, gap, reason)
					continue
				}
				t.Errorf("%s: slug of %s says %s but the previous month had %d days; "+
					"check the article and, if the date is right, add it to direction_slugs in source_reviews.json",
					entries[i].Hijri, src, map[int]string{1: "sighted", -1: "not sighted"}[got], gap)
			}
		}
	}
}
