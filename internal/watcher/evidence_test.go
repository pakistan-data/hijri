package watcher

import (
	"context"
	"strings"
	"testing"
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

// A date in a clause separated from any month-start context by another
// proposition must not evidence a candidate.
func TestExtractDateNeedsStartContext(t *testing.T) {
	items := []Item{art("a", "Rajab moon sighted in Pakistan, weather improves, Eid festival on December 11", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 0 {
		t.Fatalf("unrelated date clause gave %+v, want no sightings", got)
	}
}

// Forecast wording in a clause about something else must not veto a
// reported outcome stated in another clause.
func TestScreenForecastClauseAboutOtherThings(t *testing.T) {
	monthRe := monthRegexp(rajab.Month)
	it := Item{Title: "Rajab moon sighted in Pakistan, first day December 11; Suparco had predicted clear skies",
		Link: "https://a.example/x"}
	if _, _, _, reason := screen(it, monthRe); reason != "" {
		t.Errorf("forecast clause about the sky rejected item as %q", reason)
	}
}

// A proposal resting only on direction-only / relative-date matches is
// headline-only evidence and must stay a draft; an explicit date or a
// fetched body makes it strong.
func TestAgreementHeadlineOnly(t *testing.T) {
	weak := func(pub, link string) Sighting {
		return Sighting{Item: Item{Publisher: pub, Link: link}, Candidate: d11,
			Direction: "sighted", Rule: "direction-only", Evidence: "direction-only"}
	}
	agr, _ := ResolveAgreement([]Sighting{weak("a.example", "https://a/1"), weak("b.example", "https://b/1")})
	if agr == nil || !agr.HeadlineOnly || !agr.NeedsReview() {
		t.Fatalf("direction-only agreement = %+v, want headline_only and needs review", agr)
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
	for _, want := range []string{"Draft: headline-only evidence", "Rejected items naming this month",
		"x.example", "`preview`", "Near misses", "y.example"} {
		if !strings.Contains(body, want) {
			t.Errorf("PR body missing %q:\n%s", want, body)
		}
	}
}
