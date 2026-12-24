package data

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/pakistan-data/hijri/internal/overrides"
)

// SourceReviews lists the source URLs a person has opened and accepted although
// the wording of the URL trips one of the checks in this package. It is data, so
// a data pull request never has to edit Go code. Each value records why.
type SourceReviews struct {
	// PreviewSlugs: the URL reads like a preview ("meeting underway"), but the
	// publisher rewrote the article after the announcement and it confirms the
	// month start. Checked by TestOverridesIntegrity in data_test.go.
	PreviewSlugs map[string]string `json:"preview_slugs"`
	// DirectionSlugs: the URL says "sighted" or "not sighted" against the month
	// length the anchors imply, but the article gives the same start date.
	// Checked by CheckSourceSlugs.
	DirectionSlugs map[string]string `json:"direction_slugs"`
}

// ParseSourceReviews decodes and validates source review data: unknown fields
// are rejected and every entry must carry a reason.
func ParseSourceReviews(raw []byte) (SourceReviews, error) {
	var r SourceReviews
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return SourceReviews{}, fmt.Errorf("source_reviews.json: %w", err)
	}
	for _, m := range []map[string]string{r.PreviewSlugs, r.DirectionSlugs} {
		for src, reason := range m {
			if strings.TrimSpace(reason) == "" {
				return SourceReviews{}, fmt.Errorf("source_reviews.json: %s has no reason", src)
			}
		}
	}
	return r, nil
}

// CheckSourceSlugs reports sources whose URL slug contradicts the month length
// the anchors imply: a month that starts 29 days after the previous anchor means
// the moon was sighted on the 29th; 30 days means it was not. A source whose
// slug says the opposite is either a mislabelled headline or a wrong entry,
// unless reviews lists it (with a reason). The first anchor has no predecessor
// and is skipped, as are sources whose slug takes no direction.
func CheckSourceSlugs(s *overrides.Set, reviews SourceReviews) []error {
	var errs []error
	entries := s.Entries()
	for i := 1; i < len(entries); i++ {
		gap := entries[i].Start.ToJDN() - entries[i-1].Start.ToJDN()
		want := -1 // 30 days: not sighted
		if gap == 29 {
			want = 1
		}
		for _, src := range entries[i].Sources {
			u, err := url.Parse(src)
			if err != nil {
				continue // Parse already rejected unparseable URLs
			}
			if got := slugDirection(u.Path); got != 0 && got != want {
				if reviews.DirectionSlugs[src] != "" {
					continue
				}
				errs = append(errs, &overrides.ValidationError{
					Key: entries[i].Hijri.String(),
					Reason: fmt.Sprintf("slug of %s says %s but the previous month had %d days; "+
						"check the article and, if the date is right, add it to direction_slugs in source_reviews.json",
						src, map[int]string{1: "sighted", -1: "not sighted"}[got], gap),
				})
			}
		}
	}
	return errs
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
