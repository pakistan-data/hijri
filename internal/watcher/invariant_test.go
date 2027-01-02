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
		// "After being …" is a completed subordinate outcome, not an
		// unfinished progressive search.
		"Rajab moon photographed after being sighted in Pakistan",
		"Rajab moon photographed after being observed in Pakistan",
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
		// The progressive "being" governs like a future passive: the
		// search is still on, including inside the announcement pair.
		"Rajab moon being observed in Pakistan",
		"Rajab moon being sighted in Pakistan",
		"Rajab moon is being observed in Pakistan",
		"Rajab moon sighting being announced in Pakistan",
		// rejected as a preview: "to be sighted" is tentative wording
		"Rajab moon fails to be sighted in Pakistan",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
}

// Headlines that ask rather than tell are previews even without a "?",
// and a present-tense "Once"/"When" conditional forecasts the decision.
// A past-tense conditional reports it, and stays evidence.
func TestInvariantQuestionAndConditionalHeadlines(t *testing.T) {
	for _, title := range []string{
		"Has the Rajab moon been sighted in Pakistan",
		"Have the Rajab moon been sighted in Pakistan",
		"Is the Rajab moon sighted in Pakistan",
		"Are Rajab moon sightings reported in Pakistan",
		"Was the Rajab moon sighted in Pakistan",
		"Did the Rajab moon get sighted in Pakistan",
		"How was the Rajab moon sighted in Pakistan",
		"Why was the Rajab moon sighted in Pakistan",
		"Once Rajab moon is sighted, Pakistan will mark Shab-e-Meraj",
		"When Rajab moon is sighted, Pakistan will mark Shab-e-Meraj",
		"Once Rajab moon is being sighted, Pakistan will mark Shab-e-Meraj",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
	for _, title := range []string{
		"When Rajab moon was sighted, committee announced first Rajab on December 11",
		"Once Rajab moon was sighted, committee announced first Rajab on December 11",
		// Active past tense reports the same completed outcome.
		"When Pakistan sighted the Rajab moon, committee announced first Rajab on December 11",
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
	// Subject-first "How"/"Why" explain a stated outcome; only inverted
	// question order (auxiliary before the subject) asks.
	invariantSighting(t, "How Pakistan sighted the Rajab moon", "", invariantLink, d11)
	invariantSighting(t, "Why Pakistan announced the Rajab moon sighting", "", invariantLink, d11)
	invariantSighting(t, "Why the Rajab moon was not sighted in Pakistan", "", invariantLink, d12)
}

// Questions ask in any clause, not only at the headline's start, and
// auxiliaries beyond the old "Will/Can" list ask too. A declarative
// fragment opening a later clause with an auxiliary is not a question.
func TestInvariantQuestionInAnyClause(t *testing.T) {
	for _, title := range []string{
		"When will the Rajab moon be sighted in Pakistan",
		"Could the Rajab moon be sighted in Pakistan on Friday",
		"Shall the Rajab moon be sighted in Pakistan",
		"May the Rajab moon be sighted in Pakistan",
		"What will happen when the Rajab moon is sighted in Pakistan",
		"Rajab moon: when will it be sighted in Pakistan",
		"Rajab moon: could it be sighted in Pakistan",
		"Rajab moon: will it be sighted in Pakistan on Friday",
		"Rajab moon: could Rajab moon be sighted in Pakistan",
		"Rajab moon sighted in Pakistan, will Ramadan begin on Friday",
		"Rajab moon: has moon been sighted in Pakistan",
		"Rajab moon: did Ruet confirm the sighting in Pakistan",
		"Rajab moon - was it sighted in Pakistan",
		"May the Rajab moon be sighted in Pakistan",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
	invariantSighting(t, "Rajab moon sighted in Pakistan, was announced by Ruet", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon sighted in Pakistan, has been confirmed by Ruet", "", invariantLink, d11)
	// A calendar date opening the headline is not the auxiliary "May".
	invariantSighting(t, "May 11: Rajab moon sighted in Pakistan", "", invariantLink, d11)
}

// A headline about last year's decision is a recap, whatever rule would
// otherwise match it: direction-only, explicit date or relative date.
func TestInvariantHistoricalHeadlinesAreNotSightings(t *testing.T) {
	for _, title := range []string{
		"On this day last year: Rajab moon sighted in Pakistan",
		"Last year, Rajab moon sighted in Pakistan",
		"Rajab moon sighted in Pakistan last year",
		"Last year's Rajab moon sighting confirmed in Pakistan",
		"Rajab moon sighted in Pakistan last year, first day December 11",
		"Previous year, Rajab moon sighted in Pakistan",
		// A marker earlier in the clause does not exempt a later
		// historical reference.
		"Rajab moon sighted in Pakistan after sunset last year",
		// A comparison carrying its own (opposite) outcome must not
		// let the historical outcome override the current decision.
		"Unlike last year when the moon was not sighted, Rajab moon sighted in Pakistan",
		// The same, split by a comma: the historical outcome sits in
		// a subordinate clause between the reference and the decision.
		"Unlike last year, when the moon was not sighted, Rajab moon sighted in Pakistan",
		"Unlike last year, when Rajab moon was sighted in Pakistan, clouds hamper Ruet committee",
		// Relative openers keep the clause inside the comparison.
		"Unlike last year, during which the moon was not sighted, Rajab moon sighted in Pakistan",
		"Unlike last year, where the moon was not sighted, Rajab moon sighted in Pakistan",
		"Unlike last year, during which Rajab moon was sighted in Pakistan, clouds hamper Ruet committee",
		// Two outcome clauses: unclear which decision is current.
		"Unlike last year, the moon was not sighted then, Rajab moon sighted in Pakistan",
		// A later independent clause stating its own outcome, after
		// the decision preceding the reference.
		"Rajab moon sighted in Pakistan unlike last year: the moon was not sighted then",
		// Searching past a recap introduction for a later outcome.
		"After last year's controversy, a look back: how Rajab moon was sighted in Pakistan",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
	// A trailing comparison with last year states a current decision.
	invariantSighting(t, "Rajab moon sighted in Pakistan today, unlike last year", "", invariantLink, d11)
	// A comparison or sequence marker in the opening clause dates the
	// previous period, not the reported decision.
	invariantSighting(t, "Unlike last year, Rajab moon sighted in Pakistan", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon sighted in Pakistan after last month's 30 days", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon sighted in Pakistan, unlike last year", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon sighted in Pakistan compared to last year", "", invariantLink, d11)
	// A subordinate clause between the reference and the decision
	// states no outcome of its own.
	invariantSighting(t, "Unlike last year, when the committee met, Rajab moon sighted in Pakistan", "", invariantLink, d11)
	// Attribution after a decision that precedes the reference.
	invariantSighting(t, "Rajab moon sighted in Pakistan compared to last year, says Ruet committee", "", invariantLink, d11)
	// A leading time phrase is not a subordinate historical clause.
	invariantSighting(t, "Unlike last year, after sunset Rajab moon sighted in Pakistan", "", invariantLink, d11)
	// The time phrase as its own clause.
	invariantSighting(t, "Unlike last year, after sunset, Rajab moon sighted in Pakistan", "", invariantLink, d11)
	// A trailing date clause states no outcome of its own.
	invariantSighting(t, "Unlike last year, Rajab moon sighted in Pakistan, first day December 11", "", invariantLink, d11)
	// A nominal "moon sighting committee" is not a second outcome.
	invariantSighting(t, "Unlike last year, Rajab moon sighted in Pakistan, moon sighting committee thanks volunteers", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon sighted in Pakistan unlike last year, says moon sighting committee", "", invariantLink, d11)
}

// The reported examples: a historical reference as a comparison or
// sequence marker does not make the decision historical.
func TestInvariantHistoricalComparisonsAreCurrentDecisions(t *testing.T) {
	re := monthRegexp(8) // Shaban
	for _, title := range []string{
		"Shaban moon sighted after last month's 30 days",
		"Unlike last year, Shaban moon sighted in Pakistan",
	} {
		it := Item{Title: title, Link: "https://www.dawn.com/news/1"}
		_, text, _, reason := screen(it, re, 8)
		if reason != "" {
			t.Errorf("screen(%q) reason = %q, want it to pass", title, reason)
		}
		if got := itemDirection(title, text, re); got != dirSighted {
			t.Errorf("itemDirection(%q) = %s, want sighted", title, got)
		}
	}
	// A bare historical reference still dates the decision itself.
	it := Item{Title: "Last year, Shaban moon sighted in Pakistan", Link: "https://www.dawn.com/news/1"}
	if _, _, _, reason := screen(it, re, 8); reason != reasonPreview {
		t.Errorf("screen(\"Last year, Shaban moon sighted in Pakistan\") reason = %q, want %q", reason, reasonPreview)
	}
}

// An unfinished progressive headline is a preview, so a dated summary
// cannot supply the direction and date it never stated: the item must
// not support an agreement. Completed "after being …" headlines are
// not previews and keep their direction (see TestInvariantSightedFormsAgree).
func TestInvariantProgressiveHeadlineWithSummary(t *testing.T) {
	for _, title := range []string{
		"Rajab moon being observed across Pakistan today",
		"Rajab moon being sighted in Pakistan",
		"Rajab moon being seen in Pakistan",
		"Rajab moon being visible in Pakistan",
		"Rajab moon sighting being announced in Pakistan",
		// "After" modifies "sunset", not "being observed": unfinished.
		"After sunset the Rajab moon is being observed in Pakistan",
		// A subjectless continuation carries the previous clause's
		// subject: the moon is still being searched for.
		"Rajab moon: being observed across Pakistan",
		"Rajab moon, being observed across Pakistan",
		"Rajab moon – being observed across Pakistan",
	} {
		invariantNoSighting(t, title, "Rajab moon not sighted in Pakistan, first Rajab December 12", invariantLink)
		invariantNoSighting(t, title, "Rajab moon sighted in Pakistan, first Rajab December 11", invariantLink)
	}
	// A progressive about another event does not veto a completed outcome.
	invariantSighting(t, "Rajab moon sighted in Pakistan, Shab-e-Meraj being observed on January 28", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon not sighted in Pakistan, Shab-e-Meraj being observed on January 28", "", invariantLink, d12)
	// Neither does a subjectless continuation once the headline has
	// stated the outcome: the summary fallback is already closed.
	invariantSighting(t, "Rajab moon sighted in Pakistan, being observed on January 28", "", invariantLink, d11)
	// The completed-outcome state is sticky across an intervening
	// relevant-but-undecided clause.
	invariantSighting(t, "Rajab moon sighted in Pakistan; crescent over Karachi: being observed by residents", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon not sighted in Pakistan; crescent over Karachi: being observed by residents", "", invariantLink, d12)
	// A month-only progressive clause cannot veto a stated outcome,
	// but one that names the moon itself still does.
	invariantSighting(t, "Rajab moon sighted in Pakistan, first Rajab being observed on December 11", "", invariantLink, d11)
	invariantNoSighting(t, "Rajab moon sighted in Pakistan, Rajab moon being observed on December 11", "", invariantLink)
	// "After being …" is not a preview, even when the outcome word is
	// "seen" and states no direction on its own.
	if _, _, _, reason := screen(Item{Publisher: "a", Title: "Rajab moon photographed after being seen in Pakistan", Link: invariantLink}, monthRegexp(7), 7); reason != "" {
		t.Errorf("after-being-seen: reason = %q, want \"\" (not a preview)", reason)
	}
}

// Bare hedges govern only the headline: an unrelated hedge in a summary
// or body does not veto a headline that states no outcome word, and a
// bare hedge governing the headline outcome still rejects it.
func TestInvariantBareHedgeOutsideHeadline(t *testing.T) {
	invariantSighting(t, "Rajab moon first day December 11", "Rain is likely in Punjab.", invariantLink, d11)
	// The body supplies the decision under a headline that states none:
	// an unrelated bare hedge in a later sentence is cut at sentence
	// level, and the sighting survives with or without it.
	for _, body := range []string{
		"Rajab moon sighted in Pakistan, first Rajab December 11.",
		"Rajab moon sighted in Pakistan, first Rajab December 11. Rain is likely in Punjab.",
	} {
		it := Item{Publisher: "a", Title: "Rajab moon announcement in Pakistan", Link: invariantLink, Body: body}
		if got := Extract([]Item{it}, decCands, rajab); len(got) != 1 || got[0].Candidate != d11 {
			t.Errorf("body %q: got %+v, want one sighting for %s", body, got, d11)
		}
	}
	invariantNoSighting(t, "Rajab moon likely sighted in Pakistan", "", invariantLink)
}

// Bare hedges before the outcome are previews, like "likely to" and
// "expected to"; a hedge after a stated outcome does not veto it.
func TestInvariantBareHedges(t *testing.T) {
	for _, title := range []string{
		"Rajab moon likely sighted in Pakistan",
		"Rajab moon reportedly sighted in Pakistan",
		"Rajab moon possibly sighted in Pakistan",
		"Rajab moon likely to have been sighted in Pakistan",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
	invariantSighting(t, "Rajab moon sighted in Pakistan, first Rajab reportedly on December 11", "", invariantLink, d11)
	// A bare hedge that qualifies an unrelated holiday date, not the
	// sighting, does not veto a completed outcome.
	invariantSighting(t, "Shab-e-Meraj likely on January 28 as Rajab moon sighted in Pakistan", "", invariantLink, d11)
	invariantSighting(t, "Shab-e-Meraj likely on January 28, Rajab moon not sighted in Pakistan", "", invariantLink, d12)
	invariantSighting(t, "Rain likely, Rajab moon sighted in Pakistan", "", invariantLink, d11)
}

// "No doubt", "no dispute" and friends are intensifiers, not denials
// (#52): they must not let "no" reach a moon word and flip a sighting.
// Each title keeps the filler exactly one word from the moon word — the
// form the rule must block — so the test fails if the stripping is removed.
func TestInvariantFillerWordsAreNotDenials(t *testing.T) {
	for _, title := range []string{
		"No doubt moon sighted in Pakistan for Rajab",
		"No dispute moon sighted in Pakistan for Rajab",
		"There is no question moon sighted in Pakistan for Rajab",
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

// The forecast and dispute gates are clause-scoped (#122): their wording
// vetoes only in a clause about the watched month's outcome. The same
// words about the sky, the weather or another subject must not change the
// verdict, in either clause order.
func TestInvariantForecastClauseScoping(t *testing.T) {
	base := "Rajab moon sighted in Pakistan, first day December 11"
	for _, title := range []string{
		base + ", the Met Office announced travel advisories",
		base + "; PMD forecasts clear weather for the weekend",
		"Suparco predicted clear skies; " + base, // order must not matter
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
	for _, title := range []string{
		// Positive forecast on purpose: a negative one ("will not be
		// visible") flips the direction and is blocked by the date
		// contradiction anyway, so it would not pin the forecast gate.
		base + "; Suparco predicts a clear night for the Rajab moon",
		base + ", the chances of the Rajab moon being sighted are unlikely",
		// "cannot" normalises to "can not", which the forecast gate reads
		// as a prediction (the golden corpus pins "can't be seen" the same
		// way); "could not be sighted" is past tense and counts, so the
		// asymmetry is deliberate: fail closed on forecast wording.
		"Rajab moon cannot be sighted in Pakistan",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
}

// The dispute gate is clause-scoped like the forecast gate, with one
// addition: a dispute binds back to the relevant clause it qualifies,
// because a dispute trailing a claim disputes it (#122).
func TestInvariantDisputeClauseScoping(t *testing.T) {
	base := "Rajab moon sighted in Pakistan, first day December 11"
	for _, title := range []string{
		base + ", the committee rejects the budget bill",
		base + ", hopes of rain this weekend",
		base + "; a decision awaited on the festival dates",
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
	invariantNoSighting(t, base+"; the committee denies the Rajab moon was sighted", "", invariantLink)
	// A dispute trailing a relevant claim binds back to it.
	invariantNoSighting(t, "Rajab moon sighted in Pakistan; reports unconfirmed", "", invariantLink)
}

// A bare attribution ("PMD says") carries relevance into the clause it
// introduces (#122): the forecast wording sits in the attribution and the
// outcome wording in the next clause. Without the carry-over this item
// would read as a stated denial and produce a not-sighted sighting.
func TestInvariantBareAttributionCarriesRelevance(t *testing.T) {
	invariantNoSighting(t, "PMD says, no Rajab moon sighting in Pakistan", "", invariantLink)
}

// Meeting wording in the headline always marks a preview; in a summary it
// counts only when the headline states no outcome, because reports of the
// announcement recall the meeting that way (#103).
func TestInvariantMeetingWording(t *testing.T) {
	invariantNoSighting(t, "Ruet-e-Hilal Committee meets today, Rajab moon sighted in Pakistan", "", invariantLink)
	// The summary recall must not veto a headline that states the outcome.
	invariantSighting(t, "Rajab moon sighted in Pakistan, first day December 11",
		"The decision was announced after a meeting tonight.", invariantLink, d11)
	// With no outcome in the headline, the summary's meeting wording vetoes
	// the explicit date the headline otherwise states: the control shows
	// the date matching on its own.
	title := "Rajab moon first day December 12"
	invariantSighting(t, title, "", invariantLink, d12)
	invariantNoSighting(t, title, "The committee meets tonight.", invariantLink)
}

// Pre-decision and question wording fails closed even when the item also
// reports or names an outcome: the search is still on, or the headline
// asks rather than tells.
func TestInvariantPreDecisionAndQuestionWordings(t *testing.T) {
	for _, title := range []string{
		"Rajab moon not sighted yet in Pakistan",
		"The search for the Rajab moon continues, so far no announcement, first day December 11",
		"Will the Rajab moon be sighted in Pakistan today?",
		"If the Rajab moon is sighted in Pakistan, Ramadan begins tomorrow",
		"Whether the Rajab moon is visible or not, the first day is December 11",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
}

// A hedge is a preview only when no outcome comes before it: the hedge's
// position relative to the stated outcome decides, not the hedge alone.
func TestInvariantHedgePosition(t *testing.T) {
	invariantNoSighting(t, "Rajab moon expected to be visible tonight", "", invariantLink)
	invariantNoSighting(t, "Rajab moon not expected to be visible", "", invariantLink)
	// Isolates the hedge check: "observed" is not one of the dispute gate's
	// pending-decision forms ("to be visible/seen/sighted"), so only the
	// hedge can reject this item — and only because no outcome precedes it.
	invariantNoSighting(t, "Rajab moon expected to be observed in Pakistan, first day December 11", "", invariantLink)
	invariantSighting(t, "Rajab moon sighted in Pakistan, Ramadan expected to start March 1", "", invariantLink, d11)
}

// Announcements from other countries are never evidence about Pakistan's
// month start, whatever they say (#110). A foreign name in a Google News
// outlet suffix is not the story: the suffix is stripped before the gate.
func TestInvariantForeignAnnouncementsRejected(t *testing.T) {
	for _, title := range []string{
		"Rajab moon sighted in Saudi Arabia, first day December 11",
		"Saudis announce Rajab moon sighted, first day December 11",
		"Rajab moon sighted in the US, first Rajab on December 11",
		"Rajab moon sighted in Turkey, first day December 11",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
	invariantSighting(t, "Rajab moon sighted in Pakistan - Saudi Gazette", "",
		"https://news.google.com/read/Cj04x", d11)
}

// A private committee's report is never the central announcement; the
// summary is searched too, so a private committee quoted there vetoes a
// headline that looks like an announcement.
func TestInvariantPrivateCommitteeRejected(t *testing.T) {
	for _, title := range []string{
		"Popalzai committee announces Rajab moon sighted in Pakistan",
		"Maulana Qasim Ali Khan: Rajab moon sighted in Pakistan",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
	invariantNoSighting(t, "Rajab moon sighted in Pakistan",
		"The Popalzai committee also reported a sighting.", invariantLink)
}

// A zonal report is not the central announcement; a headline referencing
// the central committee — including the Urdu transliteration "Markazi" —
// recalls zonal reports and still passes (#83, #109).
func TestInvariantZonalGate(t *testing.T) {
	invariantNoSighting(t, "Zonal committee reports Rajab moon sighted in Pakistan", "", invariantLink)
	invariantSighting(t, "Central Ruet-e-Hilal Committee, after zonal reports, announces Rajab moon sighted in Pakistan", "", invariantLink, d11)
	invariantSighting(t, "Markazi Ruet-e-Hilal Committee confirms zonal reports, Rajab moon sighted", "", invariantLink, d11)
}

// A city-scoped "not sighted" is an interim local report, and a city
// committee's sighting report is not the central announcement. A national
// scope or a central-committee reference lets them through, as do
// separate clauses for the city and the committee word (#83, #109).
func TestInvariantCityScopedGate(t *testing.T) {
	invariantNoSighting(t, "Rajab moon not sighted in Karachi, first day December 12", "", invariantLink)
	invariantNoSighting(t, "Rajab moon not sighted in Lahore, first day December 12", "", invariantLink)
	invariantNoSighting(t, "Peshawar Ruet-e-Hilal Committee announces Rajab moon sighted", "", invariantLink)
	invariantSighting(t, "Rajab moon not sighted in Pakistan", "", invariantLink, d12)
	invariantSighting(t, "Rajab moon not sighted in Lahore, says the central Ruet committee", "", invariantLink, d12)
	invariantSighting(t, "Central Ruet committee: Rajab moon sighted in Pakistan after Peshawar Ruet committee reports", "", invariantLink, d11)
	invariantSighting(t, "Rajab moon sighted in Karachi, Ruet-e-Hilal Committee announces first day December 11", "", invariantLink, d11)
}

// Announcements often name what follows from the sighting as "will be
// observed". That is not a forecast of the sighting; "the moon will be
// observed" and "will not be observed" are.
func TestInvariantWillBeObserved(t *testing.T) {
	for _, after := range []string{
		"Shab-e-Meraj will be observed on January 5",
		"Ashura will be observed on December 21",
		"first Rajab will be observed on Friday",
		"Eid Miladun Nabi will be observed across the country",
	} {
		invariantSighting(t, "Rajab moon sighted in Pakistan, first day December 11, "+after, "", invariantLink, d11)
		invariantSighting(t, "Rajab moon not sighted in Pakistan, first day December 12, "+after, "", invariantLink, d12)
	}
	for _, forecast := range []string{
		"Rajab moon will be observed on December 11",
		"Rajab moon will not be observed on December 11",
		"Rajab crescent may be easily observed in Pakistan",
		"Rajab moon unlikely to be seen, will not be observed",
		"Rajab moon could be observed tonight",
		"Rajab hilal-e-Rajab will be observed on December 11",
	} {
		invariantNoSighting(t, forecast, "", invariantLink)
	}
}

// A city names a committee only when it sits next to it; elsewhere it says
// where the central committee announced or met.
func TestInvariantCityBesideCommittee(t *testing.T) {
	for _, title := range []string{
		"Rajab moon sighted, Ruet committee announces in Islamabad",
		"Rajab moon sighted: Ruet-e-Hilal Committee chairman says in Islamabad",
		"Ruet-e-Hilal Committee meeting in Islamabad: Rajab moon sighted",
		"Rajab moon sighted, Ruet committee announces in Karachi",
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
	for _, title := range []string{
		"Peshawar Ruet-e-Hilal Committee announces Rajab moon sighted",
		"Peshawar's unofficial committee says Rajab moon sighted",
		"Lahore moon sighting committee: Rajab moon sighted",
		"Ruet committee of Quetta says Rajab moon sighted",
		"Committee in Peshawar says Rajab moon sighted",
		"Ruet committee based in Peshawar says Rajab moon sighted",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
}

// A headline that announces a meeting or a date about the sighting plans
// the announcement and states no outcome, whatever the word order: the
// announcement pair alone ("sighting announced") must not read as a
// direction. Clauses that state the outcome themselves, have the
// announcement verb act on the month, confirm a sighting stated before a
// contextual plan noun, or belong to another subject still produce a
// sighting.
func TestInvariantMeetingPlanHeadlinesStateNoOutcome(t *testing.T) {
	for _, title := range []string{
		"Ruet committee meeting for Rajab moon sighting announced",
		"Ruet committee date announced for Rajab moon sighting",
		"Ruet committee announces meeting for Rajab moon sighting",
		"Committee reported the meeting for Rajab moon sighting",
		"Ruet committee announces a meeting for Rajab moon sighting",
		"Ruet committee announces schedule for Rajab moon sighting",
		"Ruet committee announces venue for Rajab moon sighting",
		"Ruet committee meeting for Rajab moon sighting announced for Thursday",
		"Ruet committee announces date for Rajab moon sighting today",
		"Ruet committee: Rajab moon sighting date announced on Friday",
		"Ruet committee announces failure of Rajab moon sighting",
		"Ruet committee announces Rajab moon sighting schedule",
		"Ruet committee announces Rajab moon sighting dates",
		"Ruet committee meeting confirms Rajab moon sighting arrangements",
		"Ruet committee announces unsuccessful Rajab moon sighting",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
	for _, title := range []string{
		"Ruet committee announces Rajab moon sighting",
		"Rajab moon sighted in Pakistan, Eid date announced",
		"The meeting announced Rajab moon sighted in Pakistan",
		"Meeting announced, Rajab moon sighted in Pakistan",
		"Ruet committee meeting announces Rajab moon sighting",
		"Ruet meeting confirms Rajab moon sighting",
		"Ruet committee meeting in Islamabad confirms Rajab moon sighting",
		"Rajab moon sighting confirmed in Pakistan, no reports from Karachi",
		"Rajab moon sighted in Pakistan despite power failure",
		"After Ruet session Rajab moon sighting confirmed in Pakistan",
		"Ruet session announces venue for observers and confirms Rajab moon sighting",
	} {
		invariantSighting(t, title, "", invariantLink, d11)
	}
}

// Claims, undecided committees and forecasts are not the announcement.
func TestInvariantInterimAndForecastWordingIsNotEvidence(t *testing.T) {
	for _, title := range []string{
		"Rajab moon sighted in parts of Pakistan, committee yet to decide",
		"Residents claim Rajab moon sighted in Pakistan",
		"Residents claiming Rajab moon sighted in Pakistan",
		"False claim: Rajab moon sighted in Pakistan",
		"Rajab moon sighted in Pakistan, Ruet committee still deliberating",
		"Rajab moon sighted in Pakistan, Ruet committee to decide tomorrow",
		"Rajab moon sighted in Pakistan, deliberations are ongoing",
		"Rajab moon not visible in Pakistan tonight: experts",
		"Pakistan has no visible Rajab moon tonight",
		"Rajab moon was visible yesterday; not visible in Pakistan tonight",
	} {
		invariantNoSighting(t, title, "", invariantLink)
	}
}

// Completed deliberations and past-tense visibility reports are
// announcements like any other: the interim and forecast gates veto the
// pending form, not the completed one.
func TestInvariantCompletedFormsAreStillEvidence(t *testing.T) {
	invariantSighting(t, "Ruet announces Rajab moon sighted in Pakistan after deliberations", "", invariantLink, d11)
	invariantSighting(t, "Ruet committee deliberated and announces Rajab moon sighted in Pakistan", "", invariantLink, d11)
	invariantSighting(t, "Ruet confirms Rajab moon was visible in Pakistan tonight", "", invariantLink, d11)
	invariantSighting(t, "Ruet confirms Rajab moon was not visible in Pakistan tonight", "", invariantLink, d12)
	// The contracted form is the same completed report; the apostrophe
	// must not be the reason it is rejected.
	invariantSighting(t, "Ruet confirms Rajab moon wasn't visible in Pakistan tonight", "", invariantLink, d12)
	invariantSighting(t, "Ruet confirms Rajab moon wasn’t visible in Pakistan tonight", "", invariantLink, d12)
}
