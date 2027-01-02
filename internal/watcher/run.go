// Package watcher looks for the announcement of the next Hijri month start. It
// reads news feeds around the time the Ruet-e-Hilal Committee meets, extracts
// what each headline says, and proposes a date only when independent outlets
// agree on it. It never changes the data itself.
//
// Feed text is untrusted input. Everything that doubts an item fails closed: a
// run that misses an announcement is reported as overdue and a person resolves
// it, which is much cheaper than proposing a wrong date.
package watcher

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"
	"golang.org/x/sync/errgroup"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/httpsurl"
	"github.com/pakistan-data/hijri/internal/overrides"
)

type Item struct {
	FeedTitle string    `json:"feed_title"`
	Title     string    `json:"title"`
	Link      string    `json:"link"`
	Published time.Time `json:"published"`
	Publisher string    `json:"publisher"`
	Summary   string    `json:"summary,omitempty"`
	// SummarySource records which feed field Summary came from:
	// "description" (the RSS description) or "content" (content:encoded,
	// used only when the description is empty).
	SummarySource string `json:"summary_source,omitempty"`
	// Body is the lead text of the linked article, fetched for candidate
	// items (see enrichWithBodies). It is searched like a summary, so a
	// headline alone is no longer the whole evidence for such items.
	Body string `json:"body,omitempty"`
}

type FeedResult struct {
	URL       string `json:"url"`
	Publisher string `json:"publisher"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	ItemCount int    `json:"item_count"`
}

type RunResult struct {
	StartedAt  time.Time `json:"started_at"`
	Now        time.Time `json:"now"` // the PKT-normalized clock the run evaluated, in UTC
	FinishedAt time.Time `json:"finished_at"`
	Status     string    `json:"status"`
	// Degraded records that fewer than two fresh publishers were available,
	// even when Status is "overdue": the overdue status is the louder
	// signal, but the reason is preserved here (with FetchErrors) so an
	// overdue run still shows whether feeds failed or fresh coverage was
	// insufficient.
	Degraded bool `json:"degraded,omitempty"`

	Feeds       []FeedResult `json:"feeds"`
	Items       []Item       `json:"items"`
	FetchErrors int          `json:"fetch_errors"`

	Candidates   []string   `json:"candidates,omitempty"`
	Sightings    []Sighting `json:"sightings,omitempty"`
	Agreement    *Agreement `json:"agreement,omitempty"`
	Conflicts    []string   `json:"conflicts,omitempty"`
	WatchedMonth string     `json:"watched_month,omitempty"`
	// CatchUp is set when the announcement window for the watched month had
	// already passed, so the run searched past news instead of recent news.
	CatchUp       bool       `json:"catch_up,omitempty"`
	ExcludedItems int        `json:"excluded_items,omitempty"` // undated or outside the dates searched
	NearMisses    []NearMiss `json:"near_misses,omitempty"`
	// Rejected lists items a gate dropped although the headline names the month
	// or Ruet/Hilal (foreign, preview, private committee, no keyword).
	Rejected []RejectedItem `json:"rejected,omitempty"`
}

type Watcher struct {
	cfg     *Config
	fetcher Fetcher
}

func NewWatcher(cfg *Config, fetcher Fetcher) *Watcher {
	return &Watcher{cfg: cfg, fetcher: fetcher}
}

func (w *Watcher) Run(ctx context.Context, set *overrides.Set, now time.Time) (*RunResult, error) {
	now = now.In(pktLoc) // isDue/isOverdue read the wall clock, so the zone must be PKT
	// Empty (not nil) slices so run.json carries [] rather than null when
	// the run exits early as not-due or overdue.
	res := &RunResult{StartedAt: time.Now().UTC(), Now: now.UTC(), Feeds: []FeedResult{}, Items: []Item{}}
	defer func() { res.FinishedAt = time.Now().UTC() }()

	last, ok := set.Latest()
	if !ok {
		return nil, fmt.Errorf("no confirmed anchors")
	}
	watched := last.Hijri.Next()
	res.WatchedMonth = fmt.Sprintf("%04d-%02d-01", watched.Year, watched.Month)

	due := isDue(set, now)
	overdue := !due && isOverdue(set, now)
	missed := !due && !overdue && isMissed(set, now)
	if !due && !overdue && !missed {
		res.Status = "not-due"
		return res, nil
	}
	// A missed month stays overdue until it is in the data.
	res.CatchUp = missed
	overdue = overdue || missed

	cands, err := Candidates(set)
	if err != nil {
		return nil, fmt.Errorf("compute candidates: %w", err)
	}
	for _, c := range cands {
		res.Candidates = append(res.Candidates, c.Date.String())
	}

	// The search must cover what the item filter keeps: overdue runs keep
	// the whole announcement window, so they search it too — the recent
	// search would drop day-29 reports from the queries 72 hours after
	// they were published, before catch-up starts. (overdue already
	// includes missed here.) Due runs keep the recent search.
	sources := BuildSources(w.cfg, watched)
	if overdue {
		sources = catchUpSources(w.cfg, watched, last.Start)
	}

	var (
		mu      sync.Mutex
		results []FeedResult
		items   []Item
	)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(6) // Google News answers 429 to bursts
	for _, f := range sources {
		if !f.Enabled {
			continue
		}
		g.Go(func() error {
			fr := FeedResult{URL: f.URL, Publisher: f.Publisher}
			body, err := w.fetcher.Fetch(gctx, f.URL)
			if err != nil {
				fr.Status, fr.Error = "fetch_error", err.Error()
				mu.Lock()
				results = append(results, fr)
				mu.Unlock()
				return nil
			}

			feed, err := gofeed.NewParser().ParseString(string(body))
			if err != nil {
				fr.Status, fr.Error = "parse_error", err.Error()
				mu.Lock()
				results = append(results, fr)
				mu.Unlock()
				return nil
			}
			fr.Status = "ok"
			fr.ItemCount = len(feed.Items)

			mu.Lock()
			defer mu.Unlock()
			results = append(results, fr)
			for _, it := range feed.Items {
				pub := it.PublishedParsed
				if pub == nil {
					pub = it.UpdatedParsed
				}
				var pt time.Time
				if pub != nil {
					pt = pub.UTC()
				}
				// content:encoded carries the article body on many feeds;
				// use it when the description is empty instead of discarding
				// the best evidence the feed offered.
				summary, source := it.Description, ""
				if strings.TrimSpace(summary) != "" {
					source = "description"
				} else if strings.TrimSpace(it.Content) != "" {
					// content:encoded is the article body, so trim it
					// like a fetched article: lead paragraphs only, with
					// script and chrome stripped.
					summary, source = extractArticleText([]byte(it.Content)), "content"
				}
				items = append(items, Item{
					FeedTitle:     feed.Title,
					Title:         it.Title,
					Link:          it.Link,
					Published:     pt,
					Publisher:     extractPublisher(it, f.Publisher),
					Summary:       summary,
					SummarySource: source,
				})
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, fmt.Errorf("watcher: %w", err)
	}

	sort.Slice(results, func(i, j int) bool { return results[i].URL < results[j].URL })
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Publisher != items[j].Publisher {
			return items[i].Publisher < items[j].Publisher
		}
		return items[i].Link < items[j].Link
	})
	// Several Google News queries return the same article; keep one copy so
	// near_misses and the PR's dissent list do not repeat it.
	items = slices.CompactFunc(items, func(a, b Item) bool {
		return a.Link != "" && a.Publisher == b.Publisher && a.Link == b.Link
	})

	okFeeds := 0
	for _, fr := range results {
		switch {
		case fr.Status != "ok":
			res.FetchErrors++ // fetch_error or parse_error
		case fr.ItemCount > 0:
			okFeeds++
		}
	}
	if items == nil {
		items = []Item{} // run.json carries [] rather than null
	}
	res.Feeds, res.Items = results, items

	var (
		fresh    []Item
		excluded int
	)
	if overdue {
		// Overdue runs keep the whole announcement window, not just the
		// last 72 hours: on the last overdue day a day-29 evening report
		// is over 72 hours old, but a late second source must still pair
		// with it. Missed runs keep the catch-up window's fixed end too:
		// date patterns carry no year, so a later article from a direct
		// feed (whose query does not restrict the search period) could
		// otherwise match this month's candidate. Only ordinary overdue
		// runs are bounded by now+maxFutureSkew.
		from, to := catchUpWindow(last.Start)
		if !missed {
			to = now.Add(maxFutureSkew)
		}
		fresh, excluded = itemsBetween(items, from, to)
	} else {
		fresh, excluded = freshItems(items, now, last.Start)
	}

	// Read the article behind candidate items so extraction is not decided
	// by a truncated headline alone. Best-effort: a failed fetch leaves the
	// item headline-only, which the evidence tiers handle downstream.
	fresh = w.enrichWithBodies(ctx, fresh, monthRegexp(watched.Month))
	// fresh holds copies of items; carry the fetched bodies back so
	// run.json shows the evidence extraction actually used.
	for j := range items {
		for k := range fresh {
			if items[j].Link == fresh[k].Link && items[j].Publisher == fresh[k].Publisher {
				items[j].Body = fresh[k].Body
				break
			}
		}
	}

	// With fewer than two fresh publishers the two-source rule can never be
	// met, so reporting "no-announcement" would be a silent false negative.
	// Stale items do not count here: they can never become sightings, so
	// counting them would mask a degraded night behind old junk from a
	// second family. Fail loudly instead (the binary exits non-zero on
	// "degraded"). Extraction still runs below, so a human sees the
	// single-source sightings, near misses and rejected items of a degraded
	// night; nothing is proposed.
	degraded := okFeeds == 0 || distinctPublishers(fresh) < 2
	res.ExcludedItems = excluded
	res.Sightings = Extract(fresh, cands, watched)
	sort.Slice(res.Sightings, func(i, j int) bool {
		a, b := res.Sightings[i], res.Sightings[j]
		if a.Candidate != b.Candidate {
			return a.Candidate.Less(b.Candidate)
		}
		if a.Item.Publisher != b.Item.Publisher {
			return a.Item.Publisher < b.Item.Publisher
		}
		return a.Item.Link < b.Item.Link
	})

	res.NearMisses = NearMisses(fresh, res.Sightings, watched, maxNearMisses)
	res.Rejected = RejectedItems(fresh, watched, maxRejected)

	if degraded {
		res.Degraded = true
		res.Status = "degraded"
		if overdue {
			res.Status = "overdue" // the Issue is the louder signal; the degraded flag says why
		}
		return res, nil
	}

	agr, conflict := ResolveAgreement(res.Sightings)
	switch {
	case agr != nil:
		res.Status, res.Agreement = "proposed", agr
	case len(conflict) > 0:
		res.Status = "conflict"
		for _, d := range conflict {
			res.Conflicts = append(res.Conflicts, d.String())
		}
	default:
		res.Status = "no-announcement"
		if overdue {
			res.Status = "overdue"
		}
	}
	return res, nil
}

// distinctPublishers counts canonical outlets among items, ignoring
// aggregators such as Google News.
func distinctPublishers(items []Item) int {
	seen := make(map[string]struct{})
	for _, it := range items {
		// As in ResolveAgreement, a Google News item with a name-only
		// publisher label must not inflate the degraded check.
		if unrecognisedGooglePublisher(it.Publisher, it.Link) {
			continue
		}
		if pub := PublisherFamily(it.Publisher); !isAggregator(pub) {
			seen[pub] = struct{}{}
		}
	}
	return len(seen)
}

func civil(t time.Time) date.Date {
	return date.Date{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}
}

// meetingHour is the PKT hour on day 29 before which nothing can be a report of
// the announcement: the committee meets around sunset, which in Pakistan is
// never earlier than this.
const meetingHour = 17

// windowEndHour is the PKT hour on day 30 at which polling stops and the run
// reports "overdue". Noon, not 06:00, so late announcements and morning-after
// reports can still be read.
const windowEndHour = 12

// Offsets in days from the start of the newest confirmed month (day 1 is
// offset 0). The watch opens on its 29th day and closes at noon on its 30th;
// three full civil days after that stay overdue before a still-missing month
// is treated as missed and past news is searched.
const (
	day29Offset = 28
	day30Offset = 29
	overdueDays = 3
	// lastOverdueDay is the last day offset on which isOverdue holds: day 30
	// plus the three overdue days.
	lastOverdueDay = day30Offset + overdueDays
)

func isDue(set *overrides.Set, now time.Time) bool {
	last, ok := set.Latest()
	if !ok {
		return false
	}
	day29 := last.Start.AddDays(day29Offset)
	switch civil(now) {
	case day29:
		return now.Hour() >= meetingHour
	case day29.AddDays(day30Offset - day29Offset):
		return now.Hour() < windowEndHour
	}
	return false
}

func isOverdue(set *overrides.Set, now time.Time) bool {
	last, ok := set.Latest()
	if !ok {
		return false
	}
	day30 := last.Start.AddDays(day30Offset)
	today := civil(now)
	switch {
	case today == day30:
		return now.Hour() >= windowEndHour
	case !today.Less(day30.AddDays(1)) && !day30.AddDays(overdueDays).Less(today):
		return true
	}
	return false
}

// isMissed reports whether the watch window for the next month is over and the
// month is still not in the data. Without a catch-up the watcher would then stay
// quiet for good, because its windows follow from the newest confirmed month.
func isMissed(set *overrides.Set, now time.Time) bool {
	last, ok := set.Latest()
	return ok && last.Start.AddDays(lastOverdueDay).Less(civil(now))
}

func pktMidnight(d date.Date) time.Time {
	return time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, pktLoc)
}

// earliestReport is the first publication time that can report the month after
// the one starting on lastStart. Anything older is a forecast or a preview,
// however it is worded. A feed that gives PKT times without a zone reads five
// hours late here, so the headline gates in screen still matter.
func earliestReport(lastStart date.Date) time.Time {
	return pktMidnight(lastStart.AddDays(day29Offset)).Add(meetingHour * time.Hour)
}

// catchUpWindow bounds the publication times that can report the month after the
// one starting on lastStart: from the meeting on its 29th day to the end of the
// normal watch.
func catchUpWindow(lastStart date.Date) (from, to time.Time) {
	return earliestReport(lastStart), pktMidnight(lastStart.AddDays(lastOverdueDay + 1))
}

func extractPublisher(item *gofeed.Item, feedPublisher string) string {
	// A Google News feed normally links through news.google.com, but an item
	// may carry the publisher's direct URL; the feed label still identifies
	// it as Google News, so the outlet suffix in the title is used.
	if !isGoogleLink(item.Link) && !isAggregator(CanonicalPublisher(feedPublisher)) {
		return feedPublisher
	}
	if _, outlet := splitGoogleTitle(stripTags(item.Title)); outlet != "" {
		return outlet
	}
	// The title suffix heuristic can fail (long or punctuated suffix); a
	// direct publisher link names its outlet unambiguously by host.
	if u, err := url.Parse(item.Link); err == nil && u.Hostname() != "" {
		if c := CanonicalPublisher(u.Hostname()); c != "" && !isAggregator(c) {
			return c
		}
	}
	return "Google News"
}

// articleCandidate reports whether an item is worth fetching: a direct,
// usable link and moon-sighting text naming the watched month or
// Ruet/Hilal. Google News redirects are never fetched — their items stay
// headline-only and the proposal stays a draft for link replacement.
func articleCandidate(it Item, monthRe *regexp.Regexp) bool {
	if isGoogleLink(it.Link) || httpsurl.Validate(it.Link) != nil {
		return false
	}
	text := it.Title + " " + it.Summary
	if !hasSightingKeyword(strings.ToLower(text)) {
		return false
	}
	return (monthRe != nil && monthRe.MatchString(apostrophes.Replace(text))) ||
		hilalRe.MatchString(text)
}

// configuredHost reports whether link's host canonicalises to one of the
// configured feeds' publisher domains. Canonical collapses subdomains and
// "www." onto the outlet's domain, so a subdomain of a configured publisher
// counts, while any other host does not. The dot is required because
// Canonical also resolves outlet names, so the bare host "geo" would
// otherwise pass as geo.tv; only the default HTTPS port is allowed.
// Redirects are not checked here: HTTPFetcher still enforces HTTPS and the
// redirect cap, and pinning them to a domain would break legitimate
// cross-host article redirects.
func configuredHost(link string, allowed map[string]struct{}) bool {
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" {
		return false
	}
	// The dot check runs on the normalized host: Canonical lowercases,
	// strips trailing dots and a leading "www.", so "www.app" or "geo."
	// would otherwise pass on their raw dot and resolve to an alias.
	host := strings.TrimPrefix(strings.TrimRight(strings.ToLower(u.Hostname()), "."), "www.")
	if !strings.Contains(host, ".") || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	_, ok := allowed[CanonicalPublisher(u.Hostname())]
	return ok
}

// enrichWithBodies fetches the linked article for each candidate item and
// records its lead text in Item.Body. Only links on configured publisher
// hosts are fetched: a feed item may name any HTTPS URL, and fetching an
// arbitrary host would let unvetted pages supply evidence. Failures are
// ignored: the item is then decided on its headline and summary as before.
func (w *Watcher) enrichWithBodies(ctx context.Context, items []Item, monthRe *regexp.Regexp) []Item {
	allowed := make(map[string]struct{}, len(w.cfg.Feeds))
	for _, f := range w.cfg.Feeds {
		if c := CanonicalPublisher(f.Publisher); c != "" {
			allowed[c] = struct{}{}
		}
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for i := range items {
		if !articleCandidate(items[i], monthRe) || !configuredHost(items[i].Link, allowed) {
			continue
		}
		i := i
		g.Go(func() error {
			fctx, cancel := context.WithTimeout(gctx, 10*time.Second)
			defer cancel()
			body, err := w.fetcher.Fetch(fctx, items[i].Link)
			if err != nil {
				return nil
			}
			if text := extractArticleText(body); text != "" {
				items[i].Body = text
			}
			return nil
		})
	}
	_ = g.Wait()
	return items
}

// maxItemAge bounds how old an article may be to count as a sighting. The
// month-day patterns carry no year, so stale items must not be able to match.
const maxItemAge = 72 * time.Hour

// maxFutureSkew tolerates feeds that publish a local time without a zone (up
// to +5h for PKT) while still rejecting absurd future dates.
const maxFutureSkew = 12 * time.Hour

// freshItems keeps the recent items that are not older than the meeting.
func freshItems(items []Item, now time.Time, lastStart date.Date) (kept []Item, excluded int) {
	from := now.Add(-maxItemAge)
	if opens := earliestReport(lastStart); from.Before(opens) {
		from = opens
	}
	return itemsBetween(items, from, now.Add(maxFutureSkew))
}

// itemsBetween keeps the items published from `from` to `to` inclusive. Undated
// items are always excluded.
func itemsBetween(items []Item, from, to time.Time) (kept []Item, excluded int) {
	for _, it := range items {
		if it.Published.IsZero() || it.Published.Before(from) || it.Published.After(to) {
			excluded++
			continue
		}
		kept = append(kept, it)
	}
	return kept, excluded
}
