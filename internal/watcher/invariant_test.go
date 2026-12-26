package watcher

import (
	"testing"

	"github.com/pakistan-data/hijri/internal/date"
)

// Invariant tests: whole classes of headline variation must not change the
// verdict, rather than pinning one headline at a time. If a new phrasing
// family appears, it should be covered by extending a slot here, not by
// adding one golden case per report.

func TestInvariantAppendedClausesDoNotChangeVerdict(t *testing.T) {
	base := "Rajab moon sighted in Pakistan, first day December 11"
	for _, suffix := range []string{
		"; Suparco had predicted clear skies",           // forecast about the sky
		", the committee rejects the budget bill",       // dispute word, other subject
		"; Ramadan will be announced next month",        // next month's announcement
		", the search was earlier also held in Karachi", // city, separate clause
	} {
		items := []Item{art("a", base+suffix, "https://a/1")}
		got := Extract(items, decCands, rajab)
		if len(got) != 1 || got[0].Candidate != d11 {
			t.Errorf("%q: got %+v, want one sighting for %s", base+suffix, got, d11)
		}
	}
}

func TestInvariantForeignSummaryDoesNotChangeVerdict(t *testing.T) {
	items := []Item{{Publisher: "a", Title: "Rajab moon sighted in Pakistan, first day December 11",
		Summary: "Saudi Arabia had sighted the moon earlier on Thursday.",
		Link:    "https://a/1"}}
	got := Extract(items, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != d11 {
		t.Fatalf("foreign summary changed verdict: got %+v", got)
	}
}

func TestInvariantDateFormatsAgree(t *testing.T) {
	for _, title := range []string{
		"Rajab moon sighted in Pakistan, first day December 11",
		"Rajab moon sighted in Pakistan, first day 11 December",
		"Rajab moon sighted in Pakistan, first day 11th of December",
		"Rajab moon sighted in Pakistan, first day Dec 11",
		"Rajab moon sighted in Pakistan, first day 11 Dec",
		"Rajab moon sighted in Pakistan, first day 11.12.2026",
		"Rajab moon sighted in Pakistan, first day 2026-12-11",
	} {
		got := Extract([]Item{art("a", title, "https://a/1")}, decCands, rajab)
		if len(got) != 1 || got[0].Candidate != d11 || got[0].Rule != "explicit-date" {
			t.Errorf("%q: got %+v, want one explicit-date sighting for %s", title, got, d11)
		}
	}
}

func TestInvariantDirectionSwapsCandidate(t *testing.T) {
	for _, tc := range []struct {
		title string
		want  date.Date
	}{
		{"Rajab moon sighted in Pakistan", d11},
		{"Rajab moon not sighted in Pakistan", d12},
		{"Rajab moon wasn't sighted in Pakistan", d12},
		{"Rajab moon could not be sighted in Pakistan", d12},
		{"No Rajab moon sighted in Pakistan", d12},
		{"Rajab moon sighted in Pakistan, first day December 11", d11},
		{"Rajab moon not sighted in Pakistan, first day December 12", d12},
	} {
		got := Extract([]Item{art("a", tc.title, "https://a/1")}, decCands, rajab)
		if len(got) != 1 || got[0].Candidate != tc.want {
			t.Errorf("%q: got %+v, want one sighting for %s", tc.title, got, tc.want)
		}
	}
}

// The family tests below pin whole classes of headline wording: every slot
// in a family must produce the same verdict, so a new phrasing of a known
// class cannot slip through. The golden corpus pins individual recorded
// headlines; these tests pin the classes those headlines belong to.

const invariantLink = "https://a/1"

// invariantSighting requires the item to produce exactly one sighting for
// want. For a date-less headline the candidate implies the direction: a
// stated sighting survives only the 29-day candidate and a stated
// non-sighting only the 30-day one, so the candidate check is also the
// direction check.
func invariantSighting(t *testing.T, title, summary, link string, want date.Date) {
	t.Helper()
	it := Item{Publisher: "a", Title: title, Link: link, Summary: summary}
	got := Extract([]Item{it}, decCands, rajab)
	if len(got) != 1 || got[0].Candidate != want {
		t.Errorf("%q (summary %q): got %+v, want one sighting for %s", title, summary, got, want)
	}
}

// invariantNoSighting requires the item to produce no sighting at all: a
// gate rejected it, or its wording states no direction a match could rest
// on.
func invariantNoSighting(t *testing.T, title, summary, link string) {
	t.Helper()
	it := Item{Publisher: "a", Title: title, Link: link, Summary: summary}
	if got := Extract([]Item{it}, decCands, rajab); len(got) != 0 {
		t.Errorf("%q (summary %q): got %+v, want no sighting", title, summary, got)
	}
}

// Every past-tense outcome form must read as a sighting, whatever the
// verb: the class is "states the moon was seen", not one verb at a time.
func TestInvariantSightedFormsAgree(t *testing.T) {
	for _, title := range []string{
		"Rajab moon spotted in Pakistan",
		"Rajab moon observed in Pakistan",
		"Rajab moon was seen in Pakistan",
		"Rajab moon has been visible in Pakistan",
		"Rajab moon sighting announced in Pakistan",
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
}

// Every negation form must read as not sighted: the plain negation of each
// outcome word, "never", and the denial that places "nowhere" after the
// outcome word (#95). The contraction and "no + moon word" forms are
// pinned by TestInvariantDirectionSwapsCandidate.
func TestInvariantNotSightedFormsAgree(t *testing.T) {
	for _, title := range []string{
		"Rajab moon not observed in Pakistan",
		"Rajab moon not visible in Pakistan",
		"Rajab moon not spotted in Pakistan",
		"Rajab moon was never seen in Pakistan",
		"Rajab moon sighted nowhere in Pakistan",
	} {
		invariantSighting(t, title, "", invariantLink, d12)
	}
}

// Wordings that mention an outcome without stating one must produce no
// sighting: a future passive, a planned announcement, a future passive
// inside the announcement pair, or no-outcome wording sitting with the
// outcome expression it governs. They fail closed; the month falls to the
// overdue and catch-up path.
func TestInvariantUnstatedOutcomesStateNoDirection(t *testing.T) {
	for _, title := range []string{
		"Rajab moon to be observed in Pakistan",
		"Committee to announce Rajab moon sighting in Pakistan",
		"Rajab moon sighting to be announced in Pakistan",
		"Committee will announce Rajab moon sighting in Pakistan",
		"No evidence of a Rajab moon sighting in Pakistan",
		// rejected as a preview: "to be sighted" is tentative wording
		"Rajab moon fails to be sighted in Pakistan",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
}

// "No doubt", "no dispute" and friends are intensifiers, not denials
// (#52): they must not let "no" reach a moon word and flip a sighting.
func TestInvariantFillerWordsAreNotDenials(t *testing.T) {
	for _, title := range []string{
		"No doubt Rajab moon sighted in Pakistan",
		"No dispute as Rajab moon sighted in Pakistan",
		"There is no question the Rajab moon was sighted in Pakistan",
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
}

// Wording about something else must not cancel a stated sighting: the
// no-outcome reader is clause-scoped (#95), so "unable to" or "no evidence"
// about another subject leaves the direction alone.
func TestInvariantUnrelatedWordingDoesNotCancelDirection(t *testing.T) {
	for _, title := range []string{
		"Rajab moon sighted in Pakistan; officials were unable to attend the briefing",
		"Rajab moon sighted in Pakistan; no evidence of problems at the briefing",
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
}
