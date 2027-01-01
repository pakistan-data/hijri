package data

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/pakistan-data/hijri/internal/overrides"
)

// SourceReviews lists the source URLs a person has opened and accepted although
// the wording of the URL trips one of the checks in this package. It is data, so
// a data pull request never has to edit Go code. Each value records why.
type SourceReviews struct {
	// PreviewSlugs: the URL reads like a preview ("meeting underway"), but the
	// publisher rewrote the article after the announcement and it confirms the
	// month start. Checked by CheckPreviewSlugs.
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
// +1 sighted, -1 not sighted, 0 unknown. The stems match truncated slugs
// too ("not-sigh", "moon-sighting"), and negations are checked first
// because "no-sighting" contains "sighting". Progressive phrases
// ("being-sighted", "being-observed") are the search still on, not an
// outcome, so they are stripped first: a slug that states an outcome
// independently of one ("moon-sighted-after-being-observed") still
// reports it, while a slug with only a progressive phrase states no
// direction. (CheckPreviewSlugs flags such URLs as previews.)
var progressiveSlugRe = regexp.MustCompile(`(?i)being-(?:sight|observ|spot|seen|visible)\w*`)

// negatedSlugRe also reads "not-yet-sighted", "not-been-sighted",
// "no-moon-sighting" and "cannot-be-sighted". The negation must follow a
// slug separator (or the start of the path), so a word ending in "no"
// (e.g. "kano-moon-sighted") does not read as a negation; "_" counts as
// a separator even though it is a word character.
var negatedSlugRe = regexp.MustCompile(`(?:^|[-_/])(?:(?:can)?not-(?:(?:yet|be|been)-)*|no-(?:(?:new|moon|crescent)-)*)sigh`)

func slugDirection(path string) int {
	p := progressiveSlugRe.ReplaceAllString(strings.ToLower(path), "")
	switch {
	case negatedSlugRe.MatchString(p):
		return -1
	case strings.Contains(p, "sighting") || strings.Contains(p, "sighted"):
		return 1
	}
	return 0
}

// previewSlugRe matches a URL path that reads like a preview of the committee
// meeting rather than a report of its outcome: "meeting underway", "meets
// today", "meets on Friday", "convening", "to meet", "will meet". A bare
// "meets" is not enough — "meets and announces" reports an outcome.
// "being-sighted" / "being-observed" is the search still on, not an outcome.
var previewSlugRe = regexp.MustCompile(`(?i)meeting|underway|meets-for|meets-(?:today|tonight|tomorrow|on)(?:[-/]|$)|convenes-(?:today|tonight|tomorrow|on)(?:[-/]|$)|convening|to-meet|will-meet|being-(?:sight|observ|spot)\w*|being-(?:seen|visible)`)

// CheckPreviewSlugs reports sources whose URL reads like a preview of the
// committee meeting ("meeting underway", "to meet", "will meet") rather than a
// report of its outcome: such an article may predate the announcement, so the
// entry is either mislabelled or wrong — unless reviews lists the URL (with a
// reason), because a publisher may have rewritten the article after the
// announcement. The check lives here so cmd/hijri-audit runs it against any
// file too; the data tests pin it against the embedded data.
func CheckPreviewSlugs(s *overrides.Set, reviews SourceReviews) []error {
	var errs []error
	for _, e := range s.Entries() {
		for _, src := range e.Sources {
			u, err := url.Parse(src)
			if err != nil {
				continue // Parse already rejected unparseable URLs
			}
			if previewSlugRe.MatchString(u.Path) && reviews.PreviewSlugs[src] == "" {
				errs = append(errs, &overrides.ValidationError{
					Key: e.Hijri.String(),
					Reason: fmt.Sprintf("%s looks like a preview; open it, and if the article confirms "+
						"the start date, add the URL to preview_slugs in source_reviews.json", src),
				})
			}
		}
	}
	return errs
}

// CheckStaleReviews reports review entries whose URL no longer appears in
// any month's sources. A review only earns its keep while it suppresses a
// check on a live entry, so a leftover entry (the month or the URL was
// corrected) hides a future regression in the same wording. The check
// lives here so cmd/hijri-audit runs it against any file too.
func CheckStaleReviews(s *overrides.Set, reviews SourceReviews) []error {
	present := make(map[string]bool)
	for _, e := range s.Entries() {
		for _, src := range e.Sources {
			present[src] = true
		}
	}
	var errs []error
	for _, m := range []struct {
		kind    string
		entries map[string]string
	}{
		{"preview_slugs", reviews.PreviewSlugs},
		{"direction_slugs", reviews.DirectionSlugs},
	} {
		keys := make([]string, 0, len(m.entries))
		for src := range m.entries {
			keys = append(keys, src)
		}
		sort.Strings(keys)
		for _, src := range keys {
			if !present[src] {
				errs = append(errs, fmt.Errorf("source_reviews.json: %s entry %s matches no source "+
					"in overrides.json; remove the entry or fix the URL", m.kind, src))
			}
		}
	}
	return errs
}
