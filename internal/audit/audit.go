// Package audit checks that override data is fit to serve: every month has
// at least two independent sources, none of them a Google News redirect.
package audit

import (
	"fmt"
	"net/url"

	"github.com/pakistan-data/hijri/internal/overrides"
	"github.com/pakistan-data/hijri/internal/publisher"
)

// Check reports problems that leave a set parseable but unfit to serve:
// fewer than two sources, Google News redirects instead of publisher URLs,
// a repeated outlet within one entry (hosts are compared after alias
// resolution, so thenews.pk and thenews.com.pk are the same outlet), and
// sources that all belong to one ownership family (publisher.Family), which
// republish each other's copy and so count once.
func Check(s *overrides.Set) []error {
	var errs []error
	for _, e := range s.Entries() {
		if len(e.Sources) < 2 {
			errs = append(errs, &overrides.ValidationError{Key: e.Hijri.String(),
				Reason: fmt.Sprintf("%d source(s); need at least 2 independent publishers", len(e.Sources))})
		}
		seen := make(map[string]bool)
		families := make(map[string]bool)
		for i, src := range e.Sources {
			u, err := url.Parse(src)
			if err != nil {
				continue // Parse already rejected unparseable URLs
			}
			host := publisher.Canonical(u.Hostname())
			if host == "news.google.com" {
				errs = append(errs, &overrides.ValidationError{Key: e.Hijri.String(),
					Reason: fmt.Sprintf("source[%d] is a Google News redirect; use the publisher URL", i)})
			}
			if seen[host] {
				errs = append(errs, &overrides.ValidationError{Key: e.Hijri.String(),
					Reason: fmt.Sprintf("source[%d] duplicates host %q; sources must be independent", i, host)})
			}
			seen[host] = true
			families[publisher.Family(host)] = true
		}
		// Only with two or more distinct outlets: a lone or repeated source
		// has already been reported above.
		if len(seen) >= 2 && len(families) < 2 {
			errs = append(errs, &overrides.ValidationError{Key: e.Hijri.String(),
				Reason: "all sources share one owner (for example APP and Radio Pakistan); add an independent outlet"})
		}
	}
	return errs
}
