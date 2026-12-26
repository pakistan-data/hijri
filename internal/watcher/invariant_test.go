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
