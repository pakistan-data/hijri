package watcher

import (
	"regexp"
	"strings"
	"time"

	"github.com/pakistan-data/hijri/internal/overrides"
)

// The matching engine turns screened items into sightings. For each item that
// passed the screening gates (screen in extract.go), extractFeatures reads the
// direction it states and the text the date rules may search; the match rules
// then decide which candidate dates the item names — an explicit date, the
// direction alone, or a weekday resolved against the publish date — and the
// first rule to match a candidate wins.
//
// The golden corpus (testdata/golden/extract.json) pins the exact behaviour
// end to end: a change to the engine must reproduce every recorded sighting.

// features is what the match rules read from one screened item.
type features struct {
	direction  direction
	searchText string
	monthRe    *regexp.Regexp
	// eidFallback is the "Eid moon" naming fallback for this item, decided
	// once from the full screened text (eidMoonFallback): the clause-level
	// context checks reuse it so an isolated clause cannot regain the
	// phrase after an explicit month elsewhere disabled it.
	eidFallback bool
	// explicitContext reports whether the searchable text itself names the
	// watched month, Pakistan or Ruet/Hilal. Screen guarantees one of them
	// in the full text, but when a foreign mention restricts the searchable
	// text to the headline, the headline alone must supply the context —
	// otherwise a bare foreign headline's date could count on a summary's
	// domestic context.
	explicitContext bool
	dirOnly         bool
	published       time.Time
}

// extractFeatures reads the features the match rules decide on.
func extractFeatures(item Item, title, text string, mentionedMonth bool, monthRe *regexp.Regexp, month int, targets []target) features {
	foreign := namesForeignCountry(text)

	// The headline states the outcome; a summary often quotes other
	// announcements ("not sighted in Saudi Arabia"), so it is only a
	// fallback for the direction. A summary that names another country is
	// quoting that country's outcome, which is never evidence about
	// Pakistan's month start — so then the headline alone sets the
	// direction (screen has already guaranteed the headline itself names
	// no foreign country). Without this, two foreign quotes could satisfy
	// the two-source rule's direction requirement, and a foreign "not
	// sighted" could suppress a date the domestic headline states.
	dir := itemDirection(title, text, monthRe)
	if foreign {
		dir = sightingDirectionForMonth(title, monthRe)
	}

	// A summary that mentions another country may quote that country's
	// dates, which can equal a candidate. Then only the headline may name
	// the date. Fails closed.
	searchText := text
	if foreign {
		searchText = title
	}
	// The "Eid moon" fallback is this item's, decided once from the full
	// screened text: the foreign-restricted headline below reuses it, and
	// so do the clause-level checks in ruleExplicitDate.
	eidFallback := eidMoonFallback(text, month)
	explicitContext := pakistanRe.MatchString(searchText) || hilalRe.MatchString(searchText) ||
		(monthRe != nil && monthRe.MatchString(apostrophes.Replace(searchText))) ||
		(eidFallback && eidMoonRe.MatchString(apostrophes.Replace(searchText)))

	// Date-less headlines ("Rajab moon sighted in Pakistan"): the direction
	// alone picks the candidate. Fails closed: needs the watched month,
	// Pakistan/Ruet-Hilal context and no mention of another country.
	//
	// A headline that names a date for either candidate is matched by that
	// date, never by direction alone. Otherwise "sighted" with the
	// 30-day date would skip the 30-day candidate on direction and then give
	// the 29-day candidate a direction-only sighting: a sighting for a date
	// the headline never mentions.
	dirOnly := dir != dirUnknown && mentionedMonth && !namesDate(searchText, item.Published, targets) &&
		(hilalRe.MatchString(text) || pakistanRe.MatchString(text)) &&
		!foreign

	return features{
		direction:       dir,
		searchText:      searchText,
		monthRe:         monthRe,
		eidFallback:     eidFallback,
		explicitContext: explicitContext,
		dirOnly:         dirOnly,
		published:       item.Published,
	}
}

// dateClauseRe splits searchable text for explicit-date matching: clause
// punctuation and sentence ends (a period followed by a capital). It does
// not split on every period, which would break "Dec. 11" and "11.12.2026"
// into pieces no date pattern can match — a period inside an abbreviation
// or a dotted date is not followed by a capital.
var dateClauseRe = regexp.MustCompile(`[,;:!?—–\n]+|\.\s+[A-Z]`)

// matchRule is one way a candidate date can be matched. run returns the
// evidence text it matched, or "" when the rule does not match. The rules are
// evaluated in order and the first to match wins.
type matchRule struct {
	name string
	run  func(f features, t target) string
}

// matchRules lists the date-matching rules; the first to match wins. Only the
// order of the two date rules changes results: direction-only requires the
// item to name no date at all (dirOnly excludes named dates), so it never
// fires where explicit-date or relative-date can match, and a headline
// carrying both an explicit date and a weekday is matched by the explicit
// date.
var matchRules = []matchRule{
	{name: "explicit-date", run: ruleExplicitDate},
	{name: "direction-only", run: ruleDirectionOnly},
	{name: "relative-date", run: ruleRelativeDate},
}

// ruleExplicitDate matches the candidate's compiled date patterns — the
// spellings datePatterns builds for it — in the searchable text, but only
// when that text itself names the watched month, Pakistan or Ruet/Hilal:
// unlike direction-only it must not take its context from a summary that
// the foreign-mention restriction has cut out of the searchable text.
// The date must also sit in a clause that is about a month start: a start
// cue ("first", "begins", "falls"), the watched month, Ruet/Hilal or
// Pakistan. A bare date in an unrelated clause (an event date, a meeting
// date) must not evidence a candidate just because it equals +29/+30.
func ruleExplicitDate(f features, t target) string {
	if !f.explicitContext {
		return ""
	}
	clauses := dateClauseRe.Split(f.searchText, -1)
	for i, clause := range clauses {
		if !hasDateContext(clause, f.monthRe, f.eidFallback) && (i == 0 || !hasDateContext(clauses[i-1], f.monthRe, f.eidFallback)) {
			continue
		}
		for _, re := range t.pats {
			if m := re.FindString(clause); m != "" {
				return m
			}
		}
	}
	return ""
}

// hasDateContext reports whether a clause is about a month start: a start
// cue ("first", "begins", "falls"), the watched month, Ruet/Hilal or
// Pakistan. The preceding clause counts too ("first Rajab on Friday,
// December 11"), but a date separated from any context by a proposition
// clause does not.
func hasDateContext(clause string, monthRe *regexp.Regexp, eidFallback bool) bool {
	normalized := apostrophes.Replace(clause)
	return startCueRe.MatchString(clause) || hilalRe.MatchString(clause) ||
		pakistanRe.MatchString(clause) ||
		(monthRe != nil && monthRe.MatchString(normalized)) ||
		(eidFallback && eidMoonRe.MatchString(normalized))
}

// ruleDirectionOnly lets the direction alone pick the candidate, for headlines
// that state an outcome but name no date.
func ruleDirectionOnly(f features, _ target) string {
	if !f.dirOnly {
		return ""
	}
	return "direction only: " + f.direction.String()
}

// ruleRelativeDate resolves a weekday or "tomorrow" against the publish date.
func ruleRelativeDate(f features, t target) string {
	return relativeMatch(f.searchText, f.published, t.c.Date)
}

// contradicts reports whether the item's direction rules a candidate out:
// "sighted" cannot start a 30-day month, "not sighted" a 29-day one.
func contradicts(d direction, c Candidate) bool {
	return (d == dirSighted && !c.Sighted) || (d == dirNotSighted && c.Sighted)
}

// Extract returns one Sighting per (item, candidate) the match rules can
// evidence, in item order and then candidate order. Items the screening gates
// reject are skipped; candidates the item's direction contradicts are skipped.
func Extract(items []Item, cands []Candidate, month overrides.HijriMonth) []Sighting {
	targets := make([]target, 0, len(cands))
	for _, c := range cands {
		targets = append(targets, target{c: c, pats: datePatterns(c.Date)})
	}
	monthRe := monthRegexp(month.Month)

	var out []Sighting
	for _, item := range items {
		// Google News descriptions are clusters of other outlets' headlines;
		// using them would break the "independent publisher" guarantee.
		title, text, mentionedMonth, ok := considered(item, monthRe, month.Month)
		if !ok {
			continue
		}
		f := extractFeatures(item, title, text, mentionedMonth, monthRe, month.Month, targets)
		// The text a match can rest on without the body: the headline and
		// summary, as screen joins them. Google News items carry neither a
		// body nor a summary in the searchable text.
		baseText := title
		if !isGoogleLink(item.Link) {
			baseText += " " + stripTags(item.Summary)
		}
		for _, t := range targets {
			if contradicts(f.direction, t.c) {
				continue
			}
			matched, ruleName := "", ""
			for _, rule := range matchRules {
				if matched = rule.run(f, t); matched != "" {
					ruleName = rule.name
					break
				}
			}
			if matched != "" {
				// The body supports the match only when the matched text
				// itself is not in the headline or summary: a fetched lead
				// that says nothing about the month ("Subscribe for
				// updates.") must not upgrade a sighting whose date the
				// headline states. Direction-only matches never claim the
				// body: a date in it would have ended the direction-only
				// match, so its date is inferred from the outcome either
				// way.
				evidence := ruleName
				if item.Body != "" && ruleName != "direction-only" &&
					!strings.Contains(baseText, matched) {
					evidence = "body"
				}
				out = append(out, Sighting{
					Item: item, Candidate: t.c.Date,
					MatchedStr: matched, Direction: f.direction.String(),
					Rule: ruleName, Evidence: evidence,
				})
			}
		}
	}
	return out
}
