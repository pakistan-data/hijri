package data

import (
	"strings"
	"testing"

	"github.com/pakistan-data/hijri/internal/overrides"
)

func TestParseSourceReviews(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr string // substring; "" means success
	}{
		{
			name: "valid",
			raw:  `{"preview_slugs": {"https://a.example/1": "rewritten after the announcement"}, "direction_slugs": {"https://a.example/2": "loose headline"}}`,
		},
		{
			name:    "empty object",
			raw:     `{}`,
			wantErr: "",
		},
		{
			name:    "unknown field",
			raw:     `{"preview_slugs": {}, "typo_field": {}}`,
			wantErr: "unknown field",
		},
		{
			name:    "entry without a reason",
			raw:     `{"direction_slugs": {"https://a.example/1": "   "}}`,
			wantErr: "has no reason",
		},
		{
			name:    "malformed JSON",
			raw:     `{"preview_slugs": }`,
			wantErr: "source_reviews.json:",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := ParseSourceReviews([]byte(tc.raw))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected an error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error %q does not contain %q", err, tc.wantErr)
			}
			if len(r.PreviewSlugs) > 0 || len(r.DirectionSlugs) > 0 {
				t.Errorf("partial result returned with error: %+v", r)
			}
		})
	}
}

// checkSlugsSet parses raw and returns CheckSourceSlugs' errors for it.
func checkSlugsSet(t *testing.T, raw string, reviews SourceReviews) []error {
	t.Helper()
	s, err := overrides.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("fixture does not parse: %v", err)
	}
	return CheckSourceSlugs(s, reviews)
}

func TestCheckSourceSlugs(t *testing.T) {
	// 2026-12-11 → 2027-01-09 is 29 days: the moon was sighted on the 29th,
	// so a "sighted" slug agrees and a "not-sighted" one contradicts. The
	// first anchor has no predecessor and is never checked.
	const raw = `{
	  "1448-07-01": {"date": "2026-12-11", "sources": ["https://a.example/rajab-moon-not-sighted"]},
	  "1448-08-01": {"date": "2027-01-09", "sources": [
	    "https://a.example/shaaban-moon-sighted",
	    "https://a.example/shaaban-moon-not-sighted",
	    "https://a.example/shaaban-no-sighting",
	    "https://a.example/committee-meeting-tomorrow"
	  ]}
	}`

	t.Run("contradicting slugs are reported", func(t *testing.T) {
		errs := checkSlugsSet(t, raw, SourceReviews{})
		if len(errs) != 2 {
			t.Fatalf("want 2 errors (not-sighted and no-sighting), got %d: %v", len(errs), errs)
		}
		joined := errs[0].Error() + errs[1].Error()
		for _, want := range []string{
			`override "1448-08":`,
			"shaaban-moon-not-sighted",
			"shaaban-no-sighting",
			"says not sighted but the previous month had 29 days",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("errors do not mention %q: %v", want, errs)
			}
		}
		for _, unwanted := range []string{"shaaban-moon-sighted", "committee-meeting-tomorrow", "1448-07"} {
			if strings.Contains(joined, unwanted) {
				t.Errorf("agreed, directionless or first-anchor source %q should not be reported: %v", unwanted, errs)
			}
		}
	})

	t.Run("a review suppresses the report", func(t *testing.T) {
		reviews := SourceReviews{DirectionSlugs: map[string]string{
			"https://a.example/shaaban-moon-not-sighted": "loose headline; the article gives the same start date",
			"https://a.example/shaaban-no-sighting":      "loose headline",
		}}
		if errs := checkSlugsSet(t, raw, reviews); len(errs) != 0 {
			t.Errorf("reviewed sources should not be reported: %v", errs)
		}
	})

	t.Run("a review for another URL does not suppress", func(t *testing.T) {
		reviews := SourceReviews{DirectionSlugs: map[string]string{
			"https://a.example/other-article": "unrelated",
		}}
		if errs := checkSlugsSet(t, raw, reviews); len(errs) != 2 {
			t.Errorf("want 2 errors, got %d: %v", len(errs), errs)
		}
	})

	t.Run("a 30-day gap expects not sighted", func(t *testing.T) {
		const raw30 = `{
		  "1448-07-01": {"date": "2026-12-11", "sources": ["https://a.example/1"]},
		  "1448-08-01": {"date": "2027-01-10", "sources": ["https://a.example/moon-sighted"]}
		}`
		errs := checkSlugsSet(t, raw30, SourceReviews{})
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "30 days") {
			t.Errorf("want 1 error about a 30-day gap, got %v", errs)
		}
	})
}

// Truncated and bare forms of the direction stems still carry direction:
// "not-sigh" and "sighting" must not read as directionless.
func TestSlugDirectionTruncatedForms(t *testing.T) {
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/rajab-moon-not-sighted", -1},
		{"/rajab-moon-not-sight", -1},
		{"/rajab-moon-not-sigh", -1},
		{"/no-sighting-of-moon", -1},
		{"/no-sight-of-moon", -1},
		{"/rajab-moon-sighted", 1},
		{"/rajab-moon-sighting", 1},
		// "being-…" is the search still on, not an outcome, even though
		// "being-sighted" contains "sighted".
		{"/shaban-moon-being-sighted", 0},
		{"/shaban-moon-being-observed-across-pakistan", 0},
		{"/shaban-moon-being-seen", 0},
		// A progressive phrase does not discard an outcome stated
		// independently of it.
		{"/moon-sighted-after-being-observed", 1},
		{"/moon-being-sighte", 0},
		{"/rajab-moon", 0},
		{"/committee-meeting-today", 0},
	} {
		if got := slugDirection(tc.path); got != tc.want {
			t.Errorf("slugDirection(%q) = %d, want %d", tc.path, got, tc.want)
		}
	}

	// A 29-day gap expects "sighted": a truncated "not-sigh" slug
	// contradicts it, and a "sighting" slug agrees.
	const raw = `{
	  "1448-07-01": {"date": "2026-12-11", "sources": ["https://a.example/1"]},
	  "1448-08-01": {"date": "2027-01-09", "sources": [
	    "https://a.example/shaaban-moon-not-sigh",
	    "https://a.example/shaaban-moon-sighting"
	  ]}
	}`
	errs := checkSlugsSet(t, raw, SourceReviews{})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "shaaban-moon-not-sigh") {
		t.Errorf("want 1 error naming the truncated not-sigh slug, got %v", errs)
	}
}

// Meeting-time slugs in the "meets <when>" / "convenes <when>" forms are
// previews too; a bare "meets and announces" reports an outcome.
func TestCheckPreviewSlugsMeetingTimeForms(t *testing.T) {
	s, err := overrides.Parse([]byte(`{
		"1448-07-01": {"date": "2026-12-11", "sources": [
			"https://a.example/ruet-e-hilal-committee-meets-today",
			"https://a.example/ruet-e-hilal-committee-meets-on-friday",
			"https://a.example/ruet-e-hilal-committee-convenes-tomorrow",
			"https://a.example/ruet-e-hilal-committee-convening",
			"https://a.example/ruet-e-hilal-committee-meets-and-announces-moon-sighted",
			"https://a.example/ruet-e-hilal-committee-meets-today",
			"https://a.example/ruet-e-hilal-committee-meets-only",
			"https://a.example/ruet-e-hilal-committee-meets-onwards",
			"https://a.example/moon-sighted"
		]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	errs := CheckPreviewSlugs(s, SourceReviews{})
	if len(errs) != 5 {
		t.Fatalf("want 5 preview errors (meets-today, meets-on, convenes-tomorrow, convening, meets-today at path end), got %v", errs)
	}
	joined := errs[0].Error() + errs[1].Error() + errs[2].Error() + errs[3].Error() + errs[4].Error()
	for _, unwanted := range []string{"meets-and-announces", "/moon-sighted", "meets-only", "meets-onwards"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("outcome-reporting slug %q must not be flagged: %v", unwanted, errs)
		}
	}
}

// "being-…" slugs are previews: the search is still on, not an outcome.
// A past-tense outcome slug is not flagged.
func TestCheckPreviewSlugsBeingForms(t *testing.T) {
	s, err := overrides.Parse([]byte(`{
		"1448-07-01": {"date": "2026-12-11", "sources": [
			"https://a.example/shaban-moon-being-observed-across-pakistan",
			"https://a.example/shaban-moon-being-sighted",
			"https://a.example/shaban-moon-being-seen",
			"https://a.example/moon-being-sighte",
			"https://a.example/shaban-moon-sighted",
			"https://a.example/shaban-moon-being"
		]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	errs := CheckPreviewSlugs(s, SourceReviews{})
	if len(errs) != 4 {
		t.Fatalf("want 4 preview errors (being-observed, being-sighted, being-seen, truncated being-sighte), got %v", errs)
	}
	joined := errs[0].Error() + errs[1].Error() + errs[2].Error() + errs[3].Error()
	for _, unwanted := range []string{"https://a.example/shaban-moon-sighted ", "https://a.example/shaban-moon-being "} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("outcome slug %q must not be flagged: %v", unwanted, errs)
		}
	}
}

// A review entry whose URL no longer appears in overrides.json is stale:
// it suppresses nothing and should be removed, not left to rot.
func TestCheckStaleReviews(t *testing.T) {
	s, err := overrides.Parse([]byte(`{
		"1448-07-01": {"date": "2026-12-11", "sources": [
			"https://a.example/meeting-underway",
			"https://a.example/moon-not-sighted"
		]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	reviews := SourceReviews{
		PreviewSlugs: map[string]string{
			"https://a.example/meeting-underway": "rewritten after the announcement",
			"https://a.example/gone-article":     "the month was corrected and this URL left the data",
		},
		DirectionSlugs: map[string]string{
			"https://a.example/moon-not-sighted": "loose headline",
		},
	}
	errs := CheckStaleReviews(s, reviews)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "preview_slugs") ||
		!strings.Contains(errs[0].Error(), "https://a.example/gone-article") {
		t.Errorf("want 1 stale error naming the gone preview_slugs entry, got %v", errs)
	}
	if errs := CheckStaleReviews(s, SourceReviews{}); len(errs) != 0 {
		t.Errorf("no reviews means no stale reviews, got %v", errs)
	}
}

// A negation with words in the middle is still "not sighted".
func TestSlugDirectionNegations(t *testing.T) {
	for _, slug := range []string{
		"moon-not-sighted",
		"moon-not-yet-sighted",
		"moon-has-not-been-sighted",
		"moon-could-not-be-sighted",
		"no-sighting-of-moon",
		"no-moon-sighting-today",
		"no-moon-sighted",
		"no-new-moon-sighting",
		"no-crescent-sighting",
		// "_" is a slug separator too, and "cannot" is a negation.
		"moon_not-sighted",
		"moon_no-sighting",
		"moon-cannot-be-sighted",
	} {
		if got := slugDirection("/" + slug); got != -1 {
			t.Errorf("slugDirection(%q) = %d, want -1", slug, got)
		}
	}
	// A word ending in "no" is not the negation "no-".
	if got := slugDirection("/kano-moon-sighted"); got != 1 {
		t.Errorf("slugDirection(%q) = %d, want 1", "/kano-moon-sighted", got)
	}
}
