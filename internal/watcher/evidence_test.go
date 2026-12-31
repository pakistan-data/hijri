package watcher

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
)

// The run fetches the linked article for candidate items and records its
// lead text. Here the feed item states no date at all: only the article
// names the first day, so the proposal rests on body evidence, not on
// inferring the date from the outcome.
func TestRunFetchesArticleBody(t *testing.T) {
	headlineOnly := func(pub string) []byte {
		return []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>` + pub + `</title><item>
			<title>Rajab moon sighted in Pakistan</title>
			<link>https://` + pub + `/article</link>
			<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate>
			<description>Ruet-e-Hilal Committee announces the sighting.</description>
			</item></channel></rss>`)
	}
	fetcher := fetchFunc(func(u string) ([]byte, error) {
		switch {
		case strings.HasSuffix(u, "/feed"):
			pub := "a.example"
			if strings.Contains(u, "b.example") {
				pub = "b.example"
			}
			return headlineOnly(pub), nil
		case strings.HasSuffix(u, "/article"):
			return []byte(`<html><body><p>The Central Ruet-e-Hilal Committee announced
				that the Rajab moon had been sighted in Pakistan. The first day of
				Rajab will fall on Friday, December 11.</p></body></html>`), nil
		}
		return []byte(`<rss version="2.0"><channel><title>q</title></channel></rss>`), nil
	})
	res, err := NewWatcher(twoFeedConfig(), fetcher).Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "proposed" || res.Agreement == nil {
		t.Fatalf("status = %q, want proposed with body evidence", res.Status)
	}
	if res.Agreement.Date.String() != "2026-12-11" {
		t.Errorf("date = %s, want 2026-12-11 from the article body", res.Agreement.Date)
	}
	if res.Agreement.HeadlineOnly {
		t.Error("fetched bodies must make the proposal strong evidence")
	}
	found := false
	for _, it := range res.Items {
		if it.Body != "" {
			found = true
			if !strings.Contains(it.Body, "Central Ruet-e-Hilal Committee") {
				t.Errorf("Body = %q", it.Body)
			}
		}
	}
	if !found {
		t.Error("no item carried a fetched Body")
	}
}

// Article bodies are fetched only from configured publisher hosts: a
// candidate item linking an off-allowlist host stays headline-only, even
// when its article names the first day.
func TestRunDoesNotFetchOffAllowlistHost(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0"><channel><title>a</title><item>
		<title>Rajab moon sighted in Pakistan</title>
		<link>https://off.example/article</link>
		<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate>
		<description>Ruet-e-Hilal Committee announces the sighting.</description>
		</item></channel></rss>`
	var mu sync.Mutex
	var fetched []string
	fetcher := fetchFunc(func(u string) ([]byte, error) {
		if strings.HasSuffix(u, "/feed") {
			return []byte(feed), nil
		}
		mu.Lock()
		fetched = append(fetched, u)
		mu.Unlock()
		return []byte(`<html><body><p>The first day of Rajab will fall on Friday, December 11.</p></body></html>`), nil
	})
	res, err := NewWatcher(twoFeedConfig(), fetcher).Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range fetched {
		if strings.Contains(u, "off.example") {
			t.Errorf("fetched off-allowlist article %s", u)
		}
	}
	for _, it := range res.Items {
		if it.Body != "" {
			t.Errorf("item %q carried a fetched Body from an off-allowlist host", it.Link)
		}
	}
}

// A subdomain of a configured publisher is on the allowlist: Canonical
// collapses it onto the outlet's domain.
func TestRunFetchesArticleFromPublisherSubdomain(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0"><channel><title>a</title><item>
		<title>Rajab moon sighted in Pakistan</title>
		<link>https://sub.a.example/article</link>
		<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate>
		<description>Ruet-e-Hilal Committee announces the sighting.</description>
		</item></channel></rss>`
	fetcher := fetchFunc(func(u string) ([]byte, error) {
		if strings.HasSuffix(u, "/feed") {
			return []byte(feed), nil
		}
		if strings.HasSuffix(u, "/article") {
			return []byte(`<html><body><p>The first day of Rajab will fall on Friday, December 11.</p></body></html>`), nil
		}
		return []byte(`<rss version="2.0"><channel><title>q</title></channel></rss>`), nil
	})
	res, err := NewWatcher(twoFeedConfig(), fetcher).Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range res.Items {
		if strings.Contains(it.Body, "December 11") {
			found = true
		}
	}
	if !found {
		t.Error("no item carried the body fetched from a publisher subdomain")
	}
}

// configuredHost matches a host by canonical form, not by string: a
// subdomain or "www." counts, a non-default port or a bare name does not.
func TestConfiguredHost(t *testing.T) {
	allowed := map[string]struct{}{CanonicalPublisher("a.example"): {},
		CanonicalPublisher("app.com.pk"): {}, CanonicalPublisher("geo.tv"): {}}
	for link, want := range map[string]bool{
		"https://a.example/article":        true,
		"https://www.a.example/article":    true,
		"https://sub.a.example/article":    true,
		"https://a.example:443/article":    true,
		"https://a.example:8443/article":   false,
		"https://off.example/article":      false,
		"https://a.example.evil.example/1": false,
		"https://evila.example/1":          false,
		"https://a/article":                false,
		// "www.app" and "geo." resolve to app.com.pk / geo.tv through the
		// bare-name aliases once "www." and trailing dots are stripped, so
		// they must not count as the publisher's domain.
		"https://www.app/article":  false,
		"https://WWW.app/article":  false,
		"https://geo./article":     false,
		"https://www.app.com.pk/1": true,
		"https://geo.tv./article":  true,
	} {
		if got := configuredHost(link, allowed); got != want {
			t.Errorf("configuredHost(%q) = %v, want %v", link, got, want)
		}
	}
}

// content:encoded is used as the summary when the description is empty.
func TestRunUsesContentEncoded(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0"><channel><title>a</title><item>
		<title>Moon sighted for Rajab, first day December 11</title>
		<link>https://a.example/article</link>
		<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate>
		<content:encoded><![CDATA[Ruet-e-Hilal Committee announces moon sighted for Rajab.]]></content:encoded>
		</item></channel></rss>`
	res, err := NewWatcher(twoFeedConfig(), fetchFunc(func(u string) ([]byte, error) {
		if strings.HasSuffix(u, "/feed") {
			return []byte(feed), nil
		}
		return []byte(`<rss version="2.0"><channel><title>q</title></channel></rss>`), nil
	})).Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range res.Items {
		if strings.Contains(it.Link, "/article") {
			if it.SummarySource != "content" || !strings.Contains(it.Summary, "announces moon sighted") {
				t.Errorf("item = %+v, want content:encoded summary", it)
			}
		}
	}
}

// content:encoded is trimmed like a fetched article body: only the lead
// paragraphs survive, and script or later related-story text must not
// leak into the summary.
func TestRunTrimsContentEncoded(t *testing.T) {
	feed := `<?xml version="1.0"?><rss version="2.0"><channel><title>a</title><item>
		<title>Moon sighted for Rajab</title>
		<link>https://a.example/article</link>
		<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate>
		<content:encoded><![CDATA[<p>Ruet-e-Hilal Committee announces moon sighted for Rajab. The first day of Rajab will fall on Friday, December 11.</p>
		<script>var related = "Rajab moon not sighted in Pakistan";</script>
		<p>Weather forecast for Friday.</p>
		<p>Third lead paragraph.</p>
		<p>Related: Rajab moon not sighted last year.</p>
		<p>Fourth paragraph.</p>]]></content:encoded>
		</item></channel></rss>`
	res, err := NewWatcher(twoFeedConfig(), fetchFunc(func(u string) ([]byte, error) {
		if strings.HasSuffix(u, "/feed") {
			return []byte(feed), nil
		}
		return []byte(`<rss version="2.0"><channel><title>q</title></channel></rss>`), nil
	})).Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range res.Items {
		if strings.Contains(it.Link, "/article") {
			if it.SummarySource != "content" {
				t.Fatalf("item = %+v, want SummarySource content", it)
			}
			if !strings.Contains(it.Summary, "announces moon sighted for Rajab") {
				t.Errorf("Summary = %q, want the lead paragraph", it.Summary)
			}
			if strings.Contains(it.Summary, "not sighted") || strings.Contains(it.Summary, "Fourth paragraph") {
				t.Errorf("Summary = %q, script or capped paragraphs leaked in", it.Summary)
			}
			return
		}
	}
	t.Fatal("no item with the content:encoded article was found")
}

// A fetched lead supports a sighting only when the matched text actually
// comes from it: a boilerplate body must not upgrade a sighting whose date
// the headline states, and a direction-only match infers its date whatever
// the body says.
func TestEvidenceBodyAttribution(t *testing.T) {
	// Date stated by the headline; a boilerplate body adds nothing.
	items := []Item{{Publisher: "a", Title: "Rajab moon sighted in Pakistan, first day December 11",
		Link: "https://a/1", Body: "Subscribe for updates."}}
	got := Extract(items, decCands, rajab)
	if len(got) != 1 || got[0].Evidence != "explicit-date" {
		t.Fatalf("headline-stated date with boilerplate body = %+v, want explicit-date evidence", got)
	}
	// Date stated only in the body: the body supports the match.
	items = []Item{{Publisher: "a", Title: "Rajab moon sighted in Pakistan",
		Link: "https://a/1", Summary: "The committee announced its decision.",
		Body: "The first day of Rajab will fall on Friday, December 11."}}
	got = Extract(items, decCands, rajab)
	if len(got) != 1 || got[0].Evidence != "body" {
		t.Fatalf("body-stated date = %+v, want body evidence", got)
	}
	// No date anywhere: the date is inferred, whatever the body says.
	items = []Item{{Publisher: "a", Title: "Rajab moon sighted in Pakistan",
		Link: "https://a/1", Body: "Subscribe for updates."}}
	got = Extract(items, decCands, rajab)
	if len(got) != 1 || got[0].Evidence != "direction-only" {
		t.Fatalf("direction-only with boilerplate body = %+v, want direction-only evidence", got)
	}
}

// The noun form states an outcome only with an announcement verb; a bare
// "moon sighting" names the event, not its result. A future or conditional
// passive ("to be observed", "sighting to be announced") forecasts an
// outcome and states none; a negation next to an outcome word reads as not
// sighted, never as the opposite.
func TestSightingDirectionOutcomeForms(t *testing.T) {
	for text, want := range map[string]direction{
		"Ruet-e-Hilal Committee announces Shaban moon sighting": dirSighted,
		"Shaban moon sighting announced, first day January 9":   dirSighted,
		"Shaban moon sighting reported in Pakistan":             dirSighted,
		"Shaban crescent was seen in Pakistan":                  dirSighted,
		"The moon has been visible in Pakistan":                 dirSighted,
		"Crescent spotted in Pakistan":                          dirSighted,
		"Shaban moon was observed in Pakistan":                  dirSighted,
		"Shaban moon has been observed in Pakistan":             dirSighted,
		// The real December 2026 headline: the outcome is stated in the
		// first clause; the future passive about Shab-e-Meraj in the
		// second must not flip it.
		"Rajab Moon Sighted in Pakistan; Shab-e-Meraj to Be Observed on January 5, 2027": dirSighted,
		"Rajab moon not observed in Pakistan":                                            dirNotSighted,
		"Rajab moon wasn't observed in Pakistan":                                         dirNotSighted,
		"Rajab moon observed nowhere in Pakistan":                                        dirNotSighted,
		"No crescent observed in Pakistan":                                               dirNotSighted,
		"Shaban moon sighting":                                                           dirUnknown,
		"Committee meets for Shaban moon sighting":                                       dirUnknown,
		"No evidence of Shaban moon sighting":                                            dirUnknown,
		"Shaban moon fails to be sighted":                                                dirUnknown,
		"Shaban moon is visible tonight":                                                 dirUnknown,
		"Hilal to be observed on December 11":                                            dirUnknown,
		"Shaban moon will be observed on December 11":                                    dirUnknown,
		"Hilal sighting to be announced in Pakistan":                                     dirUnknown,
		"Shaban moon to be sighted tonight":                                              dirUnknown,
		// Pre-decision notices, nothing-heard reports, the committee's own
		// name and still-collecting reports state no outcome either: the
		// announcement has not happened, or the wording reports the wait.
		"Shaban moon sighting announcement shortly, says Ruet-e-Hilal Committee":  dirUnknown,
		"No report of Shaban moon sighting received in Pakistan":                  dirUnknown,
		"Central Moon Sighting Committee announces first Shaban date in Pakistan": dirUnknown,
		"Ruet committee collecting Shaban moon sighting reports":                  dirUnknown,
		// Plans and failures name the outcome's absence or the wait for
		// it: the announcement verb acts on the plan, not on the sighting.
		"Ruet committee announces venue for Shaban moon sighting":                  dirUnknown,
		"Ruet committee announces failure of Shaban moon sighting":                 dirUnknown,
		"Shaban moon sighting unsuccessful, Ruet committee announces 30-day month": dirUnknown,
		"Ruet committee announces unsuccessful Rajab moon sighting":                dirUnknown,
		// A failure about something else does not cancel a stated outcome,
		// and a confirmation stated after a plan verb still reads.
		"Rajab moon sighted in Pakistan despite power failure": dirSighted,
		// The meeting itself reporting the outcome states a sighting, and
		// nothing-heard wording in one clause does not veto a confirmation
		// stated in another.
		"Ruet committee meeting announces Shaban moon sighting":   dirSighted,
		"Ruet meeting confirms Shaban moon sighting":              dirSighted,
		"Shaban moon sighting confirmed, no reports from Karachi": dirSighted,
	} {
		if got := sightingDirection(text); got != want {
			t.Errorf("sightingDirection(%q) = %v, want %v", text, got, want)
		}
	}
}

// A confirmation naming another month is evidence about that month, not
// the watched one: while watching Rajab, "no reports of Rajab moon
// sighting received, last year's Shaban sighting confirmed" states
// nothing about Rajab. A clause naming the watched month, or no month at
// all, still counts.
func TestSightingDirectionMonthAttribution(t *testing.T) {
	rajabRe := monthRegexp(7)
	for text, want := range map[string]direction{
		"No reports of Rajab moon sighting received, last year's Shaban sighting confirmed": dirUnknown,
		"Shaban moon sighting confirmed in Pakistan":                                        dirUnknown,
		"Rajab moon sighting confirmed in Pakistan, no reports from Karachi":                dirSighted,
		"No reports of Rajab moon sighting received":                                        dirUnknown,
	} {
		if got := sightingDirectionForMonth(text, rajabRe); got != want {
			t.Errorf("sightingDirectionForMonth(%q) = %v, want %v", text, got, want)
		}
	}
}

// The widened outcome words fail closed end to end: a negation next to one
// reads as not sighted, a future passive states no outcome (a candidate date
// it names stays an uncounted, direction-less sighting), and a headline that
// states an outcome in one clause is not vetoed by a future passive about
// another event in a second clause.
func TestExtractNegatedAndFutureOutcomeForms(t *testing.T) {
	for _, c := range []struct {
		title string
		want  int
		date  date.Date
		dir   string
	}{
		{"Rajab moon not observed in Pakistan", 1, d12, "not-sighted"},
		{"Rajab moon wasn't observed in Pakistan", 1, d12, "not-sighted"},
		{"Rajab moon observed nowhere in Pakistan", 1, d12, "not-sighted"},
		// "will not be observed" is a forecast gate rejection, not a sighting.
		{"Rajab moon will not be observed on December 11", 0, date.Date{}, ""},
		// "to be observed" states no outcome; the date it names is recorded
		// without a direction and never joins a proposal.
		{"Hilal to be observed on December 11", 1, d11, "unknown"},
		{"Hilal sighting to be announced in Pakistan", 0, date.Date{}, ""},
		{"Rajab moon was observed in Pakistan, first day December 11", 1, d11, "sighted"},
		{"Rajab Moon Sighted in Pakistan; Shab-e-Meraj to Be Observed on January 5, 2027", 1, d11, "sighted"},
	} {
		got := Extract([]Item{art("a", c.title, "https://a/1")}, decCands, rajab)
		if len(got) != c.want {
			t.Errorf("Extract(%q) gave %d sightings, want %d", c.title, len(got), c.want)
			continue
		}
		if c.want == 1 && (got[0].Candidate != c.date || got[0].Direction != c.dir) {
			t.Errorf("Extract(%q) gave %+v, want %s %s", c.title, got[0], c.date, c.dir)
		}
	}
}

func TestExtractTodayAndYesterday(t *testing.T) {
	// Published on the first day itself: "first Rajab today".
	items := []Item{{Publisher: "a", Title: "Rajab moon sighted in Pakistan, first Rajab today",
		Link: "https://a/1", Published: time.Date(2026, 12, 11, 9, 0, 0, 0, pktLoc)}}
	got := Extract(items, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 || got[0].Rule != "relative-date" {
		t.Fatalf("today: got %+v, want one relative-date sighting for %s", got, d11)
	}
	// Published the day after: "first Rajab yesterday".
	items = []Item{{Publisher: "a", Title: "Rajab moon sighted in Pakistan, first Rajab yesterday",
		Link: "https://a/1", Published: time.Date(2026, 12, 12, 9, 0, 0, 0, pktLoc)}}
	got = Extract(items, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 || got[0].Rule != "relative-date" {
		t.Fatalf("yesterday: got %+v, want one relative-date sighting for %s", got, d11)
	}
	// A negated mention does not resolve: "not today" published on the
	// first day itself must not evidence that day through the
	// relative-date rule, in either spelling.
	for _, title := range []string{
		"Rajab moon sighted in Pakistan, first Rajab is not today but tomorrow",
		"Rajab moon sighted in Pakistan, first Rajab isn't today",
	} {
		items = []Item{{Publisher: "a", Title: title,
			Link: "https://a/1", Published: time.Date(2026, 12, 11, 9, 0, 0, 0, pktLoc)}}
		for _, s := range Extract(items, decCands, rajab) {
			if s.Candidate == d11 && s.Rule == "relative-date" {
				t.Fatalf("%q evidenced %s through the relative-date rule: %+v", title, d11, s)
			}
		}
	}
}

// A sentence end separates clauses even without clause punctuation: a date
// in a later sentence does not inherit the headline's context. Month
// abbreviations and dotted dates are not sentence ends and stay whole.
func TestExtractDateSentenceEnds(t *testing.T) {
	items := []Item{art("a", "Rajab moon sighted in Pakistan. Weather clear. The exam is on December 11.", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 0 {
		t.Fatalf("date in a later sentence gave %+v, want no sightings", got)
	}
	items = []Item{art("a", "Rajab moon sighted in Pakistan, first day Dec. 11", "https://a/2")}
	if got := Extract(items, decCands, rajab); len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("Dec. 11 was split: %+v", got)
	}
	items = []Item{art("a", "Rajab moon sighted in Pakistan, first day 11.12.2026", "https://a/3")}
	if got := Extract(items, decCands, rajab); len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("11.12.2026 was split: %+v", got)
	}
}

// Modifiers between a future auxiliary and an outcome word do not change
// the forecast, "have" does not either, and neither does a future
// auxiliary governing an announcement verb from outside the pair.
func TestExtractForecastGuards(t *testing.T) {
	for _, title := range []string{
		"Hilal to be officially observed on December 11",
		"Rajab moon would have been sighted in Pakistan",
		"Committee to announce Rajab moon sighting in Pakistan",
		"Committee will announce Rajab moon sighting in Pakistan",
		"No evidence of Rajab moon sighting in Pakistan",
	} {
		for _, s := range Extract([]Item{art("a", title, "https://a/x")}, decCands, rajab) {
			if s.Direction != "unknown" {
				t.Errorf("%q read as %s: %+v", title, s.Direction, s)
			}
		}
	}
}

// Negations reach the widened positive forms ("never seen"), while
// unnegated past forms and unstated announcement pairs still read as
// sightings.
func TestExtractNegatedAndStatedOutcomes(t *testing.T) {
	for _, tc := range []struct {
		title string
		want  string
	}{
		{"Rajab moon was never seen in Pakistan", "not-sighted"},
		{"Rajab moon was never observed in Pakistan", "not-sighted"},
		{"Rajab moon was seen in Pakistan", "sighted"},
		{"Rajab moon was observed in Pakistan", "sighted"},
		{"Ruet-e-Hilal Committee announces Rajab moon sighting in Pakistan", "sighted"},
		{"Rajab moon sighting announced in Pakistan", "sighted"},
	} {
		got := Extract([]Item{art("a", tc.title, "https://a/x")}, decCands, rajab)
		if len(got) == 0 {
			t.Errorf("%q: no sightings, want direction %s", tc.title, tc.want)
			continue
		}
		for _, s := range got {
			if s.Direction != tc.want {
				t.Errorf("%q: direction %s, want %s", tc.title, s.Direction, tc.want)
			}
		}
	}
}

// No-outcome wording cancels a stated outcome only in its own clause:
// wording about something else must not.
func TestExtractNoOutcomeScoping(t *testing.T) {
	got := Extract([]Item{art("a", "Rajab moon sighted in Pakistan, first day December 11; officials unable to attend briefing", "https://a/1")}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 || got[0].Direction != "sighted" {
		t.Fatalf("unrelated no-outcome wording changed the reading: %+v", got)
	}
}

// A date in a clause separated from any month-start context by another
// proposition must not evidence a candidate.
func TestExtractDateNeedsStartContext(t *testing.T) {
	items := []Item{art("a", "Rajab moon sighted in Pakistan, weather improves, Eid festival on December 11", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 0 {
		t.Fatalf("unrelated date clause gave %+v, want no sightings", got)
	}
}

// Forecast wording in a clause about something else must not veto a
// reported outcome stated in another clause, in either order: a bare
// attribution carries relevance forward, but a proposition does not.
func TestScreenForecastClauseAboutOtherThings(t *testing.T) {
	monthRe := monthRegexp(rajab.Month)
	it := Item{Title: "Rajab moon sighted in Pakistan, first day December 11; Suparco had predicted clear skies",
		Link: "https://a.example/x"}
	if _, _, _, reason := screen(it, monthRe, rajab.Month); reason != "" {
		t.Errorf("forecast clause about the sky rejected item as %q", reason)
	}
	it = Item{Title: "Suparco predicted clear skies; Rajab moon sighted in Pakistan, first day December 11",
		Link: "https://a.example/y"}
	if _, _, _, reason := screen(it, monthRe, rajab.Month); reason != "" {
		t.Errorf("forecast clause ahead of the outcome rejected item as %q", reason)
	}
}

// A dispute trailing a relevant claim binds back to it and vetoes; a
// dispute about something else, separated from the claim by another
// proposition, does not.
func TestScreenDisputeBinding(t *testing.T) {
	monthRe := monthRegexp(rajab.Month)
	it := Item{Title: "Rajab moon sighted in Pakistan; reports unconfirmed",
		Link: "https://a.example/x"}
	if _, _, _, reason := screen(it, monthRe, rajab.Month); reason == "" {
		t.Error("trailing dispute qualifier passed screening, want a preview rejection")
	}
	it = Item{Title: "Rajab moon sighted in Pakistan; economy improves; officials deny inflation claims",
		Link: "https://a.example/y"}
	if _, _, _, reason := screen(it, monthRe, rajab.Month); reason != "" {
		t.Errorf("unrelated dispute rejected item as %q", reason)
	}
}

// A proposal resting only on direction-only / relative-date matches is
// headline-only evidence; an explicit date or a fetched body makes it
// strong. The flag is a diagnostic for the PR body; every proposal opens
// as a draft regardless.
func TestAgreementHeadlineOnly(t *testing.T) {
	weak := func(pub, link string) Sighting {
		return Sighting{Item: Item{Publisher: pub, Link: link}, Candidate: d11,
			Direction: "sighted", Rule: "direction-only", Evidence: "direction-only"}
	}
	agr, _ := ResolveAgreement([]Sighting{weak("a.example", "https://a/1"), weak("b.example", "https://b/1")})
	if agr == nil || !agr.HeadlineOnly {
		t.Fatalf("direction-only agreement = %+v, want headline_only", agr)
	}
	strong := weak("a.example", "https://a/1")
	strong.Rule, strong.Evidence = "explicit-date", "explicit-date"
	agr, _ = ResolveAgreement([]Sighting{strong, weak("b.example", "https://b/1")})
	if agr == nil || agr.HeadlineOnly {
		t.Fatalf("mixed agreement = %+v, want not headline_only", agr)
	}
	body := weak("a.example", "https://a/1")
	body.Evidence = "body"
	agr, _ = ResolveAgreement([]Sighting{body, weak("b.example", "https://b/1")})
	if agr == nil || agr.HeadlineOnly {
		t.Fatalf("body agreement = %+v, want not headline_only", agr)
	}
}

func TestPRBodyHeadlineOnlyAndNotCounted(t *testing.T) {
	res := &RunResult{
		WatchedMonth: "1448-07-01",
		Candidates:   []string{"2026-12-11", "2026-12-12"},
		Agreement: &Agreement{Date: d11, Families: []string{"a.example", "b.example"},
			Outlets: []string{"a.example", "b.example"}, HeadlineOnly: true},
		Rejected:   []RejectedItem{{Publisher: "x.example", Title: "Rajab moon sighted?", Link: "https://x/1", Reason: "preview"}},
		NearMisses: []NearMiss{{Publisher: "y.example", Title: "Rajab moon decision", Link: "https://y/1"}},
	}
	body := res.PRBody()
	for _, want := range []string{"Check before merging: headline-only evidence", "Rejected items naming this month",
		"x.example", "`preview`", "Near misses", "y.example"} {
		if !strings.Contains(body, want) {
			t.Errorf("PR body missing %q:\n%s", want, body)
		}
	}
}

// A fetched article adds evidence. What else it says (the next meeting, last
// year, a private committee beside the central one) must not cost a headline
// that states the outcome its place.
func TestBodyAsidesDoNotRejectAHeadline(t *testing.T) {
	const lead = "The Central Ruet-e-Hilal Committee announced that the Rajab moon had been sighted. " +
		"The first of Rajab will fall on Friday, December 11. "
	for _, aside := range []string{
		"The committee will meet again next month to sight the Shaban moon.",
		"The Shaban moon is likely to be sighted on January 8.",
		"Officials expected to brief the media later.",
		"If the sky is clear, the next meeting will be easier.",
		"Popalzai of Peshawar's Qasim Ali Khan mosque did not hold a meeting.",
		"Last year the moon was not sighted on the 29th.",
	} {
		it := art("a", "Rajab moon sighted in Pakistan", "https://a/1")
		it.Body = lead + aside
		got := Extract([]Item{it}, decCands, rajab)
		if len(got) != 1 || got[0].Candidate != d11 || got[0].Evidence != "body" {
			t.Errorf("aside %q: got %+v, want one body sighting for %s", aside, got, d11)
		}
	}
}

// What a body can never do: supply an outcome from another story or a preview,
// or pass a private committee's sighting off as the central announcement.
func TestBodyThatIsNotEvidence(t *testing.T) {
	const title = "Ruet-e-Hilal Committee and the first day of Rajab"
	for name, body := range map[string]string{
		"another month":            "Shaban moon not sighted, says the Ruet committee.",
		"last month":               "Last month the Rajab moon was not sighted.",
		"committee still to meet":  "The committee meets today. The Rajab moon was sighted in some areas, officials say.",
		"conditional":              "If the Rajab moon is sighted, the month starts on Friday.",
		"hedge beside an outcome":  "The Rajab moon was not sighted in Quetta. A decision is expected to follow.",
		"private committee only":   "Mufti Popalzai said the Rajab moon was sighted.",
		"private, central pending": "Popalzai said the Rajab moon was sighted. The central committee will meet on Friday.",
	} {
		it := art("a", title, "https://a/1")
		it.Body = body
		for _, s := range Extract([]Item{it}, decCands, rajab) {
			if s.Direction != "unknown" {
				t.Errorf("%s: body gave a direction: %+v", name, s)
			}
		}
	}
	it := art("a", "Rajab moon sighted in Pakistan", "https://a/1")
	it.Body = "Mufti Popalzai announced that the Rajab moon was sighted. He spoke in Peshawar."
	if _, _, _, reason := screen(it, monthRegexp(rajab.Month), rajab.Month); reason != reasonPrivate {
		t.Errorf("private committee body: reason = %q, want %q", reason, reasonPrivate)
	}
}

// Another country named in a sentence that gets cut still marks the article:
// the date beside it may be that country's.
func TestCutForeignSentenceStillCounts(t *testing.T) {
	it := art("a", "Rajab moon sighted in Pakistan", "https://a/1")
	it.Body = "Saudi Arabia is expected to announce it too. The first of Rajab there is December 11."
	got := Extract([]Item{it}, decCands, rajab)
	if len(got) != 1 || got[0].Evidence != "direction-only" {
		t.Fatalf("got %+v, want the body's date ignored", got)
	}
}

// Ignoring a preview body leaves the item as its headline and summary alone
// would judge it, rather than rejecting it.
func TestPreviewBodyIsIgnoredNotRejecting(t *testing.T) {
	it := art("a", "Ruet committee: 1st Rajab on Friday", "https://a/1")
	it.Published = time.Date(2026, 12, 10, 19, 0, 0, 0, pktLoc)
	it.Body = "The Rajab moon was sighted. Officials expected to brief the media later."
	got := Extract([]Item{it}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 || got[0].Direction != "unknown" {
		t.Fatalf("got %+v, want the headline's direction-less sighting for %s", got, d11)
	}
}

func TestSplitSentences(t *testing.T) {
	got := splitSentences(`Moon sighted. Eid is on Dec. 11. "Fasting begins," he said.`)
	want := []string{"Moon sighted.", "Eid is on Dec. 11.", `"Fasting begins," he said.`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("splitSentences = %q, want %q", got, want)
	}
}
