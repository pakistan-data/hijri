package watcher

import (
	"fmt"
	"net/url"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// recentSearch limits a Google News query to the last three days.
const recentSearch = "when:3d"

// BuildSources merges the dynamic Google News queries for the watched month
// (one per query name, plus the committee query) with the static direct feeds
// from feeds.yaml. Matching uses the wider MonthNameVariants list, not this one.
// With `google_news: false` only the direct feeds are returned.
func BuildSources(cfg *Config, watchedMonth overrides.HijriMonth) []Feed {
	return buildSources(cfg, watchedMonth, recentSearch)
}

// catchUpSources is BuildSources for a watch whose announcement window has
// already passed (overdue or missed): the Google News queries search the days
// around the announcement rather than the last three. The direct feeds only
// carry recent items, so in practice Google News is what lets the watcher
// catch up.
func catchUpSources(cfg *Config, watchedMonth overrides.HijriMonth, lastStart date.Date) []Feed {
	from, to := catchUpWindow(lastStart)
	// A day of slack on each side; itemsBetween applies the exact bounds.
	period := fmt.Sprintf("after:%s before:%s",
		from.AddDate(0, 0, -1).Format(time.DateOnly), to.AddDate(0, 0, 1).Format(time.DateOnly))
	return buildSources(cfg, watchedMonth, period)
}

func buildSources(cfg *Config, watchedMonth overrides.HijriMonth, period string) []Feed {
	var sources []Feed

	if cfg.UsesGoogleNews() {
		for _, v := range hijri.MonthQueryNames(watchedMonth.Month) {
			query := fmt.Sprintf("%s moon Pakistan %s", v, period)
			sources = append(sources, Feed{
				URL:       buildGoogleNewsURL(query, "en-PK", "PK:en"),
				Publisher: "Google News (EN)",
				Enabled:   true,
			})
		}
		sources = append(sources, Feed{
			URL:       buildGoogleNewsURL("Ruet-e-Hilal committee Pakistan "+period, "en-PK", "PK:en"),
			Publisher: "Google News (Committee)",
			Enabled:   true,
		})
	}

	return append(sources, cfg.Feeds...)
}

func buildGoogleNewsURL(query, hl, ceid string) string {
	u := url.URL{Scheme: "https", Host: "news.google.com", Path: "/rss/search"}
	q := u.Query()
	q.Set("q", query)
	q.Set("hl", hl)
	q.Set("gl", "PK")
	q.Set("ceid", ceid)
	u.RawQuery = q.Encode()
	return u.String()
}
