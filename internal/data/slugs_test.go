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
