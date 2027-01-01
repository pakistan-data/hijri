package watcher

import (
	"slices"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/overrides"
)

var (
	d11 = date.Date{Year: 2026, Month: 12, Day: 11}
	d12 = date.Date{Year: 2026, Month: 12, Day: 12}

	decCands = []Candidate{{Date: d11, Sighted: true}, {Date: d12, Sighted: false}}
	rajab    = overrides.HijriMonth{Year: 1448, Month: 7}
)

func art(pub, title, link string) Item {
	return Item{Publisher: pub, Title: title, Link: link}
}

func sight(pub, link string, d date.Date) Sighting {
	dir := "sighted"
	if d == d12 {
		dir = "not-sighted"
	}
	return Sighting{Item: Item{Publisher: pub, Link: link}, Candidate: d, Direction: dir}
}

func TestExtractWordBoundaries(t *testing.T) {
	cands := []Candidate{{Date: date.Date{Year: 2026, Month: 12, Day: 1}, Sighted: true}}
	items := []Item{art("a", "Rajab moon sighted, Dec 12 first day", "https://a/1")}
	if got := Extract(items, cands, rajab); len(got) != 0 {
		t.Fatalf("Dec 1 must not match Dec 12, got %d sightings", len(got))
	}
}

func TestExtractOrdinals(t *testing.T) {
	items := []Item{art("a", "Rajab moon sighted, month begins 11th December", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("got %+v, want one sighting for Dec 11", got)
	}
}

func TestExtractDirectionMustMatch(t *testing.T) {
	// "not sighted" can only mean the 30-day month (Dec 12), never Dec 11.
	items := []Item{art("a", "Rajab moon not sighted, month begins Dec 11", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 0 {
		t.Fatalf("direction mismatch must be rejected, got %+v", got)
	}
	items = []Item{art("a", "Rajab moon not sighted, month begins Dec 12", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 1 || got[0].Candidate != d12 {
		t.Fatalf("got %+v, want one sighting for Dec 12", got)
	}
}

func TestExtractSkipsPreviews(t *testing.T) {
	for _, title := range []string{
		"Rajab moon: committee to meet tonight, first Rajab Dec 11 if moon sighted",
		"Ruet-e-Hilal Committee meets on December 11 to sight Rajab moon",
		"Ruet-e-Hilal Committee meets on Friday to sight Rajab moon",
	} {
		items := []Item{art("a", title, "https://a/1")}
		if got := Extract(items, decCands, rajab); len(got) != 0 {
			t.Errorf("%q: previews must be skipped, got %+v", title, got)
		}
	}
}

// Headlines that report the search before the committee has decided are
// previews: the outcome is not final and must never propose a date.
func TestExtractSkipsPreDecisionHeadlines(t *testing.T) {
	for _, title := range []string{
		"Rajab moon not sighted yet",
		"Rajab moon wasn't sighted yet in Pakistan",
		"No Rajab moon sighted yet",
		"Rajab moon not sighted so far",
		"Will Rajab moon be sighted in Pakistan today",
		"Can Rajab moon be sighted in Pakistan today",
	} {
		it := art("a", title, "https://a/1")
		if _, _, _, reason := screen(it, monthRegexp(7), 7); reason != reasonPreview {
			t.Errorf("%q: reason = %q, want %q", title, reason, reasonPreview)
		}
		if got := Extract([]Item{it}, decCands, rajab); len(got) != 0 {
			t.Errorf("%q: got %+v, want none", title, got)
		}
	}
}

func TestResolveAgreementConflictNeverPicksEarliest(t *testing.T) {
	s := []Sighting{
		sight("a.example", "https://a/1", d11), sight("b.example", "https://b/1", d11),
		sight("a.example", "https://a/2", d12), sight("b.example", "https://b/2", d12),
	}
	agr, conflict := ResolveAgreement(s)
	if agr != nil || len(conflict) != 2 {
		t.Fatalf("agr=%v conflict=%v, want a 2-date conflict", agr, conflict)
	}
}

func TestResolveAgreementCountsOutletOnce(t *testing.T) {
	s := []Sighting{
		sight("Dawn", "https://news.google.com/rss/articles/x", d11),
		sight("dawn.com", "https://www.dawn.com/news/1", d11),
	}
	if agr, _ := ResolveAgreement(s); agr != nil {
		t.Fatal("one outlet must not satisfy the two-source rule")
	}
}

// A Google News item labelled with a name that canonicalises to no domain
// ("Lahore Herald" -> "lahore herald") must not count as a source independent
// of the direct feed carrying the same story. A domain-form label still
// counts as its own outlet.
func TestResolveAgreementSkipsUnrecognisedGoogleNewsLabel(t *testing.T) {
	google := "https://news.google.com/rss/articles/x"
	for _, s := range [][]Sighting{
		{sight("Lahore Herald", google, d11), sight("humenglish.com", "https://humenglish.com/1", d11)},
		{sight("Lahore Herald", google, d11), sight("b.example", "https://b/1", d11)},
	} {
		if agr, _ := ResolveAgreement(s); agr != nil {
			t.Fatalf("unrecognised Google News label must not count, got %+v", agr)
		}
	}
	agr, _ := ResolveAgreement([]Sighting{
		sight("someoutlet.example", google, d11),
		sight("humenglish.com", "https://humenglish.com/1", d11),
	})
	if agr == nil || len(agr.Families) != 2 {
		t.Fatalf("domain-form Google News label must count as its own outlet, got %+v", agr)
	}
}

func TestResolveAgreementPrefersDirectLinks(t *testing.T) {
	s := []Sighting{
		sight("Dawn", "https://news.google.com/rss/articles/x", d11),
		sight("dawn.com", "https://www.dawn.com/news/1", d11),
		sight("brecorder.com", "https://www.brecorder.com/news/2", d11),
	}
	agr, _ := ResolveAgreement(s)
	if agr == nil || agr.NeedsSourceLinks {
		t.Fatalf("want agreement with direct links only, got %+v", agr)
	}
}

func TestResolveAgreementSkipsUnusableSourceLinks(t *testing.T) {
	for _, link := range []string{"", "http://a.example/1", "https://user:pass@a.example/1"} {
		s := []Sighting{
			sight("a.example", link, d11),
			sight("b.example", "https://b.example/1", d11),
		}
		if agr, _ := ResolveAgreement(s); agr != nil {
			t.Errorf("link %q: got agreement %+v, want the source ignored", link, agr)
		}
	}

	s := []Sighting{
		sight("a.example", "http://a.example/1", d11),
		sight("b.example", "https://b.example/1", d11),
		sight("c.example", "https://c.example/1", d11),
	}
	agr, _ := ResolveAgreement(s)
	if agr == nil || len(agr.Sources) != 2 || len(agr.Families) != 2 {
		t.Fatalf("got %+v, want agreement from the two usable sources", agr)
	}
	for _, src := range agr.Sources {
		if src == "http://a.example/1" {
			t.Error("agreement includes a source link that overrides.Parse would reject")
		}
	}
}

func TestCanonicalPublisher(t *testing.T) {
	for in, want := range map[string]string{
		"The News International": "thenews.com.pk",
		"www.thenews.com.pk":     "thenews.com.pk",
		"Dawn":                   "dawn.com",
		"Some New Outlet":        "some new outlet",
	} {
		if got := CanonicalPublisher(in); got != want {
			t.Errorf("CanonicalPublisher(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDueAndOverdueWindows(t *testing.T) {
	set := testSet(t) // anchor 2026-11-12 → day 29 is Dec 10
	pkt := time.FixedZone("PKT", 5*3600)
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, pkt) }

	cases := []struct {
		name         string
		now          time.Time
		due, overdue bool
	}{
		{"day29 16:59", at(10, 16, 59), false, false},
		{"day29 17:00", at(10, 17, 0), true, false},
		{"day29 23:30", at(10, 23, 30), true, false},
		{"day30 05:59", at(11, 5, 59), true, false},
		{"day30 06:00", at(11, 6, 0), true, false},
		{"day30 11:59", at(11, 11, 59), true, false},
		{"day30 12:00", at(11, 12, 0), false, true},
		{"day33 12:00", at(14, 12, 0), false, true},
		{"day34 12:00", at(15, 12, 0), false, false},
	}
	for _, c := range cases {
		if got := isDue(set, c.now); got != c.due {
			t.Errorf("%s: isDue = %v, want %v", c.name, got, c.due)
		}
		if got := isOverdue(set, c.now); got != c.overdue {
			t.Errorf("%s: isOverdue = %v, want %v", c.name, got, c.overdue)
		}
	}
}

func TestExtractRelativeDates(t *testing.T) {
	thu := time.Date(2026, 12, 10, 21, 0, 0, 0, pktLoc) // Thursday evening PKT
	cases := []struct {
		name, title string
		pub         time.Time
		want        date.Date // zero value = expect no sighting
	}{
		{"weekday sighted", "Rajab moon sighted, first Rajab on Friday", thu, d11},
		{"weekday not sighted", "Rajab moon not sighted, Rajab to begin on Saturday", thu, d12},
		{"1st ordinal cue", "Rajab moon not sighted, 1st Rajab on Saturday", thu, d12},
		{"tomorrow", "Rajab moon sighted, month begins tomorrow", thu, d11},
		{"day after tomorrow", "Rajab moon not sighted, month begins day after tomorrow", thu, d12},
		{"stale item", "Rajab moon sighted, first Rajab on Friday", thu.AddDate(0, 0, -7), date.Date{}},
		{"no published time", "Rajab moon sighted, month begins tomorrow", time.Time{}, date.Date{}},
		{"no start cue", "Rajab moon sighted, committee spokesman said on Friday", thu, date.Date{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			items := []Item{{Publisher: "a", Title: c.title, Link: "https://a/1", Published: c.pub}}
			got := Extract(items, decCands, rajab)
			if c.want.IsZero() {
				if len(got) != 0 {
					t.Fatalf("want no sighting, got %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Candidate != c.want {
				t.Fatalf("got %+v, want one sighting for %s", got, c.want)
			}
		})
	}
}

// The start cue and the weekday must share a clause: a weekday that refers to
// a meeting is not the month's start date, and one headline must never feed
// both candidates (a phantom second source for either date).
func TestExtractWeekdayMustShareClauseWithCue(t *testing.T) {
	pub := time.Date(2026, 12, 10, 21, 0, 0, 0, pktLoc) // Thursday evening PKT
	items := []Item{{Publisher: "a", Link: "https://a/1", Published: pub,
		Title: "Rajab moon: Ruet-e-Hilal committee meets Friday, first Rajab expected on Saturday"}}
	got := Extract(items, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d12 || got[0].MatchedStr != "Saturday" {
		t.Fatalf("got %+v, want exactly the Saturday (%s) sighting the headline states", got, d12)
	}
}

func TestExtractIgnoresGoogleSummary(t *testing.T) {
	it := Item{
		Publisher: "Dawn", Title: "Pakistan news roundup",
		Link:    "https://news.google.com/rss/articles/x",
		Summary: "<ol><li>Rajab moon sighted, first day December 11</li></ol>",
	}
	if got := Extract([]Item{it}, decCands, rajab); len(got) != 0 {
		t.Fatalf("Google News summaries must not be searched, got %+v", got)
	}
}

func TestFreshItemsDropsStale(t *testing.T) {
	now := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)
	items := []Item{
		{Link: "old", Published: now.Add(-100 * time.Hour)},
		{Link: "new", Published: now.Add(-2 * time.Hour)},
		{Link: "undated"},
		{Link: "future", Published: now.Add(48 * time.Hour)},
	}
	got, excluded := freshItems(items, now, date.Date{Year: 2026, Month: 11, Day: 1})
	if len(got) != 1 || got[0].Link != "new" || excluded != 3 {
		t.Fatalf("got %+v, excluded %d", got, excluded)
	}
}

func TestExtractIgnoresGenericCommittee(t *testing.T) {
	items := []Item{art("a", "Senate committee approves budget on 11 December", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 0 {
		t.Fatalf("generic 'committee' must not qualify, got %+v", got)
	}
}

func TestResolveAgreementNeedsAStatedDirection(t *testing.T) {
	a := Sighting{Item: Item{Publisher: "a.example", Link: "https://a/1"}, Candidate: d11, Direction: "unknown"}
	b := Sighting{Item: Item{Publisher: "b.example", Link: "https://b/1"}, Candidate: d11, Direction: "unknown"}
	if agr, _ := ResolveAgreement([]Sighting{a, b}); agr != nil {
		t.Fatal("two sources with no stated direction must not agree")
	}
	b.Direction = "sighted"
	if agr, _ := ResolveAgreement([]Sighting{a, b}); agr != nil {
		t.Fatal("one stated direction is not enough: two sources must each state one")
	}
	a.Direction = "sighted"
	if agr, _ := ResolveAgreement([]Sighting{a, b}); agr == nil {
		t.Fatal("two sources that each state the same direction must agree")
	}
	// A third source that only names the date is not counted at all: it can
	// neither stand in for a missing direction nor join the proposal.
	c := Sighting{Item: Item{Publisher: "c.example", Link: "https://c/1"}, Candidate: d11, Direction: "unknown"}
	b.Direction = "unknown"
	if agr, _ := ResolveAgreement([]Sighting{a, b, c}); agr != nil {
		t.Fatal("one direction among three sources must not agree")
	}
}

func TestResolveAgreementRejectsContradictoryDirections(t *testing.T) {
	a := Sighting{Item: Item{Publisher: "a.example", Link: "https://a/1"}, Candidate: d11, Direction: "sighted"}
	b := Sighting{Item: Item{Publisher: "b.example", Link: "https://b/1"}, Candidate: d11, Direction: "not-sighted"}
	if agr, _ := ResolveAgreement([]Sighting{a, b}); agr != nil {
		t.Fatal("sighted and not-sighted must not agree on one date")
	}
}

func TestResolveAgreementOneOutletTwoLabels(t *testing.T) {
	// One outlet under its feed label and a Google News title label is one
	// family: it cannot stand in for a second independent source.
	s := []Sighting{
		{Item: Item{Publisher: "thepakistanconnect.com", Link: "https://thepakistanconnect.com/a"}, Candidate: d11, Direction: "sighted"},
		{Item: Item{Publisher: "The Pakistan Connect", Link: "https://b.example/1"}, Candidate: d11, Direction: "sighted"},
	}
	if agr, _ := ResolveAgreement(s); agr != nil {
		t.Fatalf("one outlet under two labels must not agree, got %+v", agr)
	}
}

// The date-only article from a.example is not counted, so its
// direction-stating article is the one that represents the publisher.
func TestResolveAgreementKeepsStatedDirectionPerPublisher(t *testing.T) {
	s := []Sighting{
		{Item: Item{Publisher: "a.example", Link: "https://a/1"}, Candidate: d11, Direction: "unknown"},
		{Item: Item{Publisher: "a.example", Link: "https://a/2"}, Candidate: d11, Direction: "sighted"},
		{Item: Item{Publisher: "b.example", Link: "https://b/1"}, Candidate: d11, Direction: "sighted"},
	}
	agr, _ := ResolveAgreement(s)
	if agr == nil || agr.Sources[0] != "https://a/2" {
		t.Fatalf("want agreement keeping a.example's direction-stating article, got %+v", agr)
	}
}

// A source that only names the date ("Rajab moon expected on December 11")
// is not counted: it neither stands in for a missing direction nor joins the
// proposal's sources, whatever else agrees. Such an item may be a forecast,
// and the data should cite sources that state the outcome.
func TestResolveAgreementCountsOnlyStatedDirections(t *testing.T) {
	s := []Sighting{
		{Item: Item{Publisher: "a.example", Link: "https://a/1"}, Candidate: d11, Direction: "sighted"},
		{Item: Item{Publisher: "b.example", Link: "https://b/1"}, Candidate: d11, Direction: "sighted"},
		{Item: Item{Publisher: "c.example", Link: "https://c/1"}, Candidate: d11, Direction: "unknown"},
	}
	agr, _ := ResolveAgreement(s)
	if agr == nil {
		t.Fatal("want agreement from the two direction-stating sources")
	}
	if len(agr.Sources) != 2 || len(agr.Families) != 2 || len(agr.Outlets) != 2 || len(agr.Sightings) != 2 {
		t.Fatalf("counted sources=%v families=%v outlets=%v sightings=%d; want only the two direction-stating sources",
			agr.Sources, agr.Families, agr.Outlets, len(agr.Sightings))
	}
	for _, src := range agr.Sources {
		if src == "https://c/1" {
			t.Fatal("a date-only source must not join the proposal")
		}
	}
}

func FuzzExtractNoPanic(f *testing.F) {
	f.Add("Rajab moon sighted, first day December 11")
	f.Add("<b>Moon</b> not sighted &amp; Rajab to begin on Saturday")
	f.Fuzz(func(t *testing.T, s string) {
		pub := time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)
		_ = Extract([]Item{{Title: s, Summary: s, Link: "https://a/1", Published: pub}}, decCands, rajab)
	})
}

func TestExtractDirectionOnly(t *testing.T) {
	pub := time.Date(2026, 12, 10, 21, 0, 0, 0, pktLoc)
	cases := []struct {
		name, title string
		want        date.Date // zero value = expect no sighting
	}{
		{"sighted", "Rajab moon sighted in Pakistan", d11},
		{"not sighted", "Rajab moon not sighted in Pakistan", d12},
		{"could not be sighted", "Rajab moon could not be sighted in Pakistan", d12},
		{"foreign", "Rajab moon sighted in Saudi Arabia, Pakistan awaits Ruet-e-Hilal", date.Date{}},
		{"no month", "Moon sighted in Pakistan", date.Date{}},
		{"no pakistan context", "Rajab moon sighted", date.Date{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			items := []Item{{Publisher: "a", Title: c.title, Link: "https://a/1", Published: pub}}
			got := Extract(items, decCands, rajab)
			if c.want.IsZero() {
				if len(got) != 0 {
					t.Fatalf("want no sighting, got %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Candidate != c.want || got[0].Direction == "unknown" {
				t.Fatalf("got %+v, want one sighting for %s", got, c.want)
			}
		})
	}
}

func TestNearMisses(t *testing.T) {
	items := []Item{
		art("a", "Rajab moon: Ruet-e-Hilal committee yet to announce", "https://a/1"), // no date, no direction
		art("b", "Rajab moon sighted, first day December 11", "https://b/1"),          // matched
		art("c", "Budget talks continue", "https://c/1"),                              // unrelated
	}
	got := NearMisses(items, Extract(items, decCands, rajab), rajab, 25)
	if len(got) != 1 || got[0].Link != "https://a/1" {
		t.Fatalf("got %+v, want only the unmatched announcement-shaped item", got)
	}
}

// Items without a link must not all count as matched because one of them was.
func TestNearMissesWithEmptyLinks(t *testing.T) {
	matched := art("a", "Rajab moon sighted in Pakistan", "")
	missed := art("b", "Rajab moon: Ruet-e-Hilal committee yet to announce", "")
	items := []Item{matched, missed}
	sightings := []Sighting{{Item: matched, Candidate: d11, Direction: "sighted"}}
	got := NearMisses(items, sightings, rajab, 25)
	if len(got) != 1 || got[0].Publisher != "b" {
		t.Fatalf("got %+v, want only the unmatched item", got)
	}
}

func TestHedgedPreview(t *testing.T) {
	cases := []struct {
		name, title, text string
		want              bool
	}{
		{
			"no hedge",
			"Rajab moon sighted in Pakistan",
			"Rajab moon sighted in Pakistan",
			false,
		},
		{
			"outcome before hedge",
			"Shaban moon sighted, Ramadan expected to start March 1",
			"Shaban moon sighted, Ramadan expected to start March 1",
			false,
		},
		{
			"not-sighted before hedge",
			"Rajab moon not sighted, month expected to start Saturday",
			"Rajab moon not sighted, month expected to start Saturday",
			false,
		},
		{
			"hedge before sighted",
			"Rajab moon expected to be sighted tonight",
			"Rajab moon expected to be sighted tonight",
			true,
		},
		{
			"likely to without outcome",
			"Rajab moon likely to be sighted in Pakistan",
			"Rajab moon likely to be sighted in Pakistan",
			true,
		},
		{
			"hedge with no outcome",
			"Committee expected to announce Rajab moon",
			"Committee expected to announce Rajab moon",
			true,
		},
		{
			"hedge in summary after title outcome",
			"Rajab moon sighted in Pakistan",
			"Rajab moon sighted in Pakistan First Rajab expected to begin on Friday",
			false,
		},
		{
			"outcome only in summary does not rescue hedge",
			"Rajab moon expected to appear tonight",
			"Rajab moon expected to appear tonight Rajab moon sighted in Pakistan",
			true,
		},
		{
			"not-sighted spans hedge",
			"Rajab moon not expected to be visible",
			"Rajab moon not expected to be visible",
			true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := hedgedPreview(c.title, c.text); got != c.want {
				t.Errorf("hedgedPreview(%q, %q) = %v, want %v", c.title, c.text, got, c.want)
			}
		})
	}
}

func TestScreen(t *testing.T) {
	monthRe := monthRegexp(rajab.Month)
	cases := []struct {
		name       string
		item       Item
		wantTitle  string
		wantMonth  bool
		wantReason string
	}{
		{
			name:       "foreign in title",
			item:       Item{Title: "Rajab moon sighted in Saudi Arabia", Link: "https://a/1"},
			wantTitle:  "Rajab moon sighted in Saudi Arabia",
			wantReason: reasonForeign,
		},
		{
			name:       "Saudia spelling is foreign too",
			item:       Item{Title: "Shaban moon not sighted in Saudia; Pakistan to decide tonight", Link: "https://a/1"},
			wantTitle:  "Shaban moon not sighted in Saudia; Pakistan to decide tonight",
			wantReason: reasonForeign,
		},
		{
			name: "private committee in summary",
			item: Item{
				Title:   "Rajab moon sighted in Pakistan",
				Summary: "Popalzai committee announces the sighting.",
				Link:    "https://a/1",
			},
			wantTitle:  "Rajab moon sighted in Pakistan",
			wantReason: reasonPrivate,
		},
		{
			name:       "zonal body in headline",
			item:       Item{Title: "Rajab moon not sighted in Karachi: zonal Ruet-e-Hilal committee", Link: "https://a/1"},
			wantTitle:  "Rajab moon not sighted in Karachi: zonal Ruet-e-Hilal committee",
			wantReason: reasonZonal,
		},
		{
			name:      "zonal with central passes",
			item:      Item{Title: "Central Ruet committee: Rajab moon sighted in Pakistan after zonal reports", Link: "https://a/1"},
			wantTitle: "Central Ruet committee: Rajab moon sighted in Pakistan after zonal reports",
			wantMonth: true,
		},
		{
			name:       "geographic central does not save a zonal report",
			item:       Item{Title: "Rajab moon not sighted in central Karachi: zonal Ruet-e-Hilal committee", Link: "https://a/1"},
			wantTitle:  "Rajab moon not sighted in central Karachi: zonal Ruet-e-Hilal committee",
			wantReason: reasonZonal,
		},
		{
			name:       "if in title",
			item:       Item{Title: "Rajab moon sighted in Pakistan if committee meets", Link: "https://a/1"},
			wantTitle:  "Rajab moon sighted in Pakistan if committee meets",
			wantReason: reasonPreview,
		},
		{
			name:       "question mark in title",
			item:       Item{Title: "Rajab moon sighted in Pakistan?", Link: "https://a/1"},
			wantTitle:  "Rajab moon sighted in Pakistan?",
			wantReason: reasonPreview,
		},
		{
			name: "future tense in summary",
			item: Item{
				Title:   "Ruet-e-Hilal Committee update",
				Summary: "The Rajab moon will be sighted tonight.",
				Link:    "https://a/1",
			},
			wantTitle:  "Ruet-e-Hilal Committee update",
			wantReason: reasonPreview,
		},
		{
			name:       "hedge in title",
			item:       Item{Title: "Ruet-e-Hilal Committee expected to announce Rajab moon", Link: "https://a/1"},
			wantTitle:  "Ruet-e-Hilal Committee expected to announce Rajab moon",
			wantReason: reasonPreview,
		},
		{
			name:       "city-scoped not-sighted headline",
			item:       Item{Title: "Rajab moon not sighted in Karachi", Link: "https://a/1"},
			wantTitle:  "Rajab moon not sighted in Karachi",
			wantReason: reasonCityScoped,
		},
		{
			name:       "geographic central is not national scope",
			item:       Item{Title: "Rajab moon not sighted in central Lahore", Link: "https://a/1"},
			wantTitle:  "Rajab moon not sighted in central Lahore",
			wantReason: reasonCityScoped,
		},
		{
			name:      "city-scoped with national scope passes",
			item:      Item{Title: "Rajab moon not sighted in Lahore, says the central Ruet committee", Link: "https://a/1"},
			wantTitle: "Rajab moon not sighted in Lahore, says the central Ruet committee",
			wantMonth: true,
		},
		{
			name: "city in summary does not reject",
			item: Item{
				Title:   "Rajab moon not sighted in Pakistan",
				Summary: "The search continued around Karachi and Lahore until dusk.",
				Link:    "https://a/1",
			},
			wantTitle: "Rajab moon not sighted in Pakistan",
			wantMonth: true,
		},
		{
			name:       "no keyword",
			item:       Item{Title: "Rajab committee update", Link: "https://a/1"},
			wantTitle:  "Rajab committee update",
			wantReason: reasonNoKeyword,
		},
		{
			name:       "no month or hilal context",
			item:       Item{Title: "Moon sighted in Pakistan tonight", Link: "https://a/1"},
			wantTitle:  "Moon sighted in Pakistan tonight",
			wantReason: reasonNoContext,
		},
		{
			name:      "month context passes",
			item:      Item{Title: "Rajab moon sighted in Pakistan", Link: "https://a/1"},
			wantTitle: "Rajab moon sighted in Pakistan",
			wantMonth: true,
		},
		{
			name:      "Ruet context passes without month",
			item:      Item{Title: "Moon sighted, Ruet-e-Hilal Committee announces", Link: "https://a/1"},
			wantTitle: "Moon sighted, Ruet-e-Hilal Committee announces",
		},
		{
			name: "summary supplies month for direct link",
			item: Item{
				Title:   "Moon sighted in Pakistan",
				Summary: "Rajab moon sighted, first day December 11.",
				Link:    "https://a/1",
			},
			wantTitle: "Moon sighted in Pakistan",
			wantMonth: true,
		},
		{
			name:      "Google News outlet suffix is stripped",
			item:      Item{Title: "Rajab moon sighted in Pakistan, first day December 11 - India Today", Link: "https://news.google.com/rss/articles/x"},
			wantTitle: "Rajab moon sighted in Pakistan, first day December 11",
			wantMonth: true,
		},
		{
			name: "Google News summary is ignored",
			item: Item{
				Title:   "Moon sighted in Pakistan",
				Summary: "Rajab moon sighted, first day December 11.",
				Link:    "https://news.google.com/rss/articles/x",
			},
			wantTitle:  "Moon sighted in Pakistan",
			wantReason: reasonNoContext,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			title, _, month, reason := screen(c.item, monthRe, rajab.Month)
			if title != c.wantTitle || month != c.wantMonth || reason != c.wantReason {
				t.Errorf("screen() = title %q, month %v, reason %q; want %q, %v, %q",
					title, month, reason, c.wantTitle, c.wantMonth, c.wantReason)
			}
		})
	}
}

// screenAll records every gate that fires on an item, not just the first: an
// item that trips two gates lists both in canonical order, and screen's
// primary reason is still the first of them. RejectedItems carries the full
// list into run.json.
func TestScreenAllRecordsEveryFiredGate(t *testing.T) {
	monthRe := monthRegexp(rajab.Month)
	foreignForecast := Item{Title: "Rajab moon will not be visible in Saudi Arabia", Link: "https://a/1"}
	cases := []struct {
		name string
		item Item
		want []string
	}{
		{
			name: "accepted item has no reasons",
			item: Item{Title: "Rajab moon sighted in Pakistan", Link: "https://a/1"},
			want: nil,
		},
		{
			name: "single gate",
			item: Item{Title: "Rajab moon to be sighted in Pakistan tonight", Link: "https://a/1"},
			want: []string{reasonPreview},
		},
		{
			// foreign is canonical-first, but the forecast wording in the same
			// headline is recorded too — the first reason alone would hide it.
			name: "foreign headline that also reads as a forecast",
			item: foreignForecast,
			want: []string{reasonForeign, reasonPreview},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, _, reasons := screenAll(c.item, monthRe, rajab.Month)
			if !slices.Equal(reasons, c.want) {
				t.Errorf("screenAll reasons = %v, want %v", reasons, c.want)
			}
			// screen's primary reason is screenAll's first reason.
			_, _, _, reason := screen(c.item, monthRe, rajab.Month)
			if len(reasons) == 0 {
				if reason != "" {
					t.Errorf("screen reason %q, want \"\" (no reasons)", reason)
				}
				return
			}
			if reason != reasons[0] {
				t.Errorf("screen reason %q, want screenAll reasons[0] %q", reason, reasons[0])
			}
		})
	}
	// RejectedItems carries the full list into run.json.
	got := RejectedItems([]Item{foreignForecast}, rajab, 25)
	if len(got) != 1 {
		t.Fatalf("RejectedItems = %+v, want 1", got)
	}
	if got[0].Reason != reasonForeign {
		t.Errorf("Reason = %q, want %q", got[0].Reason, reasonForeign)
	}
	if !slices.Equal(got[0].Reasons, []string{reasonForeign, reasonPreview}) {
		t.Errorf("Reasons = %v, want [%s %s]", got[0].Reasons, reasonForeign, reasonPreview)
	}
}

func TestSightingDirectionNo(t *testing.T) {
	for text, want := range map[string]direction{
		"Rajab moon not sighted":                          dirNotSighted,
		"no sighting of Rajab moon":                       dirNotSighted,
		"no moon sighted anywhere":                        dirNotSighted,
		"Rajab moon sighted, no confusion about sighting": dirSighted,
		// One word may sit between "no" and the moon word.
		"No Rajab moon sighted in Pakistan":     dirNotSighted,
		"no Shaban crescent seen anywhere":      dirNotSighted,
		"No moon sighted":                       dirNotSighted,
		"Rajab moon sighted, no dispute at all": dirSighted,
		// Two words between "no" and the moon word are not a denial.
		"No dispute as Rajab moon sighted": dirSighted,
		"No doubt Rajab moon sighted":      dirSighted,
		// The intensifier is stripped before matching, so "no" cannot reach
		// the moon word even when no month name sits between them.
		"No doubt moon sighted":            dirSighted,
		"No doubt, Rajab moon not sighted": dirNotSighted,
		// Auxiliaries between the moon word and the outcome.
		"No moon was sighted in Pakistan":   dirNotSighted,
		"No crescent was seen in Pakistan":  dirNotSighted,
		"No crescent has been sighted here": dirNotSighted,
		// Contracted negation, straight and curly apostrophes.
		"Rajab moon wasn't sighted in Pakistan":    dirNotSighted,
		"Rajab moon wasn’t sighted in Pakistan":    dirNotSighted,
		"Rajab moon couldn't be sighted in Lahore": dirNotSighted,
		"Rajab moon cannot be sighted in Lahore":   dirNotSighted,
		// The denial can follow the outcome: "sighted nowhere" says the moon
		// was not sighted anywhere.
		"Rajab moon sighted nowhere in Pakistan":   dirNotSighted,
		"Shaban crescent seen nowhere in Pakistan": dirNotSighted,
		"Rajab moon sighted, nowhere in Pakistan":  dirNotSighted,
		// A "nowhere" away from the outcome word does not flip a stated
		// sighting: the denial must sit next to the outcome.
		"Rajab moon sighted, committee nowhere near a decision": dirSighted,
		"Rajab moon sighted, announcement nowhere in sight":     dirSighted,
	} {
		if got := sightingDirection(text); got != want {
			t.Errorf("sightingDirection(%q) = %v, want %v", text, got, want)
		}
	}
}

// A contracted denial must pick the 30-day candidate, not the 29-day one the
// leftover word "sighted" would select.
func TestExtractContractedNotSighted(t *testing.T) {
	for _, title := range []string{
		"Rajab moon wasn't sighted in Pakistan",
		"No Rajab moon was sighted in Pakistan",
	} {
		got := Extract([]Item{art("a", title, "https://a/1")}, decCands, rajab)
		if len(got) != 1 || got[0].Candidate != d12 || got[0].Direction != "not-sighted" {
			t.Errorf("%q: got %+v, want one not-sighted sighting for %s", title, got, d12)
		}
	}
}

// "sighted nowhere" states no sighting, so the item must take the 30-day
// candidate, not the 29-day one the leftover word "sighted" would select.
func TestExtractSightedNowhere(t *testing.T) {
	got := Extract([]Item{art("a", "Rajab moon sighted nowhere in Pakistan", "https://a/1")}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d12 || got[0].Direction != "not-sighted" {
		t.Errorf("got %+v, want one not-sighted sighting for %s", got, d12)
	}
}

// Future-tense headlines contain "sighted" but report nothing yet.
func TestExtractSkipsFutureTensePreviews(t *testing.T) {
	for _, title := range []string{
		"Rajab moon to be sighted in Pakistan tonight",
		"Rajab moon may be sighted in Pakistan today, Ruet-e-Hilal committee",
		"Will the Rajab moon be sighted in Pakistan tonight?",
	} {
		items := []Item{art("a", title, "https://a/1")}
		if got := Extract(items, decCands, rajab); len(got) != 0 {
			t.Errorf("%q must be skipped as a preview, got %+v", title, got)
		}
	}
	// "could not be sighted" is a report, not a preview.
	items := []Item{art("a", "Rajab moon could not be sighted in Pakistan", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 1 || got[0].Candidate != d12 {
		t.Errorf("got %+v, want one sighting for Dec 12", got)
	}
}

func TestResolveAgreementStateMediaIsOneFamily(t *testing.T) {
	s := []Sighting{
		sight("Associated Press of Pakistan", "https://www.app.com.pk/1", d11),
		sight("radio.gov.pk", "https://www.radio.gov.pk/1", d11),
	}
	if agr, _ := ResolveAgreement(s); agr != nil {
		t.Fatal("APP and Radio Pakistan are both state media and must count once")
	}
	s = append(s, sight("dawn.com", "https://www.dawn.com/1", d11))
	if agr, _ := ResolveAgreement(s); agr == nil {
		t.Fatal("state media plus an independent outlet must agree")
	}
}

// A headline that names a date for either candidate is matched by that date,
// never by direction alone. Here "sighted" contradicts the named 30-day date
// (Dec 12); the 29-day candidate (Dec 11) must not get a direction-only
// sighting out of a headline that plainly says something else.
func TestExtractDirectionOnlyYieldsToNamedDate(t *testing.T) {
	items := []Item{art("a",
		"Rajab moon sighted in Pakistan, first Rajab on December 12, Ruet-e-Hilal Committee", "https://a/1")}
	if got := Extract(items, decCands, rajab); len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}

// Foreign announcements are never evidence, even when they name a date that
// happens to equal a candidate. The outlet name that Google News appends to a
// title (" - Daily Pakistan") is not evidence about the story either.
func TestExtractDropsForeignAndIgnoresOutletName(t *testing.T) {
	g := "https://news.google.com/rss/articles/x"
	for _, title := range []string{
		"Saudi Arabia: Rajab moon sighted, month begins December 11",
		"Rajab moon sighted in Sri Lanka - Daily Pakistan",
		"Rajab moon sighted in Saudi Arabia, Pakistan awaits Ruet-e-Hilal decision, December 11",
		"Rajab moon sighted in Turkey, first Rajab on Dec 11 - Pakistan Today",
		"Omani authorities: Rajab moon sighted, month begins December 11",
		"Rajab moon sighted in Riyadh, first Rajab on December 11",
		"Rajab moon sighting: India, Pakistan, Bangladesh, UK live updates, December 11",
		"Rajab moon sighted in Australia, first Rajab on December 11",
		"Rajab moon sighted in Canada, month begins December 11",
		"Rajab moon sighted in Japan, first Rajab December 11",
		"Rajab moon sighted in Nigeria, month begins December 11",
		"Rajab moon sighted in Tunisia, first Rajab December 11",
		"Rajab moon sighted in the US, month begins December 11",
		"Rajab moon sighted, U.S. officials announce December 11",
	} {
		if got := Extract([]Item{art("a", title, g)}, decCands, rajab); len(got) != 0 {
			t.Errorf("%q: got %+v, want none", title, got)
		}
		if got := Extract([]Item{art("a", title, "https://a/1")}, decCands, rajab); len(got) != 0 {
			t.Errorf("%q (direct link): got %+v, want none", title, got)
		}
	}
}

// "US" only counts as foreign when it is spelled with capitals: the (?i)
// foreign list would otherwise read the pronoun "us" as a country.
func TestExtractPronounUsIsNotForeign(t *testing.T) {
	got := Extract([]Item{art("a",
		"Rajab moon sighted in Pakistan, first Rajab on December 11, news for us all", "https://a/1")},
		decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("got %+v, want one sighting for %s", got, d11)
	}
}

// A genuine Pakistani headline from Google News still reads as a sighting once
// the outlet suffix is stripped from the evidence but kept as the publisher.
func TestExtractGoogleTitleWithSuffix(t *testing.T) {
	it := Item{Publisher: "Dawn", Link: "https://news.google.com/rss/articles/x",
		Title: "Rajab moon sighted in Pakistan, first Rajab on December 11 - Dawn"}
	got := Extract([]Item{it}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("got %+v, want one sighting for Dec 11", got)
	}
}

// The private Peshawar committee is not the Central Ruet-e-Hilal
// Committee; items naming it are never considered.
func TestExtractSkipsPrivateCommittee(t *testing.T) {
	for _, title := range []string{
		"Rajab moon sighted in Pakistan, Mufti Shahabuddin Popalzai announces December 11",
		"Maulana Qasim Ali Khan: Rajab moon sighted, first Rajab December 11",
	} {
		if got := Extract([]Item{art("a", title, "https://a/1")}, decCands, rajab); len(got) != 0 {
			t.Errorf("%q: private committee must be skipped, got %+v", title, got)
		}
	}
}

// Apostrophe styles in month names are ignored, for the month match only.
func TestExtractApostropheSpellings(t *testing.T) {
	shaban := overrides.HijriMonth{Year: 1448, Month: 8}
	for _, title := range []string{
		"Sha'ban moon sighted in Pakistan",
		"Sha’ban moon sighted in Pakistan",
		"Sha‘ban moon sighted in Pakistan",
	} {
		got := Extract([]Item{art("a", title, "https://a/1")}, decCands, shaban)
		if len(got) != 1 || got[0].Candidate != d11 {
			t.Errorf("%q: got %+v, want one sighting for %s", title, got, d11)
		}
	}

	// The normalisation must not leak into other patterns: if apostrophes were
	// stripped from the whole text, "Pakistan's" would become "Pakistans" and
	// the Pakistan-context gate would fail.
	rajabItems := []Item{art("a", "Rajab moon sighted: Pakistan's skies", "https://a/1")}
	if got := Extract(rajabItems, decCands, rajab); len(got) != 1 || got[0].Candidate != d11 {
		t.Errorf("Pakistan's: got %+v, want one sighting for %s", got, d11)
	}
}

// Outlets of one group count once, however Google News spells them.
func TestResolveAgreementJangAndExpressAreOneFamily(t *testing.T) {
	for name, p := range map[string][2][2]string{
		"jang":    {{"The News International", "https://www.thenews.com.pk/1"}, {"Geo News", "https://www.geo.tv/1"}},
		"express": {{"The Express Tribune", "https://tribune.com.pk/1"}, {"Express News", "https://www.expressnews.tv/1"}},
	} {
		s := []Sighting{sight(p[0][0], p[0][1], d11), sight(p[1][0], p[1][1], d11)}
		if agr, _ := ResolveAgreement(s); agr != nil {
			t.Errorf("%s: two outlets of one group must count once", name)
		}
		s = append(s, sight("dawn.com", "https://www.dawn.com/1", d11))
		if agr, _ := ResolveAgreement(s); agr == nil {
			t.Errorf("%s: plus an independent outlet must agree", name)
		}
	}
}

// Business Recorder and Aaj are one ownership family, however Google
// News spells the outlet. The Aaj sighting arrives as a Google redirect with
// the outlet name as publisher, the Business Recorder one as a direct link.
func TestResolveAgreementBusinessRecorderAndAajAreOneFamily(t *testing.T) {
	s := []Sighting{
		sight("Business Recorder", "https://www.brecorder.com/news/1", d11),
		sight("Aaj English TV", "https://news.google.com/rss/articles/x", d11),
	}
	if agr, _ := ResolveAgreement(s); agr != nil {
		t.Fatal("Business Recorder and Aaj are one family and must count once")
	}
	s = append(s, sight("dawn.com", "https://www.dawn.com/news/1", d11))
	agr, _ := ResolveAgreement(s)
	if agr == nil {
		t.Fatal("the family plus an independent outlet must agree")
	}
	if len(agr.Families) != 2 || len(agr.Outlets) != 2 {
		t.Errorf("families = %v, outlets = %v, want the family once plus dawn.com", agr.Families, agr.Outlets)
	}
}

// Minute Mirror and MM News were verified to be independent; this pins that
// decision so nobody merges them into a family by accident.
func TestResolveAgreementMinuteMirrorAndMMNewsAreIndependent(t *testing.T) {
	s := []Sighting{
		sight("Minute Mirror", "https://news.google.com/rss/articles/a", d11),
		sight("MM News", "https://news.google.com/rss/articles/b", d11),
	}
	if agr, _ := ResolveAgreement(s); agr == nil {
		t.Fatal("Minute Mirror and MM News were verified independent and must agree")
	}
}

// The headline decides the direction. Here the summary quotes a
// "not sighted" from elsewhere; reading the whole text would flip a sighting
// into the 30-day candidate and lose it.
func TestExtractDirectionFromTitleFirst(t *testing.T) {
	it := Item{Publisher: "a", Link: "https://a/1",
		Title:   "Rajab moon sighted in Pakistan, first Rajab on December 11",
		Summary: "Hilal was not sighted in Saudi Arabia on Thursday, officials said."}
	got := Extract([]Item{it}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 || got[0].Direction != "sighted" {
		t.Fatalf("got %+v, want one sighted sighting for %s", got, d11)
	}
	// With no direction in the headline, the summary is still the fallback.
	it = Item{Publisher: "a", Link: "https://a/2",
		Title:   "Ruet-e-Hilal Committee announces Rajab decision, first Rajab on December 12",
		Summary: "The moon was not sighted anywhere in the country."}
	got = Extract([]Item{it}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d12 || got[0].Direction != "not-sighted" {
		t.Fatalf("summary fallback: got %+v, want one not-sighted sighting for %s", got, d12)
	}
}

// A date that appears only beside a foreign mention in the summary is
// not evidence (Saudi Arabia often starts a day before Pakistan).
func TestExtractForeignSummaryDoesNotSupplyDate(t *testing.T) {
	title := "Ruet-e-Hilal Committee announces Rajab moon decision"
	foreign := Item{Publisher: "a", Link: "https://a/1", Title: title,
		Summary: "Saudi Arabia started Rajab on December 11."}
	if got := Extract([]Item{foreign}, decCands, rajab); len(got) != 0 {
		t.Fatalf("a date quoted beside a foreign country must not count, got %+v", got)
	}
	// Positive control: the same summary without the foreign mention reads.
	home := Item{Publisher: "a", Link: "https://a/2", Title: title,
		Summary: "The committee said Rajab begins on December 11."}
	if got := Extract([]Item{home}, decCands, rajab); len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("control: got %+v, want one sighting for %s", got, d11)
	}
	// A date in the headline itself still counts, whatever the summary says.
	titled := Item{Publisher: "a", Link: "https://a/3",
		Title:   "Rajab moon sighted in Pakistan, first Rajab on December 11",
		Summary: "Saudi Arabia started Rajab a day earlier."}
	if got := Extract([]Item{titled}, decCands, rajab); len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("headline date: got %+v, want one sighting for %s", got, d11)
	}
}

// A foreign summary's direction is not evidence either: it must not supply
// the direction the two-source rule requires, and "not sighted" from abroad
// must not suppress a date the domestic headline states.
func TestExtractForeignSummaryDirectionIsNotEvidence(t *testing.T) {
	title := "Rajab moon decision announced, first Rajab on December 11"

	sighted := Item{Publisher: "a", Link: "https://a/1", Title: title,
		Summary: "The hilal was sighted in Saudi Arabia on Thursday."}
	got := Extract([]Item{sighted}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("got %+v, want the headline date %s", got, d11)
	}
	if got[0].Direction != "unknown" {
		t.Fatalf("direction %q came from a Saudi summary; foreign announcements are never evidence", got[0].Direction)
	}

	notSighted := Item{Publisher: "a", Link: "https://a/2", Title: title,
		Summary: "The hilal was not sighted in Saudi Arabia on Thursday."}
	got = Extract([]Item{notSighted}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("foreign not-sighted summary suppressed the headline date: got %+v", got)
	}
	if got[0].Direction != "unknown" {
		t.Fatalf("direction %q came from a Saudi summary; foreign announcements are never evidence", got[0].Direction)
	}
}

// Items a gate drops are listed with the reason, but only when the
// headline names the month or Ruet/Hilal, and the likeliest-genuine reasons
// come first.
func TestRejectedItems(t *testing.T) {
	items := []Item{
		art("a", "Saudi Arabia: Rajab moon sighted, month begins December 11", "https://a/1"),
		art("b", "Rajab moon to be sighted in Pakistan tonight", "https://b/1"),
		art("c", "Maulana Qasim Ali Khan: Rajab moon sighted in Peshawar", "https://c/1"),
		art("d", "Rajab begins Friday, committee announces", "https://d/1"),                   // no moon/sighting word
		art("e", "Rajab moon sighted in Pakistan, first Rajab on December 11", "https://e/1"), // passes: not rejected
		art("f", "Budget talks continue", "https://f/1"),                                      // unrelated: not listed
		art("g", "Senate to meet over moon of discontent", "https://g/1"),                     // rejected but names no month: not listed
	}
	got := RejectedItems(items, rajab, 25)
	want := []struct{ link, reason string }{
		{"https://b/1", reasonPreview},
		{"https://d/1", reasonNoKeyword},
		{"https://c/1", reasonPrivate},
		{"https://a/1", reasonForeign},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %d items", got, len(want))
	}
	for i, w := range want {
		if got[i].Link != w.link || got[i].Reason != w.reason {
			t.Errorf("rejected[%d] = %s/%s, want %s/%s", i, got[i].Link, got[i].Reason, w.link, w.reason)
		}
	}
	if capped := RejectedItems(items, rajab, 2); len(capped) != 2 || capped[0].Reason != reasonPreview {
		t.Errorf("cap: got %+v, want the two most suspicious", capped)
	}
}

// The RejectedItems listing reads the screened text before the "Eid moon"
// fallback claims a headline: a summary naming another month is why the
// item was rejected (no-month-or-hilal), so the title alone must not claim
// the watched month. A plain month spelling in the headline still lists the
// item on its own.
func TestRejectedItemsEidMoonFallbackReadsTheSummary(t *testing.T) {
	shawwal := overrides.HijriMonth{Year: 1448, Month: 10}
	for _, c := range []struct {
		name string
		item Item
		want int
	}{
		{
			name: "summary names another month: not listed",
			item: Item{Publisher: "a", Title: "Eid moon sighted in Pakistan?", Summary: "The committee awaits news for Dhul Hijjah.", Link: "https://a/1"},
			want: 0,
		},
		{
			name: "summary names no month: listed",
			item: Item{Publisher: "a", Title: "Eid moon sighted in Pakistan?", Summary: "The Ruet committee announced the sighting.", Link: "https://a/2"},
			want: 1,
		},
		{
			name: "plain spelling in the headline: listed regardless",
			item: Item{Publisher: "a", Title: "Shawwal moon sighted in Pakistan?", Summary: "The committee awaits news for Dhul Hijjah.", Link: "https://a/3"},
			want: 1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := RejectedItems([]Item{c.item}, shawwal, 25); len(got) != c.want {
				t.Errorf("RejectedItems = %+v, want %d item(s)", got, c.want)
			}
		})
	}
}

// TestBodyEvidence pins the scoping that keeps BodySays from corroborating the
// wrong decision: the body must name the watched month, must not be a
// foreign-only sighting, must not be an explicit historical reference, and a
// not-sighted reading is dropped when a future auxiliary governs it into a
// forecast. The current Rajab / Ruet-e-Hilal positive and negative cases must
// keep working.
func TestBodyEvidence(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		month int
		want  direction
	}{
		{"current sighted", "The Central Ruet-e-Hilal Committee announced the Rajab moon was sighted.", rajab.Month, dirSighted},
		{"current not-sighted", "The Rajab moon was not sighted in Pakistan.", rajab.Month, dirNotSighted},
		{"has-not-been preserved", "The Rajab moon has not been sighted in Pakistan.", rajab.Month, dirNotSighted},
		{"recent announcement", "The Central Ruet-e-Hilal Committee announced minutes ago that the Rajab moon was sighted in Pakistan.", rajab.Month, dirSighted},
		{"could-not report", "The committee announced that the Rajab moon could not be sighted in Pakistan.", rajab.Month, dirNotSighted},
		{"forecast will-not-be", "The Rajab moon will not be sighted in Pakistan tonight.", rajab.Month, dirUnknown},
		{"forecast will-not-be-visible", "The Rajab moon will not be visible in Pakistan tonight.", rajab.Month, dirUnknown},
		{"forecast contraction", "The Rajab moon won't be sighted in Pakistan tonight.", rajab.Month, dirUnknown},
		{"forecast can-not-be", "The Rajab moon can not be seen in Pakistan tonight.", rajab.Month, dirUnknown},
		{"wrong month", "Saudi Arabia: the Shawwal moon was sighted in Makkah.", rajab.Month, dirUnknown},
		{"foreign with watched month", "The Rajab moon was sighted in Saudi Arabia.", rajab.Month, dirUnknown},
		{"historical last year", "The Rajab moon was sighted last year.", rajab.Month, dirUnknown},
		{"foreign with pakistan anchor", "While Saudi Arabia postponed, Pakistan sighted the Rajab moon.", rajab.Month, dirSighted},
		{"sha-ban straight apostrophe", "The Sha'ban moon was sighted in Pakistan.", 8, dirSighted},
		{"sha-ban curly apostrophe", "The Sha’ban moon was sighted in Pakistan.", 8, dirSighted},
		{"no watched month", "The moon was sighted.", rajab.Month, dirUnknown},
		{"empty", "", rajab.Month, dirUnknown},
	}
	for _, c := range cases {
		if got := bodyEvidence(c.body, monthRegexp(c.month)); got != c.want {
			t.Errorf("%s: bodyEvidence(%q) = %s, want %s", c.name, c.body, got, c.want)
		}
	}
}

// TestRejectedItemsBodyEvidence checks that a rejected item whose fetched body
// states an outcome is flagged with that direction (BodySays), so a possible
// false negative reaches a human. The item stays rejected — screening is not
// loosened — and a body that states no outcome leaves BodySays empty.
func TestRejectedItemsBodyEvidence(t *testing.T) {
	const title = "Rajab moon to be sighted in Pakistan tonight"
	items := []Item{
		{Publisher: "a", Title: title, Link: "https://a/1",
			Body: "The Central Ruet-e-Hilal Committee announced the Rajab moon was sighted."},
		{Publisher: "b", Title: title, Link: "https://b/1",
			Body: "The committee is expected to meet tomorrow to announce its decision."},
		{Publisher: "c", Title: title, Link: "https://c/1"},
		{Publisher: "d", Title: title, Link: "https://d/1",
			Body: "The Rajab moon was not sighted in Pakistan."},
	}
	got := RejectedItems(items, rajab, 25)
	if len(got) != 4 {
		t.Fatalf("got %d rejected items, want 4: %+v", len(got), got)
	}
	want := map[string]string{
		"https://a/1": "sighted",
		"https://b/1": "",
		"https://c/1": "",
		"https://d/1": "not-sighted",
	}
	for _, r := range got {
		if r.Reason != reasonPreview {
			t.Errorf("%s: Reason = %q, want %q", r.Link, r.Reason, reasonPreview)
		}
		if r.BodySays != want[r.Link] {
			t.Errorf("%s: BodySays = %q, want %q", r.Link, r.BodySays, want[r.Link])
		}
	}
}

// "expected to" and "likely to" mark a preview only when the headline
// has not stated an outcome before them. A confirmation that goes on to hedge
// about the next event (Ramadan, Shab-e-Meraj, Eid) is still a confirmation.
func TestExtractHedgeAfterStatedOutcome(t *testing.T) {
	shaban := overrides.HijriMonth{Year: 1448, Month: 8}
	cases := []struct {
		name  string
		item  Item
		month overrides.HijriMonth
		want  date.Date
	}{
		{"Tribune-style headline",
			art("a", "Shaban moon sighted in Pakistan, Ramadan expected to start March 1", "https://a/1"), shaban, d11},
		{"named date, hedge about a later event",
			art("a", "Rajab moon sighted in Pakistan, first Rajab on December 11, Shab-e-Meraj expected to fall on January 28", "https://a/1"), rajab, d11},
		{"hedge only in the summary",
			Item{Publisher: "a", Link: "https://a/1",
				Title:   "Rajab moon sighted in Pakistan, first Rajab on December 11",
				Summary: "Officials are expected to announce the Eid date later."}, rajab, d11},
		{"not sighted, then a hedge",
			art("a", "Rajab moon not sighted in Pakistan, Shab-e-Meraj likely to be observed on January 28", "https://a/1"), rajab, d12},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Extract([]Item{c.item}, decCands, c.month)
			if len(got) != 1 || got[0].Candidate != c.want {
				t.Fatalf("got %+v, want one sighting for %s", got, c.want)
			}
		})
	}
}

// The other half of the test above: a hedge with no outcome before it is still
// a preview, and the item is rejected for that reason (not by some other gate).
func TestExtractHedgeWithoutOutcomeIsAPreview(t *testing.T) {
	for _, title := range []string{
		"Rajab moon not expected to be visible in Pakistan tonight", // the outcome spans the hedge
		"Ruet-e-Hilal Committee expected to announce Rajab moon decision, first Rajab likely to be December 11",
		"Rajab moon likely to be seen in Pakistan tonight",
		"Ruet-e-Hilal Committee expected to confirm Rajab moon sighted in Pakistan, first Rajab on December 11", // outcome after the hedge
		"Rajab moon expected to be sighted in Pakistan tonight",
	} {
		it := art("a", title, "https://a/1")
		if _, _, _, reason := screen(it, monthRegexp(7), 7); reason != reasonPreview {
			t.Errorf("%q: reason = %q, want %q", title, reason, reasonPreview)
		}
		if got := Extract([]Item{it}, decCands, rajab); len(got) != 0 {
			t.Errorf("%q: got %+v, want none", title, got)
		}
	}
}

// "No Rajab moon sighted in Pakistan" is the 30-day candidate. Read as
// "sighted" it would have proposed the 29-day date, the opposite of the headline.
func TestExtractNoMonthMoonSighted(t *testing.T) {
	got := Extract([]Item{art("a", "No Rajab moon sighted in Pakistan", "https://a/1")}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d12 || got[0].Direction != "not-sighted" {
		t.Fatalf("got %+v, want one not-sighted sighting for %s", got, d12)
	}
}

func TestMonthRegexpParticlesAndVariants(t *testing.T) {
	tests := map[int][]string{
		4:  {"Rabi al-Sani", "Rabi-us-Thani"},
		5:  {"Jamadi al-Awwal", "Jumadi us Awal"},
		8:  {"Shabban"},
		11: {"Zi Qad"},
		12: {"Dhul Hajj"},
	}
	for month, names := range tests {
		for _, name := range names {
			if !monthRegexp(month).MatchString(name + " moon sighted") {
				t.Errorf("month %d: %q not matched", month, name)
			}
		}
	}
}

// Reports of the announcement often recall the meeting in their summary, which
// must not veto a headline that states the outcome.
func TestMeetingWordingInSummary(t *testing.T) {
	const outcome = "Shaban moon sighted in Pakistan"
	const noOutcome = "Shaban moon: Ruet-e-Hilal committee in Peshawar"
	tests := []struct {
		title, summary, want string
	}{
		{outcome, "The chairman announced the decision after a meeting tonight in Peshawar.", ""},
		{outcome, "The committee, which meets on the 29th of every lunar month, confirmed it.", ""},
		{outcome, "The committee meeting underway in Peshawar.", reasonPreview},
		{outcome, "The committee will meet in Peshawar.", reasonPreview},
		{noOutcome, "A meeting tonight will decide the date.", reasonPreview},
		{outcome + " as committee meets today", "", reasonPreview},
	}
	for _, tc := range tests {
		item := Item{Title: tc.title, Summary: tc.summary, Link: "https://example.com/a"}
		if _, _, _, got := screen(item, monthRegexp(8), 8); got != tc.want {
			t.Errorf("screen(%q, %q) reason = %q, want %q", tc.title, tc.summary, got, tc.want)
		}
	}
}
