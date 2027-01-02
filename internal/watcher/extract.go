package watcher

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

type direction int

const (
	dirUnknown direction = iota
	dirSighted
	dirNotSighted
)

func (d direction) String() string {
	switch d {
	case dirSighted:
		return "sighted"
	case dirNotSighted:
		return "not-sighted"
	}
	return "unknown"
}

type Sighting struct {
	Item       Item      `json:"item"`
	Candidate  date.Date `json:"candidate"`
	MatchedStr string    `json:"matched_str"`
	Direction  string    `json:"direction"`
	// Rule names the match rule that produced the sighting; see the rules
	// in engine.go.
	Rule string `json:"rule"`
	// Evidence is "body" when the matched text itself came from the fetched
	// article lead rather than the headline or summary, and otherwise the
	// rule name: "explicit-date" states the date, "relative-date" derives it
	// from the publish date, and "direction-only" infers it from the outcome
	// alone.
	Evidence string `json:"evidence"`
}

// citiesOutsideCapital lists the major cities other than Islamabad.
const citiesOutsideCapital = `karachi|lahore|rawalpindi|peshawar|quetta|multan|faisalabad|abbottabad|sialkot|gujranwala|hyderabad`

// pktLoc is a fixed zone: Pakistan has no DST, and this avoids needing tzdata.
var pktLoc = time.FixedZone("PKT", 5*3600)

// The word lists the announcement-pair and meeting-plan patterns combine.
const (
	// announcementVerbWords are the finite and past announcement forms
	// that tie a "sighting" noun to a decision ("sighting announced",
	// "committee announces … sighting"). The noun "announcement" and a
	// bare "reports" label the event or the wait, not the committee's
	// decision, and are not in the list.
	announcementVerbWords = `announce[sd]?|reported|confirm(?:s|ed)?|declare[sd]?`
	// planNounWords are the nouns a clause can announce instead of an
	// outcome: a meeting to be held, a date, a venue, a schedule.
	planNounWords = `meeting|dates?|schedule|venue|session|timing|arrangements`
)

var (
	tagRe   = regexp.MustCompile(`<[^>]*>`)
	hilalRe = regexp.MustCompile(`(?i)\b(?:ruet|hilal)\b`)
	// Positive outcome forms beyond "sighted". notSightedRe is checked
	// first, so negated forms of these still read as not-sighted.
	// "sighted", "spotted" and "observed" are past-tense outcome words and
	// stand alone; "seen"/"visible" need a past auxiliary ("was seen",
	// "has been visible"), since present/future forms are forecasts
	// ("moon visible tonight"); the noun "sighting" needs an announcement
	// verb nearby ("sighting announced"), since a bare "moon sighting"
	// names the event, not its outcome. The verb must be a finite or past
	// form: the noun "announcement" and a bare "reports" label the event
	// or the wait, not the committee's decision ("sighting announcement
	// shortly", "collecting moon sighting reports").
	outcomeVerbRe = regexp.MustCompile(`(?i)\b(?:sighted|spotted|observed)\b`)
	outcomePastRe = regexp.MustCompile(`(?i)\b(?:was|were|has been|have been|had been)\s+(?:\w+\s+){0,2}?(?:seen|visible)\b`)
	// The announcement pair: "sighting" tied to an announcement verb in
	// either order ("sighting announced", "committee announces … sighting").
	// The capture groups hold what sits between the two words. In a
	// verb-first pair a preposition there means the verb acts on something
	// else and the sighting is only its object ("announces failure of the
	// sighting", "announces venue for the sighting"), so the pair states
	// no outcome; in a noun-first pair the preposition belongs to the noun
	// phrase itself ("sighting of the crescent announced") and does not
	// block.
	announcedPairRe = regexp.MustCompile(`(?i)\bsighting\b([^.!?]{0,40}?)\b(?:` + announcementVerbWords + `)\b` +
		`|\b(?:` + announcementVerbWords + `)\b([^.!?]{0,40}?)\bsighting\b`)
	// gapPrepositionRe is a preposition that can sit between an
	// announcement verb and the word it is matched with: the verb's object
	// is whatever precedes the preposition, and the outcome word or plan
	// noun after it is only the preposition's object.
	gapPrepositionRe = regexp.MustCompile(`(?i)\b(?:for|of|after|about|regarding|concerning|re|upon|before|behind|towards?|against)\b`)
	// Failure wording inside a pair's gap describes what the verb acts on:
	// "announces failure of the sighting", "announces unsuccessful Rajab
	// moon sighting" — the announcement names the outcome's absence, so
	// the pair states no outcome. A failure about something else
	// ("sighted in Pakistan despite power failure") does not sit in a gap
	// and does not cancel the stated outcome.
	failureWordRe = regexp.MustCompile(`(?i)\b(?:failure|unsuccessful)\b`)
	// The committee's own name pairs "Sighting" with an announcement verb
	// ("Moon Sighting Committee announces …") without stating an outcome;
	// the phrase is reduced to its head noun before pairing.
	sightingBodyRe = regexp.MustCompile(`(?i)\bmoon[\s-]+sighting\s+(committee|body)\b`)
	// "No reports … received" and "not … confirmed" report the wait, not
	// the decision: they veto the announcement pair anywhere in the text.
	nothingHeardRe = regexp.MustCompile(`(?i)\bno\s+(?:reports?|testimon\w+|witness\w*)\b|\bnot\s+(?:been\s+|be\s+)?(?:announced|reported|confirmed|received)\b`)
	// outcomeWordRe is the loose form used only to tell whether a clause
	// is about an outcome at all (clause relevance, hedge position).
	outcomeWordRe = regexp.MustCompile(`(?i)\b(?:sighted|sighting|seen|visible|spotted|observed)\b`)
	// "No evidence of a sighting" and "fails to be sighted" mention an
	// outcome word without stating an outcome; leave them unknown (they
	// fail closed at agreement) rather than reading them as sightings —
	// but only where the wording sits with the outcome expression it
	// governs (noOutcomeGoverns): wording about something else ("officials
	// unable to attend briefing", "sighted despite power failure") must not
	// cancel a stated sighting. Failure wording ("failure",
	// "unsuccessful") is not in this list: it only states no outcome where
	// it governs an announcement pair (failureWordRe), so it cannot cancel
	// an outcome word sharing its clause.
	noOutcomeRe = regexp.MustCompile(`(?i)\b(?:no evidence|no sign|fails? to|failed to|unable to)\b`)
	// planNounRe matches the plan nouns on their own, where a pattern
	// needs the noun without an announcement verb beside it (a trailing
	// plan object, a pair's gap).
	planNounRe = regexp.MustCompile(`(?i)\b(?:` + planNounWords + `)\b`)
	// A future, conditional or obligating auxiliary governs an outcome word
	// into a forecast: "to be observed", "will be spotted", "must be
	// sighted", "sighting to be
	// announced" — modifiers between the auxiliary and the word ("to be
	// officially observed") and "have" ("would have been observed") do not
	// change that. The progressive "being" governs the same way, with no
	// auxiliary needed: the search is still on ("moon being observed",
	// "is being sighted") — unless "after" precedes the "being", which
	// marks a completed subordinate outcome ("photographed after being
	// sighted") rather than an unfinished search. Past auxiliaries
	// ("was observed", "has been sighted") and bare past forms ("moon
	// spotted", "sighting announced") are outcomes. The anchored forms
	// govern the word right after them (see futurePassiveBefore); the
	// in-span form covers the announcement pair, whose auxiliary sits
	// between the two words.
	futurePassiveAuxRe = regexp.MustCompile(`(?i)\b(?:to|will|may|might|can|could|should|would|must)\s+(?:have\s+)?(?:be|been)\s+(?:\w+\s+){0,2}$`)
	beingBeforeRe      = regexp.MustCompile(`(?i)\bbeing\s+(?:\w+\s+){0,2}$`)
	// afterBeingRe matches "after" immediately before "being": only then
	// does it mark a completed subordinate outcome ("after being
	// sighted"). An "after" earlier in the clause ("After sunset … is
	// being observed") modifies something else.
	afterBeingRe          = regexp.MustCompile(`(?i)\bafter\s+$`)
	futurePassiveWithinRe = regexp.MustCompile(`(?i)\b(?:to|will|may|might|can|could|should|would|must)\s+(?:have\s+)?(?:be|been)\b|\bbeing\b`)
	// plannedRe governs an announcement verb into a plan: "Committee to
	// announce … sighting", "will report", "is to confirm". The
	// announcement pair states an outcome only when no future auxiliary
	// plans it.
	plannedRe = regexp.MustCompile(`(?i)\b(?:to|will|may|might|can|could|should|would)\s+(?:\w+\s+){0,2}$`)
	// "no moon sighted", "no Rajab moon sighted" and "no moon was sighted":
	// one adjective may sit between "no" and the moon word, and auxiliaries
	// may sit between the moon word and the outcome. "never" negates the
	// same way ("was never seen"). "nowhere" can also
	// follow the outcome — "moon sighted nowhere in Pakistan" is a denial
	// ("not sighted anywhere"), not a sighting. There the negation must sit
	// right next to the outcome word: a "nowhere" further away ("moon
	// sighted, committee nowhere near a decision") must not flip a stated
	// sighting into a denial. The outcome list covers every positive form
	// outcomeVerbRe reads, or a negated "not observed" would fall through
	// to the positive reader and invert.
	notSightedRe = regexp.MustCompile(`(?i)\b(?:not|nowhere|never)\b(?:\W+\w+){0,3}?\W+(?:sighted|sighting|seen|visible|spotted|observed)\b` +
		`|\bno\W+(?:sighted|sighting|seen|visible|spotted|observed)\b` +
		`|\bno\b(?:\W+\w+){0,1}?\W+(?:moon|crescent|hilal)\b(?:\W+\w+){0,3}?\W+(?:sighted|sighting|seen|visible|spotted|observed)\b` +
		`|\b(?:sighted|sighting|seen|visible|spotted|observed)\b\W+nowhere\b`)
	// bodyEvidence (the BodySays diagnostic) is stricter than sightingDirection:
	// a body only corroborates the watched decision when it is not an explicit
	// historical reference ("last year" — but a "minutes ago" announcement is the
	// current decision), and a not-sighted reading is discarded when a future
	// auxiliary governs it into a forecast ("will not be sighted" predicts; "was
	// not sighted" and "could not be sighted" report). Screening still uses the
	// loose sightingDirection.
	// The possessive form counts too ("last year's Shaban sighting"):
	// a recap of another year's decision is not the watched one.
	historicalRe  = regexp.MustCompile(`(?i)\b(?:last|previous|prior)\s+(?:year|month|week)(?:['’]s)?\b`)
	forecastNegRe = regexp.MustCompile(`(?i)\b(?:will|wo|can|ca|may|might)\b\W+(?:\w+\W+){0,2}?\bnot\b\W+(?:\w+\W+){0,2}?\b(?:be|been)\b`)
	// Contractions hide "not" from notSightedRe: "wasn't sighted" and
	// "couldn't be seen" must read as not-sighted, not as sighted by the
	// leftover "sighted"/"seen".
	contractionRe = regexp.MustCompile(`(?i)\b([a-z]+)n['’]t\b`)
	cannotRe      = regexp.MustCompile(`(?i)\bcannot\b`)
	// "no doubt", "no dispute" and friends are intensifiers, not denials:
	// they must not let "no" reach a moon word in notSightedRe, or "no doubt
	// moon sighted" reads as not sighted.
	noFillerRe = regexp.MustCompile(`(?i)\bno\s+(?:doubt|dispute|confusion|controversy|question|difference|disagreement)\b`)
	// "if"/"whether" mark a preview in a headline but are common in body text.
	tentativeTitleRe = regexp.MustCompile(`(?i)\b(?:if|whether)\b`)

	// Pre-decision wording: the search is still on, so the outcome is not
	// final and never evidence ("Rajab moon not sighted yet", "so far").
	// Headline-only, like tentativeTitleRe: the words are common in body
	// text. normalizeNegations runs first, so stripped filler ("no doubt")
	// cannot feed the negation.
	preDecisionRe = regexp.MustCompile(`(?i)\bso\s+far\b|\b(?:not|nowhere|no)\b(?:\W+\w+){0,3}?\W+yet\b`)
	// A headline asks a question even without a "?", in any clause, not
	// only at its start: "Will Shaban moon be sighted in Pakistan today",
	// "Has the Shaban moon been sighted in Pakistan", "Rajab moon: when
	// will it be sighted in Pakistan". A wh-word asks only in inverted
	// question order, auxiliary before the subject ("How was the Shaban
	// moon sighted", "When will the moon be sighted"): subject-first
	// forms explain a stated outcome ("How Pakistan sighted the Shaban
	// moon", "Why the Shaban moon was not sighted") and are left as
	// evidence. "Once"/"When" conditionals are not questions, but a
	// present-tense outcome after them forecasts the decision; those are
	// left to conditionalPreview below.
	//
	// questionHeadline applies the patterns clause by clause. The first
	// clause keeps the old title-start rule (any interrogative auxiliary
	// opening the headline asks, whatever follows), except a calendar
	// date ("May 17: …", where "May" is a month, not an auxiliary). A
	// later clause opening with an auxiliary asks only when the
	// auxiliary governs an inverted subject — a determiner, pronoun or
	// noun ("could it be sighted", "will the moon be sighted", "has
	// moon been sighted", "did Ruet confirm") or a month name ("could
	// Rajab moon be sighted") — so a declarative fragment ("…, was
	// announced by Ruet", "…, has been confirmed by Ruet") is not
	// mistaken for one: "be"/"been" alone does not establish question
	// order.
	questionStartAuxRe = regexp.MustCompile(`(?i)^(?:will|can|could|shall|should|may|might|would|has|have|had|is|are|was|were|do|does|did)\b`)
	questionWhRe       = regexp.MustCompile(`(?i)^(?:when|where|why|how|what|who)\s+(?:was|were|is|are|did|do|does|has|have|had|will|would|can|could|shall|should|may|might|get|gets|got|been|being)\b`)
	questionAuxRe      = regexp.MustCompile(`(?i)^(?:will|can|could|shall|should|may|might|would|has|have|had|is|are|was|were|do|does|did)\s+(?:the|a|an|it|this|that|these|those|get|gets|got)\b`)
	questionNounRe     = regexp.MustCompile(`(?i)^(?:will|can|could|shall|should|may|might|would|has|have|had|is|are|was|were|do|does|did)\s+(?:moon|crescent|hilal|ruet|committee|pakistan)\b`)
	// datePrefixRe matches a calendar-date clause ("May 17", "Dec 11"),
	// whose month name must not read as the auxiliary "May".
	datePrefixRe = regexp.MustCompile(`(?i)^(?:january|february|march|april|may|june|july|august|september|october|november|december|jan|feb|mar|apr|jun|jul|aug|sep|sept|oct|nov|dec)\s+\d{1,2}\b`)
	// spacedHyphenRe matches a hyphen set off by whitespace, which
	// questionHeadline and historicalHeadline treat as a clause break.
	// "Ruet-e-Hilal" has no spaces and stays whole. clauseRe itself is
	// left unchanged, so other clause-based gates do not change.
	spacedHyphenRe = regexp.MustCompile(`\s+-\s+`)

	// "to be sighted tonight" reads as a sighting to outcomeVerbRe, so future-tense
	// forms are previews too. "could not be sighted" does not match: "not" sits
	// between the words.
	tentativeRe = regexp.MustCompile(`(?i)\b(?:will meet|to meet|meeting underway|(?:to|will|may|might|can|could|should|would) be sighted)\b`)

	// "meets on Friday" / "meeting tonight" / "meets tomorrow" / "committee
	// convenes tomorrow" announces the meeting, not its outcome. Reports of
	// the outcome often recall the meeting the same way in their summary, so
	// see meetingPreview for when this wording counts.
	meetingTimeRe = regexp.MustCompile(`(?i)\b(?:meets? (?:today|tonight|tomorrow|on)|meeting (?:today|tonight|tomorrow|on)|convenes? (?:today|tonight|tomorrow|on)|convening)\b`)

	// meetingPlanRe pairs an announcement verb with a plan noun — a
	// meeting to be held, a date, a venue, a schedule: the clause reports
	// the plan, not the outcome of the watched month. Both orders are
	// loose up to 40 characters, because the pair can span the clause or
	// the plan noun can trail the month phrase it modifies ("announced
	// the meeting date", "meeting for Shaban moon sighting announced",
	// "announces Rajab moon sighting schedule"); see meetingPlanPreview
	// for when a pair is a plan.
	meetingPlanRe = regexp.MustCompile(`(?i)\b(?:` + announcementVerbWords + `)\b[^.!?]{0,40}?\b(?:` + planNounWords + `)\b` +
		`|\b(?:` + planNounWords + `)\b[^.!?]{0,40}?\b(?:` + announcementVerbWords + `)\b`)

	// Hedges are previews only when no outcome comes before them:
	// "Shaban moon sighted, Ramadan expected to start March 1" reports a
	// sighting, "Rajab moon not expected to be visible" and "committee expected
	// to announce" do not. "expected to" / "likely to" are read across the
	// whole searched text, as before; bare hedges ("likely sighted",
	// "reportedly sighted", "possibly sighted") hedge the headline outcome
	// itself and are read in the headline only, so an unrelated hedge in
	// a summary or body ("Rain is likely in Punjab") cannot veto a
	// headline that states no outcome word. See hedgedPreview.
	hedgeRe     = regexp.MustCompile(`(?i)\b(?:expected to|likely to)\b`)
	bareHedgeRe = regexp.MustCompile(`(?i)\b(?:likely|reportedly|possibly)\b`)

	// forecastRe marks a headline that predicts the sighting instead of
	// reporting it. "Moon will not be visible, says Suparco" would otherwise
	// read as not sighted, and "can be easily sighted" as sighted. It is matched
	// against the headline only, after normalizeNegations ("won't" is "wo not"),
	// because reports of the announcement often recall the forecast in their
	// summary.
	// "observed" is also how announcements name what follows from them ("Eid
	// will be observed on Friday"), so on its own it is not a forecast: only a
	// negated form or one whose subject is the moon is.
	forecastRe = regexp.MustCompile(`(?i)\b(?:suparco|pmd|met\s+(?:office|department)|meteorologi\w*|forecast\w*|predict\w*|chances?|possibility|unlikely|impossible)\b` +
		`|\b(?:will|wo|can|ca|may|might)\s+(?:not\s+)?be\s+(?:\w+\s+)?(?:visible|seen|sighted|spotted)\b` +
		`|\b(?:will|wo|can|ca|may|might)\s+not\s+be\s+(?:\w+\s+)?observed\b` +
		`|\b(?:moon|crescent|hilal)(?:-[\w-]+)?\s+(?:will|can|may|might|could)\s+be\s+(?:\w+\s+)?observed\b`)

	// disputeRe marks a headline that disputes or defers the decision instead
	// of reporting it: denials ("Officials deny reports … sighted"), fake or
	// unconfirmed claims, hopes ("Hopes of … being sighted"), an interim
	// meeting ("Ruet meeting continues"), a pending outcome ("decision
	// awaited", the moon "to be seen") or a report that is contested or
	// undecided ("false claim", "residents claim … sighted", a committee
	// "yet to decide", "still deliberating" — the ongoing form only, since
	// "after deliberations" reports a completed decision — an "official
	// announcement shortly"). It is matched against the headline only, like
	// forecastRe — a dispute word in the summary does not veto — and it is
	// fail-closed: a genuine announcement that recalls a fake claim in its
	// headline is rejected too, with the overdue and catch-up runs as the
	// backstop.
	disputeRe = regexp.MustCompile(`(?i)\b(?:den(?:y|ies|ied|ial)|rejects?|rejected|refutes?|refuted|fake|unconfirmed|hopes?)\b` +
		`|\b(?:meeting\s+(?:continues|underway)|continues?\s+(?:its\s+)?meeting|await(?:s|ed|ing)?|to\s+be\s+(?:\w+\s+)?(?:visible|seen|sighted))\b` +
		`|\b(?:false|claim(?:s|ed|ing)?|rumou?rs?|deliberating|under\s+deliberation|deliberations?\s+(?:(?:are|is|still|being)\s+)*(?:underway|ongoing|continues?)|to\s+decide|yet\s+to\s+(?:decide|confirm)|official\s+announcement\s+(?:shortly|soon))\b`)

	// expertRe marks a headline that quotes a forecaster instead of the
	// committee: a prediction attributed to astronomers or a space agency,
	// not the committee's decision.
	expertRe = regexp.MustCompile(`(?i)\b(?:experts?|astronomers?|astronomy|space\s+agency)\b`)

	// The forecast gate reads each occurrence of "visible" separately:
	// "tonight" up to 40 characters after a visibility word, with no
	// sentence punctuation between, makes it a prediction of the night's
	// sky rather than the committee's report. Tense decides — a completed
	// past outcome ("was visible", "has not been visible") reports like any
	// other, so expertForecast exempts only an occurrence governed by a
	// past auxiliary. One completed phrase must not exempt a separate
	// later prediction ("was visible yesterday; not visible … tonight").
	visibleWordRe  = regexp.MustCompile(`(?i)\bvisible\b`)
	tonightAfterRe = regexp.MustCompile(`(?i)^[^.!?]{0,40}\btonight\b`)
	// pastAuxRe finds the auxiliary that turns a visibility report into a
	// completed outcome ("was", "wasn't", "has been"), in the words just
	// before the match, the way plannedBefore reads announcement verbs.
	// "has"/"have"/"had" count only with "been": "has no visible moon" is
	// possession, not a completed outcome.
	pastAuxRe = regexp.MustCompile(`(?i)\b(?:was|were)(?:n['’]t)?\s+(?:\w+\s+){0,2}$` +
		`|\b(?:has|have|had)(?:n['’]t)?\s+(?:\w+\s+){0,2}?been\s*$`)

	// zonalRe marks a report from a zonal body. Only the central committee's
	// announcement is evidence, so a headline naming a zonal body is rejected
	// unless it also references the central committee — a genuine announcement
	// can recall zonal reports. Headline only: summaries quote zonal bodies as
	// context all the time.
	zonalRe = regexp.MustCompile(`(?i)\bzonal\b`)
	// centralCommitteeRe is a reference to the central committee — "central
	// Ruet-e-Hilal Committee", "central committee", or the Urdu
	// transliteration "Markazi Ruet-e-Hilal Committee" — not the geographic
	// "central" of a city or region. The zonal gate's exception and the city
	// gate's national scope both need the reference: an isolated "central"
	// would let "not sighted in central Karachi: zonal …" through.
	centralCommitteeRe = regexp.MustCompile(`(?i)\b(?:central|markazi)\s+(?:ruet|hilal|committee|body)\b`)
	// majorCityRe names the major cities whose "not sighted" headlines are
	// interim local reports, not the central announcement: central
	// announcements are national ("not sighted in Pakistan", "in the country"),
	// and a city-scoped one is the interim-report signature. The list is
	// small and maintained by hand. Headline only: summaries carry datelines
	// for every story ("KARACHI: …").
	majorCityRe = regexp.MustCompile(`(?i)\b(?:` + citiesOutsideCapital + `|islamabad)\b`)
	// cityCommitteeRe matches a city that names a committee: directly before
	// it ("Peshawar Ruet-e-Hilal Committee") or as "committee of/in <city>".
	// A city elsewhere in the headline is where something happened ("Ruet
	// committee announces in Islamabad"). "committee in Islamabad" is left
	// out because the central committee is often described that way.
	cityCommitteeRe = regexp.MustCompile(`(?i)\b(?:` + citiesOutsideCapital + `|islamabad)(?:['’]s)?` +
		`(?:[\s-]+(?:based|zonal|district|local|private|unofficial|city|moon[\s-]+sighting))*[\s-]+(?:ruet|hilal|committee)\b` +
		`|\bcommittee\s+of\s+(?:` + citiesOutsideCapital + `|islamabad)\b` +
		`|\bcommittee\s+(?:based\s+)?in\s+(?:` + citiesOutsideCapital + `)\b`)
	// nationalScopeRe is the country scope a not-sighted headline may name;
	// a central-committee reference counts as scope too, checked separately
	// with centralCommitteeRe.
	nationalScopeRe = regexp.MustCompile(`(?i)\b(?:pakistan|country)\b`)

	weekdayRe   = regexp.MustCompile(`(?i)\b(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	tomorrowRe  = regexp.MustCompile(`(?i)\b(day\s+after\s+)?tomorrow\b`)
	todayRe     = regexp.MustCompile(`(?i)\btoday\b`)
	yesterdayRe = regexp.MustCompile(`(?i)\byesterday\b`)
	// A negation governing "today"/"yesterday" excludes that day: "first
	// Rajab is not today but tomorrow" must not evidence the publish day.
	// normalizeNegations runs first, so contractions are expanded here too.
	negRelativeRe = regexp.MustCompile(`(?i)\b(?:not|never)\b(?:\W+\w+){0,2}?\W+(?:today|yesterday)\b`)
	// "1st" is a start cue like "first": "1st Rajab on Sunday".
	startCueRe = regexp.MustCompile(`(?i)\b(?:begin|begins|start|starts|commence|commences|fall|falls|observed|first|1st)\b`)
	pakistanRe = regexp.MustCompile(`(?i)\bpakistan\b`)
	// Announcements from other countries are never evidence about Pakistan's
	// month start, whatever date they name.
	foreignRe = regexp.MustCompile(`(?i)\b(?:saudi\w*|ksa|uae|emirates|gulf|oman|kuwait|qatar|bahrain|gcc|indonesia|malaysia|india|indian|bangladesh|afghanistan|iran|egypt|` +
		`makkah|mecca|madinah|medina|haramain|arab|turkey|turkiye|morocco|brunei|singapore|sri\s+lanka|uk|britain|south\s+africa|jordan|iraq|yemen|middle\s+east|` +
		`emirati|omani|kuwaiti|qatari|bahraini|turkish|iranian|afghan|bangladeshi|malaysian|indonesian|british|lankan|egyptian|moroccan|jordanian|iraqi|yemeni|` +
		`australia|australian|canada|canadian|japan|japanese|nigeria|nigerian|tunisia|tunisian|` +
		`riyadh|jeddah|dubai|abu\s+dhabi|sharjah|muscat|doha|cairo|tehran|kabul|dhaka|delhi|mumbai|colombo|london|ankara|istanbul|jakarta|kuala\s+lumpur|` +
		`america\w*|united\s+states|new\s+york|los\s+angeles|chicago|houston|washington|california|texas|florida|toronto|ottawa|vancouver|sydney|melbourne|auckland|` +
		`england|scotland|wales|ireland|irish|europe|european|africa|african|brazil|brazilian|mexico|mexican|argentina|chile|peru|colombia|venezuela|` +
		`spain|spanish|france|french|germany|german|italy|italian|portugal|portuguese|netherlands|dutch|belgium|switzerland|sweden|swedish|norway|norwegian|denmark|danish|finland|finnish|poland|polish|greece|greek|russia|russian|ukraine|china|chinese|` +
		`thailand|thai|vietnam|philippines|filipino|nepal|bhutan|mongolia|uzbekistan|kazakhstan|turkmenistan|kyrgyzstan|tajikistan|azerbaijan|armenia|georgia|somalia|somaliland|ethiopia|kenya|zimbabwe|ghana|senegal|algeria|libya|sudan|lebanon|lebanese|syria|syrian|palestine|palestinian|` +
		`tokyo|beijing|shanghai|hong\s+kong|seoul|bangkok|manila|madrid|paris|berlin|rome|amsterdam|stockholm|oslo|copenhagen|helsinki|warsaw|athens|moscow|kyiv|lagos|accra|nairobi)\b`)
	// "US"/"U.S." need their own case-sensitive pattern: inside the (?i) list
	// above, "US" would also match the pronoun "us".
	usRe        = regexp.MustCompile(`\b(?:US|U\.S)\b`)
	privateRe   = regexp.MustCompile(`(?i)\b(?:popalzai|qasim\s+ali\s+khan)\b`)
	apostrophes = strings.NewReplacer("'", "", "\u2019", "", "\u2018", "", "\u02bf", "", "\u02bb", "")
)

// namesForeignCountry reports whether text names another country. The
// case-sensitive "US"/"U.S." pattern lives outside foreignRe so the (?i) list
// cannot match the pronoun "us".
func namesForeignCountry(text string) bool {
	return foreignRe.MatchString(text) || usRe.MatchString(text)
}

// target is a candidate date with its compiled date patterns.
type target struct {
	c    Candidate
	pats []*regexp.Regexp
}

// namesDate reports whether text names the date of any candidate, explicitly
// or relative to the publish date.
func namesDate(text string, published time.Time, targets []target) bool {
	for _, t := range targets {
		if relativeMatch(text, published, t.c.Date) != "" {
			return true
		}
		for _, re := range t.pats {
			if re.MatchString(text) {
				return true
			}
		}
	}
	return false
}

// clauseRe splits a headline into clauses on the punctuation that separates
// them. Hyphens are word-internal ("Ruet-e-Hilal") and never split.
var clauseRe = regexp.MustCompile(`[,.;:!?—–\n]+`)

// relativeMatch resolves "Friday" / "tomorrow" / "day after tomorrow" against
// the item's publish date (in PKT). It only fires when the target is 0-2 days
// after publication and one clause holds both a start cue ("begins", "first",
// ...) and the weekday. The cue must share the clause with the weekday: in
// "…committee meets Friday, first Rajab expected on Saturday" the Friday names
// the meeting, and matching it would report a month start the headline never
// states (it could also feed both candidates from one item).
func relativeMatch(text string, published time.Time, target date.Date) string {
	if published.IsZero() {
		return ""
	}
	p := published.In(pktLoc)
	pubDay := date.Date{Year: p.Year(), Month: int(p.Month()), Day: p.Day()}
	ahead := target.ToJDN() - pubDay.ToJDN()

	wd := strings.ToLower(time.Date(target.Year, time.Month(target.Month), target.Day,
		0, 0, 0, 0, time.UTC).Weekday().String())
	for _, clause := range clauseRe.Split(text, -1) {
		if !startCueRe.MatchString(clause) {
			continue
		}
		// "today"/"yesterday" name the publish day itself, so they can
		// match a candidate one day behind publication, which the
		// 0-2-day window below excludes for weekdays and "tomorrow".
		// A negation governing them ("not today") excludes the day.
		norm := normalizeNegations(clause)
		if todayRe.MatchString(clause) && pubDay == target && !negRelativeRe.MatchString(norm) {
			return "today"
		}
		if yesterdayRe.MatchString(clause) && pubDay.AddDays(-1) == target && !negRelativeRe.MatchString(norm) {
			return "yesterday"
		}
		if ahead < 0 || ahead > 2 {
			continue
		}
		for _, m := range weekdayRe.FindAllString(clause, -1) {
			if strings.ToLower(m) == wd {
				return m
			}
		}
		for _, m := range tomorrowRe.FindAllStringSubmatch(clause, -1) {
			n := 1
			if m[1] != "" {
				n = 2
			}
			if pubDay.AddDays(n) == target {
				return m[0]
			}
		}
	}
	return ""
}

// itemDirection reads the direction from the headline and falls back to the
// whole text only when the headline states none. monthRe scopes the
// announcement-pair evidence to the watched month (see
// sightingDirectionForMonth).
func itemDirection(title, text string, monthRe *regexp.Regexp) direction {
	if d := sightingDirectionForMonth(title, monthRe); d != dirUnknown {
		return d
	}
	return sightingDirectionForMonth(text, monthRe)
}

// sightingDirection reads the direction with no month context: the
// announcement-pair evidence is not scoped to a watched month.
func sightingDirection(text string) direction {
	return sightingDirectionForMonth(text, nil)
}

// sightingDirectionForMonth reads the direction like sightingDirection,
// but the announcement pair is scoped to the watched month: a clause that
// names another Hijri month confirms that month, not the watched one
// ("no reports of Rajab moon sighting received, last year's Shaban
// sighting confirmed" states nothing about Rajab), while a clause naming
// the watched month or no month at all still counts. monthRe nil reads
// the direction unscoped.
func sightingDirectionForMonth(text string, monthRe *regexp.Regexp) direction {
	text = normalizeNegations(text)
	switch {
	case notSightedRe.MatchString(text):
		return dirNotSighted
	case noOutcomeGoverns(text, monthRe):
		return dirUnknown
	case statesOutcomeVerb(text) || outcomePastRe.MatchString(text) ||
		statesAnnouncedSighting(text, monthRe):
		return dirSighted
	}
	return dirUnknown
}

// bodyEvidence reads the direction the item's fetched article body states about
// the watched decision, or dirUnknown. It backs the BodySays diagnostic and is
// deliberately stricter than sightingDirection: the body must name the watched
// month (apostrophes normalized, so "Sha'ban" matches), must not be a
// foreign-only sighting, must not be an explicit historical reference,
// announcement pairs are scoped to the watched month like
// sightingDirectionForMonth, and a not-sighted reading is dropped when a
// future auxiliary governs it into a forecast. This keeps BodySays from
// corroborating the wrong decision or a prediction. sightingDirection
// itself is unchanged — screening still reads direction the loose way.
func bodyEvidence(body string, monthRe *regexp.Regexp) direction {
	if body == "" {
		return dirUnknown
	}
	if monthRe != nil && !monthRe.MatchString(apostrophes.Replace(body)) {
		return dirUnknown
	}
	if namesForeignCountry(body) && !pakistanRe.MatchString(body) && !hilalRe.MatchString(body) {
		return dirUnknown
	}
	if historicalRe.MatchString(body) {
		return dirUnknown
	}
	d := sightingDirectionForMonth(body, monthRe)
	if d == dirNotSighted && forecastNegRe.MatchString(normalizeNegations(body)) {
		return dirUnknown
	}
	return d
}

// noOutcomeGoverns reports whether no-outcome wording sits with the outcome
// expression it governs: in the same clause ("no evidence of a sighting",
// "moon fails to be sighted", "moon sighted — no evidence of sighting").
// Wording about something else ("officials unable to attend briefing")
// mentions no outcome expression and must not cancel a stated sighting.
// monthRe scopes the announcement-pair check to the watched month, like
// statesAnnouncedSighting.
func noOutcomeGoverns(text string, monthRe *regexp.Regexp) bool {
	for _, clause := range clauseRe.Split(text, -1) {
		if noOutcomeRe.MatchString(clause) &&
			(outcomeWordRe.MatchString(clause) || outcomePastRe.MatchString(clause) ||
				statesAnnouncedSighting(clause, monthRe)) {
			return true
		}
	}
	return false
}

// statesOutcomeVerb reports whether text carries an outcome word that a
// future or conditional passive does not govern: "moon spotted" states an
// outcome, "moon to be observed" forecasts one and states none. RE2 has no
// lookbehind, so the governing auxiliaries are checked in the words before
// each match.
func statesOutcomeVerb(text string) bool {
	for _, m := range outcomeVerbRe.FindAllStringIndex(text, -1) {
		if !futurePassiveBefore(text, m[0]) {
			return true
		}
	}
	return false
}

// statesAnnouncedSighting reports whether a "sighting" noun is tied to an
// announcement verb ("sighting announced", "committee announces … sighting")
// inside one clause. Pairing is clause-scoped: a comma or a colon ends the
// pair's reach, so wording about another subject in a neighbouring clause
// ("sighting unsuccessful, committee announces 30-day month") cannot pair
// with an announcement verb. A clause that names another Hijri month
// confirms that month, not the watched one (monthRe), so its pairs do not
// count either. A future passive inside the pair ("sighting to be
// announced") forecasts the announcement and states no outcome, and so
// does a future auxiliary governing the verb from outside it ("Committee
// to announce … sighting", "will announce … sighting"): a planned
// announcement is not an outcome. In a verb-first pair a preposition
// between the words means the verb acts on something else ("announces
// failure of the sighting") and the pair states no outcome, and so does
// failure wording in the gap ("announces unsuccessful … sighting"): the
// pair names the outcome's absence. Nothing-heard wording ("no reports …
// received", "not … confirmed") reports the wait and vetoes the pairs
// inside its own clause only, so a stated confirmation in another clause
// stands ("sighting confirmed, no reports from Karachi"), and the
// committee's own name ("Moon Sighting Committee") is reduced to its head
// noun first, so the name itself can never pair with an announcement verb.
func statesAnnouncedSighting(text string, monthRe *regexp.Regexp) bool {
	text = sightingBodyRe.ReplaceAllString(text, "$1")
	for _, clause := range clauseRe.Split(text, -1) {
		if nothingHeardRe.MatchString(clause) {
			continue
		}
		// A clause about another month confirms that month, not the
		// watched one; a clause naming no month takes its month from
		// context and still counts.
		if monthRe != nil {
			normalized := apostrophes.Replace(clause)
			if anyHijriMonthRe.MatchString(normalized) && !monthRe.MatchString(normalized) {
				continue
			}
		}
		for _, m := range announcedPairRe.FindAllStringSubmatchIndex(clause, -1) {
			span := clause[m[0]:m[1]]
			if futurePassiveWithinRe.MatchString(span) {
				continue
			}
			if plannedBefore(clause, m[0]) || plannedRe.MatchString(span) {
				continue
			}
			// Verb-first pair: a preposition in the gap means the verb's
			// object is something else ("announces venue for the
			// sighting"), not the sighting.
			if m[4] >= 0 && gapPrepositionRe.MatchString(clause[m[4]:m[5]]) {
				continue
			}
			// Either gap holding failure wording describes what the verb
			// acts on: the announcement names the outcome's absence
			// ("announces unsuccessful Rajab moon sighting"), not an
			// outcome.
			if (m[2] >= 0 && failureWordRe.MatchString(clause[m[2]:m[3]])) ||
				(m[4] >= 0 && failureWordRe.MatchString(clause[m[4]:m[5]])) {
				continue
			}
			return true
		}
	}
	return false
}

// plannedBefore reports whether a match position is governed by a future
// auxiliary in the words just before it ("Committee to announce …").
func plannedBefore(text string, pos int) bool {
	const lookbehind = 32
	start := pos - lookbehind
	if start < 0 {
		start = 0
	}
	return plannedRe.MatchString(text[start:pos])
}

// futurePassiveBefore reports whether the word ending at pos is governed by
// a future or conditional passive auxiliary ("to be observed") or by an
// unfinished progressive "being". A "being" preceded by "after" describes a
// completed subordinate outcome ("photographed after being sighted") and
// does not govern, while an auxiliary passive always governs even when an
// "after" sits further back in the window.
func futurePassiveBefore(text string, pos int) bool {
	const lookbehind = 32
	start := pos - lookbehind
	if start < 0 {
		start = 0
	}
	prefix := text[start:pos]
	if futurePassiveAuxRe.MatchString(prefix) {
		return true
	}
	loc := beingBeforeRe.FindStringIndex(prefix)
	return loc != nil && !afterBeingRe.MatchString(prefix[:loc[0]])
}

// normalizeNegations expands the negative contractions that carry "not"
// without a separate word, so the direction regexes see it, and strips the
// intensifiers that would otherwise let "no" reach a moon word and read a
// sighting as a denial.
func normalizeNegations(text string) string {
	text = noFillerRe.ReplaceAllString(text, " ")
	text = cannotRe.ReplaceAllString(text, "can not")
	return contractionRe.ReplaceAllString(text, "$1 not")
}

func datePatterns(d date.Date) []*regexp.Regexp {
	t := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC)
	mon := strings.ToLower(t.Format("January")) + "|" + strings.ToLower(t.Format("Jan"))
	if d.Month == 9 {
		mon += "|sept"
	}
	day := fmt.Sprintf(`0?%d(?:st|nd|rd|th)?`, d.Day)
	return []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b` + day + `\s+(?:of\s+)?(?:` + mon + `)\b`),
		regexp.MustCompile(`(?i)\b(?:` + mon + `)\.?\s+` + day + `\b`),
		regexp.MustCompile(fmt.Sprintf(`\b0?%d[-/.]0?%d[-/.]%d\b`, d.Day, d.Month, d.Year)),
		regexp.MustCompile(fmt.Sprintf(`\b%d-%02d-%02d\b`, d.Year, d.Month, d.Day)),
	}
}

// monthVariantAlternatives returns the regex alternatives for one month's
// name spellings, separators interchangeable and particles matching any
// spelling of themselves.
func monthVariantAlternatives(month int) []string {
	var parts []string
	for _, v := range hijri.MonthNameVariants(month) {
		fields := strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '-' })
		for i := range fields {
			// Outlets use the particle interchangeably ("Jamadi al-Awwal",
			// "Jamadi ul Awwal"), so any of them matches any other.
			switch strings.ToLower(fields[i]) {
			case "al", "ul", "us":
				fields[i] = `(?:al|ul|us)`
			default:
				fields[i] = regexp.QuoteMeta(fields[i])
			}
		}
		parts = append(parts, strings.Join(fields, `[\s\-]*`))
	}
	return parts
}

func monthRegexp(month int) *regexp.Regexp {
	parts := monthVariantAlternatives(month)
	if len(parts) == 0 {
		return nil
	}
	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(parts, "|") + `)\b`)
}

// eidMoonRe is the generic phrase "Eid moon": it names an Eid month without
// saying which. It is a fallback for the watched month's naming, not a
// month spelling of its own (namesWatchedMonth); anyHijriMonthRe
// deliberately does not carry it, so the phrase names no month outside a
// watched Eid window.
var eidMoonRe = regexp.MustCompile(`(?i)\bEid[\s\-]*moon\b`)

// eidMonth reports whether month is one of the two Eid months — the only
// ones the generic "Eid moon" phrase can name.
func eidMonth(month int) bool { return month == 10 || month == 12 }

// eidMoonFallback reports whether the generic "Eid moon" phrase may name
// the watched month in text: only for the two Eid months, and only while
// the text names no Hijri month other than the watched one — the watched
// month's own spellings are the same month in one watched window, another
// month's make "Eid moon" ambiguous. Eligibility is decided once from the
// full screened text and shared with the clause-level checks
// (clauseRelevant, hasDateContext), so an isolated clause cannot regain
// the fallback after an explicit month elsewhere has disabled it.
func eidMoonFallback(text string, month int) bool {
	normalized := apostrophes.Replace(text)
	return eidMonth(month) &&
		eidMoonRe.MatchString(normalized) && !namesOtherHijriMonth(text, month)
}

// namesWatchedMonth reports whether text names the watched month: by one of
// its plain spellings, or — for the two Eid months only, since in one
// watched window only one of them can be meant — by the generic "Eid moon"
// when the text names no Hijri month explicitly. A plain month name is
// authoritative: a headline about another month ("Eid moon … for Dhul
// Hijjah …" while watching Shawwal) is not read as about the watched one.
func namesWatchedMonth(text string, monthRe *regexp.Regexp, month int) bool {
	normalized := apostrophes.Replace(text)
	if monthRe != nil && monthRe.MatchString(normalized) {
		return true
	}
	return eidMoonFallback(text, month)
}

// anyHijriMonthRe matches any Hijri month's name in any spelling. A
// clause naming a month other than the watched one is about that month,
// so pair-based direction reading skips it (sightingDirectionForMonth).
var anyHijriMonthRe = func() *regexp.Regexp {
	var parts []string
	for m := 1; m <= 12; m++ {
		parts = append(parts, monthVariantAlternatives(m)...)
	}
	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(parts, "|") + `)\b`)
}()

// otherHijriMonthRe[m] matches any Hijri month's name other than m's, in
// any spelling: the watched month's own spellings do not disable the
// "Eid moon" naming fallback — in one watched window they are the same
// month — while another month's spellings do (eidMoonFallback).
var otherHijriMonthRe = func() map[int]*regexp.Regexp {
	out := make(map[int]*regexp.Regexp, 12)
	for m := 1; m <= 12; m++ {
		var parts []string
		for other := 1; other <= 12; other++ {
			if other != m {
				parts = append(parts, monthVariantAlternatives(other)...)
			}
		}
		out[m] = regexp.MustCompile(`(?i)\b(?:` + strings.Join(parts, "|") + `)\b`)
	}
	return out
}()

// namesOtherHijriMonth reports whether text names a Hijri month other
// than the watched one.
func namesOtherHijriMonth(text string, month int) bool {
	return otherHijriMonthRe[month].MatchString(apostrophes.Replace(text))
}

func hasSightingKeyword(text string) bool {
	for _, kw := range []string{
		"moon", "sighted", "sighting", "crescent", "ruet", "hilal",
		"hijri", "islamic month",
	} {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

func stripTags(s string) string { return html.UnescapeString(tagRe.ReplaceAllString(s, " ")) }

const (
	maxOutletRunes = 40
	maxOutletWords = 5
)

// splitGoogleTitle splits a Google News title "Headline - Outlet". The text
// after the last " - " counts as the outlet only if it looks like a name
// (short, no sentence punctuation). Otherwise the title is returned whole with
// no outlet, so a headline fragment can never pose as a publisher.
// extractPublisher and stripPublisherSuffix both use it, so the part removed
// from the text is exactly the part used as the publisher name.
func splitGoogleTitle(title string) (headline, outlet string) {
	i := strings.LastIndex(title, " - ")
	if i == -1 {
		return title, ""
	}
	o := strings.TrimSpace(title[i+3:])
	if o == "" || len([]rune(o)) > maxOutletRunes ||
		len(strings.Fields(o)) > maxOutletWords || strings.ContainsAny(o, ",:;?!") {
		return title, ""
	}
	return strings.TrimSpace(title[:i]), o
}

// stripPublisherSuffix returns the headline without the Google News outlet.
func stripPublisherSuffix(title string) string {
	headline, _ := splitGoogleTitle(title)
	return headline
}

// Reasons an item is rejected by the context gates.
const (
	reasonForeign    = "foreign"           // the headline names another country
	reasonPrivate    = "private-committee" // Popalzai / Qasim Ali Khan
	reasonZonal      = "zonal"             // the headline names a zonal body, not the central committee
	reasonCityScoped = "city-scoped"       // a headline scoped to a city or city committee, not the central announcement
	reasonPreview    = "preview"           // if/whether, "?", "expected to", "to be sighted", meeting/date plans, forecasts, expert-quoted predictions, disputes and denials, contested or undecided reports, "not … yet", "so far", interrogative questions, historical ("last year") recaps, pending-outcome wording (see pendingOutcome)
	reasonNoKeyword  = "no-keyword"        // no moon/sighting/hilal word
	reasonNoContext  = "no-month-or-hilal" // names neither the watched month nor Ruet/Hilal
)

// headlineClauses splits a headline into clauses for the question and
// historical gates, treating a spaced hyphen ("Rajab moon - was it
// sighted") as a clause break. clauseRe alone does not split there.
func headlineClauses(title string) []string {
	parts := clauseRe.Split(spacedHyphenRe.ReplaceAllString(title, ":"), -1)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if c := strings.TrimSpace(p); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// questionHeadline reports whether any clause of the headline asks a
// question. See the comment on questionStartAuxRe for the clause rules:
// an interrogative auxiliary opening the headline asks however it is
// followed (except a calendar date), while a later clause opening with
// an auxiliary asks only when it governs an inverted subject — so a
// declarative fragment ("…, was announced by Ruet", "…, has been
// confirmed by Ruet") is not mistaken for a question.
func questionHeadline(title string) bool {
	for i, c := range headlineClauses(title) {
		if questionWhRe.MatchString(c) || questionAuxRe.MatchString(c) || questionNounRe.MatchString(c) {
			return true
		}
		if i == 0 && !datePrefixRe.MatchString(c) && questionStartAuxRe.MatchString(c) {
			return true
		}
		if words := strings.Fields(c); len(words) >= 2 && questionStartAuxRe.MatchString(words[0]) &&
			anyHijriMonthRe.MatchString(words[1]) {
			return true
		}
	}
	return false
}

// historicalHeadline reports whether the headline's reported decision is
// historical: a historical reference in the opening clause ("Last year,
// Rajab moon sighted…", "On this day last year: …") or in a clause
// stating an outcome ("Rajab moon sighted in Pakistan last year"). A
// trailing comparison clause with no outcome word of its own ("…today,
// unlike last year") states a current decision and is left as evidence.
// So is a historical reference used as a comparison or sequence marker
// ("Unlike last year, …", "… after last month's 30 days"): it contrasts
// with or follows the reported decision rather than dating it.
func historicalHeadline(title string) bool {
	clauses := headlineClauses(title)
	for i, c := range clauses {
		if i != 0 && !outcomeWordRe.MatchString(c) {
			continue
		}
		for _, loc := range historicalRe.FindAllStringIndex(c, -1) {
			// Exempt only a reference the marker directly introduces
			// ("unlike last year", "after last month's") and whose
			// clause states no outcome of its own after it, with a
			// current decision following: a comparison carrying its
			// own decision ("Unlike last year when the moon was not
			// sighted, …", even split into clauses by a comma) would
			// otherwise let the historical outcome override the
			// current one.
			if comparisonMarkerRe.MatchString(c[:loc[0]]) && !outcomeWordRe.MatchString(c[loc[1]:]) &&
				historicalComparisonFollowedByCurrentDecision(clauses, i) {
				continue
			}
			return true
		}
	}
	return false
}

// historicalComparisonFollowedByCurrentDecision reports whether a
// marker-introduced historical reference at clause i is followed by the
// current decision rather than by the historical one. Trailing
// comparisons ("…today, unlike last year") need an outcome before the
// reference; opening comparisons need exactly one following main clause
// stating an outcome, and no subordinate clause ("when the moon was not
// sighted") between the reference and that decision may state one.
func historicalComparisonFollowedByCurrentDecision(clauses []string, i int) bool {
	if i == len(clauses)-1 {
		if i == 0 {
			return outcomeWordRe.MatchString(clauses[i])
		}
		for _, prev := range clauses[:i] {
			if outcomeWordRe.MatchString(prev) {
				return true
			}
		}
		return false
	}
	// A decision already stated in the reference's own clause
	// ("…sighted in Pakistan compared to last year, says Ruet
	// committee") needs no outcome in later clauses; they only add
	// attribution or a date. Any later clause stating an outcome of
	// its own ("…unlike last year: the moon was not sighted then")
	// makes the reported decision ambiguous, so reject it.
	if outcomeWordRe.MatchString(clauses[i]) {
		for _, next := range clauses[i+1:] {
			if statedOutcomeRe.MatchString(next) {
				return false
			}
		}
		return true
	}
	// An opening comparison ("Unlike last year, …") needs the first
	// following main clause to state the decision, with no subordinate
	// or relative clause ("when …", "during which …", "where …")
	// stating one first and no later main clause stating another:
	// searching past a recap introduction ("a look back") or counting
	// a second outcome would let the historical decision through.
	decisionSeen := false
	for _, next := range clauses[i+1:] {
		// A leading time phrase ("after sunset") is not a subordinate
		// clause: judge what follows it instead. If the phrase is the
		// whole clause, the decision is in the next one.
		effective := next
		if loc := leadingTimePhraseRe.FindStringIndex(effective); loc != nil {
			effective = strings.TrimSpace(effective[loc[1]:])
		}
		if effective == "" {
			continue
		}
		if subordinateClauseRe.MatchString(effective) {
			if statedOutcomeRe.MatchString(effective) {
				return false
			}
			continue
		}
		if !decisionSeen {
			if !statedOutcomeRe.MatchString(effective) {
				return false
			}
			decisionSeen = true
			continue
		}
		if statedOutcomeRe.MatchString(effective) {
			return false
		}
	}
	return decisionSeen
}

// statedOutcomeRe matches an actual outcome statement, as opposed to a
// nominal mention of a sighting ("moon sighting committee"): a verb
// form, or a sighting that is itself confirmed/announced/reported.
var statedOutcomeRe = regexp.MustCompile(`(?i)\b(?:sighted|spotted|observed|seen|visible)\b|\bsighting\s+(?:confirmed|announced|declared|reported)\b`)

// leadingTimePhraseRe matches a leading time phrase such as "after
// sunset" or "before dawn" that precedes the main clause rather than
// opening a subordinate one.
var leadingTimePhraseRe = regexp.MustCompile(`(?i)^(after|before|as)\s+(sunset|sunrise|dusk|dawn|nightfall|midnight)\b\s*`)

// subordinateClauseRe matches a clause opening with a subordinate
// conjunction ("when …", "while …") or a relative opener that keeps a
// clause inside the historical comparison ("during which …", "in
// which …", "where …"), as opposed to the main clause that reports the
// decision.
var subordinateClauseRe = regexp.MustCompile(`(?i)^(when|while|although|though|if|after|before|as|because|where|(?:during|in)\s+(?:which|that))\b`)

// comparisonMarkerRe matches a clause prefix where a comparison or
// sequence marker directly introduces the historical reference that
// follows it, allowing only function-word filler ("compared to",
// "unlike the"). A marker earlier in the clause ("after sunset last
// year") does not exempt a later reference.
var comparisonMarkerRe = regexp.MustCompile(`(?i)\b(?:unlike|after|compared|versus|vs|than)\b(?:[ \t]+(?:to|with|this|that|the|a|an)){0,2}[ \t]*$`)

// conditionalPreview reports whether a headline opening with "Once" or
// "When" states the outcome in the present ("Once Shaban moon is sighted,
// Pakistan will mark Shab-e-Barat"), which forecasts the decision rather
// than reporting it. "Once again"/"once more" is repetition, not a
// condition, and reports the decision. A completed outcome reports a decision that already
// happened and is not a preview, in either tense form: a past auxiliary
// ("When Shaban moon was sighted, committee announced …") or an active
// past verb ("When Pakistan sighted the Rajab moon, …"). Only a present
// auxiliary (or a present announcement verb before the "sighting" noun)
// before the outcome forecasts it. The first clause alone is read, so a
// later clause about another subject cannot turn a present-tense
// conditional into a report or vice versa; a bare "sighting" noun with no
// outcome verb is not judged on its own.
func conditionalPreview(title string) bool {
	if !conditionalStartRe.MatchString(title) {
		return false
	}
	// "Once again"/"once more" is repetition, not a condition.
	rest := strings.ToLower(title)
	if strings.HasPrefix(rest, "once again") || strings.HasPrefix(rest, "once more") {
		return false
	}
	clauses := clauseRe.Split(title, -1)
	if len(clauses) == 0 {
		return false
	}
	clause := clauses[0]
	if loc := outcomeVerbRe.FindStringIndex(clause); loc != nil {
		return presentAuxRe.MatchString(clause[:loc[0]])
	}
	loc := outcomeWordRe.FindStringIndex(clause)
	if loc == nil || pastAuxRe.MatchString(clause[:loc[0]]) {
		return false
	}
	return presentAuxRe.MatchString(clause[:loc[0]]) || presentAnnouncementRe.MatchString(clause[:loc[0]])
}

var (
	// presentAuxRe finds a present-tense auxiliary governing an outcome
	// word ("is sighted", "is being sighted", "gets sighted").
	presentAuxRe = regexp.MustCompile(`(?i)\b(?:is|are|being|gets?)\b`)
	// presentAnnouncementRe finds a present-tense announcement verb
	// governing the "sighting" noun ("committee announces … sighting").
	presentAnnouncementRe = regexp.MustCompile(`(?i)\bannounces?\b`)
)

var conditionalStartRe = regexp.MustCompile(`(?i)^(?:once|when)\b`)

// progressiveOutcomeRe matches an unfinished progressive outcome: "being"
// directly governing an outcome word or an announcement. The "after"
// exemption in futurePassiveBefore keeps completed subordinate forms
// ("photographed after being sighted") as outcomes; progressivePreview
// applies the same exemption clause-wise.
var progressiveOutcomeRe = regexp.MustCompile(`(?i)\bbeing\s+(?:\w+\s+){0,2}?(?:sighted|spotted|observed|announced|seen|visible)\b`)

// moonWordRe names the moon or crescent, the subject a progressive
// outcome is about (as opposed to a holiday or other event).
var moonWordRe = regexp.MustCompile(`(?i)\b(?:moon|crescent)\b`)

// progressiveClauseRelevant reports whether a progressive clause is about
// the watched outcome: it names the watched month, Ruet/Hilal, or the
// moon/crescent (or, for an Eid month, "Eid moon"). A progressive about
// another event ("Shab-e-Meraj being observed") must not veto a completed
// outcome stated elsewhere in the headline.
func progressiveClauseRelevant(clause string, monthRe *regexp.Regexp, eidFallback bool) bool {
	if hilalRe.MatchString(clause) || moonWordRe.MatchString(clause) {
		return true
	}
	normalized := apostrophes.Replace(clause)
	return (monthRe != nil && monthRe.MatchString(normalized)) ||
		(eidFallback && eidMoonRe.MatchString(normalized))
}

// progressivePreview reports whether the headline states an unfinished
// progressive outcome about the watched month. Direction alone would not
// reject such an item: a headline with no direction falls back to the
// summary, whose direction and date could then support an agreement the
// headline never stated. The headline gate closes that fallback. "After
// being …" constructions are completed outcomes and pass.
//
// A subjectless continuation carries the previous clause's subject:
// "Rajab moon: being observed across Pakistan" is about the moon even
// though the progressive clause repeats no subject. The subject is
// inherited only while no earlier clause has stated an outcome — once
// the headline has stated one, the summary fallback is already closed —
// and never across a clause that names a separate event
// ("Shab-e-Meraj being observed"), whose "being" is not at the clause
// start.
func progressivePreview(title string, monthRe *regexp.Regexp, eidFallback bool) bool {
	prevUndecidedSubject := false
	statedOutcome := false
	for _, clause := range clauseRe.Split(title, -1) {
		relevant := progressiveClauseRelevant(clause, monthRe, eidFallback)
		// Once an outcome is stated, only a clause that names the moon
		// or crescent itself still vetoes; a month-only clause
		// ("first Rajab being observed") cannot undo it.
		vetoes := relevant && (!statedOutcome || moonWordRe.MatchString(clause) || hilalRe.MatchString(clause))
		for _, m := range progressiveOutcomeRe.FindAllStringIndex(clause, -1) {
			if vetoes || (prevUndecidedSubject && !statedOutcome && strings.TrimSpace(clause[:m[0]]) == "") {
				if !afterBeingRe.MatchString(clause[:m[0]]) {
					return true
				}
			}
		}
		// The completed-outcome state is sticky: an intervening
		// relevant-but-undecided clause ("crescent over Karachi")
		// must not re-enable inheritance after an earlier clause
		// already stated the outcome.
		if sightingDirectionForMonth(clause, monthRe) != dirUnknown {
			statedOutcome = true
		}
		prevUndecidedSubject = relevant && !statedOutcome
	}
	return false
}

var (
	// pendingConditionRe is an outcome made the condition of something else,
	// in the present tense: "after Shaban moon is sighted", "starts Saturday
	// when moon is sighted", "once it gets sighted". The moon, "it" or
	// "sighting" must be the subject right before the verb, so "after the
	// meeting, Ruet says moon is sighted" is not matched. conditionalPreview
	// covers the wider subjects of a headline that opens with Once or When.
	pendingConditionRe = regexp.MustCompile(`(?i)\b(?:after|once|when|until|before|as\s+soon\s+as)\s+` +
		`(?:[\w'’-]+\s+){0,3}?(?:moon|crescent|hilal|it|sighting)\s+(?:is|are|gets?)\s+(?:\w+\s+){0,2}?` +
		`(?:sighted|spotted|observed|seen|announced|confirmed|declared)\b`)
	// witnessAppealRe finds a who-phrase naming people who saw the moon:
	// "anyone who has spotted the moon". On its own that can be a report
	// ("Witnesses who sighted the moon confirm …"), so pendingOutcome
	// requires appealCueRe too before treating it as a call for witnesses.
	witnessAppealRe = regexp.MustCompile(`(?i)\b(?:any(?:one|body)|whoever|those|people|citizens|persons?|public|residents|witness(?:es)?)\s+` +
		`who(?:\s+\w+){0,2}?\s+(?:sights?|sighted|spots?|spotted|observes?|observed|sees?|seen|saw)\b`)
	// appealCueRe is the wording that turns a who-phrase into a call for
	// witnesses or testimony collection: a modal plus contact/call/report
	// wording, "collects testimonies", an appeal, or an invitation.
	appealCueRe = regexp.MustCompile(`(?i)\b(?:should|must|can|please)\b[^.;:!?]{0,40}?\b(?:contact|call|report|inform|notify|share|send)\b` +
		`|\bcollect(?:s|ing)?\s+testimon(?:y|ies)\b|\bappeal(?:s|ing)?\b|\binvit\w*\b|\burg\w*\b`)
	// orNotRe is an open question put as a statement: "sighted in Pakistan
	// or not: what we know". The gap stays inside the outcome clause:
	// spaces only, so "sighted; believe it or not" does not match.
	orNotRe = regexp.MustCompile(`(?i)\b(?:sighted|spotted|observed|seen|visible)\b(?:[ \t]+\w+){0,3}?[ \t]+or\s+not\b`)
	// mustBeRe states what the new month requires, not what happened: a
	// moon subject must precede "must be" in the same clause, so holiday
	// obligations ("Shab-e-Barat must be observed") do not count. It is
	// read in the headline only: articles often explain the rule in passing.
	mustBeRe = regexp.MustCompile(`(?i)\b(?:moon|crescent|hilal)\b[^.;:!?]{0,24}?\bmust\s+be\s+(?:\w+\s+)?(?:sighted|spotted|observed|seen)\b`)
)

// pendingOutcome reports whether the headline words the sighting as still
// open although it carries a past-form outcome word. A condition or a witness
// appeal that follows a stated outcome is left as evidence ("Shaban moon
// sighted, Ramazan date to be fixed when moon is sighted"): the headline has
// already reported the decision.
func pendingOutcome(title string, monthRe *regexp.Regexp) bool {
	if orNotRe.MatchString(title) || mustBeRe.MatchString(title) {
		return true
	}
	for _, loc := range pendingConditionRe.FindAllStringIndex(title, -1) {
		// "once again"/"once more" is repetition, not a condition: the
		// optional words would otherwise consume it and read the outcome
		// as pending.
		rest := strings.ToLower(title[loc[0]:])
		if strings.HasPrefix(rest, "once again") || strings.HasPrefix(rest, "once more") {
			continue
		}
		if sightingDirectionForMonth(title[:loc[0]], monthRe) == dirUnknown {
			return true
		}
	}
	// A who-phrase is an appeal only with appeal wording; a confirmation
	// ("Witnesses who sighted the moon confirm …") reports a decision.
	if appealCueRe.MatchString(title) {
		for _, loc := range witnessAppealRe.FindAllStringIndex(title, -1) {
			if sightingDirectionForMonth(title[:loc[0]], monthRe) == dirUnknown {
				return true
			}
		}
	}
	return false
}

// expertForecast reports whether the headline is a forecast rather than the
// committee's decision: it quotes forecasters, or says the moon is visible or
// not visible "tonight" without a past auxiliary ("was", "has been") turning
// the visibility into a completed report. Each visibility occurrence is
// judged on its own: a completed phrase does not exempt a separate later
// prediction. Like the forecast and dispute gates it reads the headline only,
// but it is not clause-scoped: a prediction rarely sits in a clause about
// another subject, and failing closed on a genuine announcement that quotes
// astronomers costs the month only until the catch-up run.
func expertForecast(title string) bool {
	if expertRe.MatchString(title) {
		return true
	}
	for _, m := range visibleWordRe.FindAllStringIndex(title, -1) {
		if !tonightAfterRe.MatchString(title[m[1]:]) {
			continue
		}
		start := m[0] - 32
		if start < 0 {
			start = 0
		}
		if !pastAuxRe.MatchString(title[start:m[0]]) {
			return true
		}
	}
	return false
}

// hedgedPreview reports whether text hedges ("expected to", "likely to")
// without the headline having stated an outcome before the hedge.
// text starts with title, so an index into one is an index into the other. The
// outcome must end before the hedge: "moon not expected to be visible" states
// "not ... visible" across the hedge and stays a preview. Bare hedges
// ("likely", "reportedly", "possibly") are read in the headline only, and
// only when the hedge governs the headline's outcome: a bare hedge in a
// summary or body is about something else, and a headline hedge can
// qualify an earlier, unrelated event ("Shab-e-Meraj likely on January 28
// as Rajab moon sighted") instead of the sighting.
func hedgedPreview(title, text string) bool {
	return hedgedBefore(title, hedgeRe.FindStringIndex(text)) || bareHedgedPreview(title)
}

// hedgedBefore reports whether a hedge at h precedes any outcome stated
// in the headline (or the headline states no outcome at all).
func hedgedBefore(title string, h []int) bool {
	if h == nil {
		return false
	}
	m := notSightedRe.FindStringIndex(title)
	if m == nil {
		m = outcomeWordRe.FindStringIndex(title)
	}
	return m == nil || m[1] > h[0]
}

// bareHedgedPreview reports whether a bare hedge in the headline governs
// the headline's outcome. Word order alone is not enough: the hedge must
// sit in the same clause as the outcome and close to it, so a hedge that
// qualifies an unrelated holiday date does not veto a completed sighting.
func bareHedgedPreview(title string) bool {
	for _, h := range bareHedgeRe.FindAllStringIndex(title, -1) {
		m := notSightedRe.FindStringIndex(title)
		if m == nil {
			m = outcomeWordRe.FindStringIndex(title)
		}
		if m == nil {
			return true // a hedge, and no outcome stated at all
		}
		if m[1] <= h[0] {
			continue // the outcome is stated before this hedge
		}
		if len(clauseRe.FindAllStringIndex(title[:h[0]], -1)) != len(clauseRe.FindAllStringIndex(title[:m[0]], -1)) {
			continue // the hedge and the outcome are in different clauses
		}
		if len(strings.Fields(title[h[1]:m[0]])) <= 4 {
			return true
		}
	}
	return false
}

// meetingPreview reports whether meeting-time wording marks the item as a
// preview. In the headline it always does. In the summary it does only when the
// headline states no outcome: "the decision was announced after a meeting
// tonight" must not veto "Shaban moon sighted".
func meetingPreview(title, text string) bool {
	if meetingTimeRe.MatchString(title) {
		return true
	}
	return meetingTimeRe.MatchString(text) && sightingDirection(title) == dirUnknown
}

// meetingPlanPreview reports whether the headline announces a meeting or
// a plan instead of an outcome. A clause that pairs an announcement verb
// with a plan noun ("meeting", "date", "schedule"), is about the watched
// month and states no direct outcome is a plan: the announcement pair
// alone ("sighting announced") would otherwise read as a direction, but
// the clause reports when the committee will meet or what date it will
// announce, not what it decided. "Ruet committee meeting for Shaban moon
// sighting announced" is such a plan; "Ruet committee announces Shaban
// moon sighting" states the outcome. Clauses that state the outcome
// themselves ("the meeting announced Shaban moon sighted"), have the
// announcement verb act on the month ("Ruet meeting confirms Rajab moon
// sighting"), confirm a sighting stated before a contextual plan noun
// ("after Ruet session Rajab moon sighting confirmed"), or belong to
// another subject ("Eid date announced") are left to the other gates. A
// day the clause names does not lift it — "meeting for Shaban moon
// sighting announced on Friday" still reports the plan, and the day only
// says when.
func meetingPlanPreview(title string, monthRe *regexp.Regexp, eidFallback bool) bool {
	for _, clause := range clauseRe.Split(title, -1) {
		if !meetingPlanRe.MatchString(clause) || !clauseRelevant(clause, monthRe, eidFallback) {
			continue
		}
		if statesOutcomeVerb(clause) || outcomePastRe.MatchString(clause) ||
			verbActsOnOutcome(clause, monthRe) || nounFirstConfirms(clause) {
			continue
		}
		return true
	}
	return false
}

// planVerbRe finds an announcement verb on its own; verbActsOnOutcome
// inspects the window after each match separately, so an early verb
// cannot consume a later one's window.
var planVerbRe = regexp.MustCompile(`(?i)\b(?:` + announcementVerbWords + `)\b`)

// verbActsOnOutcome reports whether an announcement verb in the clause
// acts directly on an outcome word or the watched month: "Ruet committee
// meeting confirms Rajab moon sighting" is the meeting reporting the
// outcome, not a plan for it. Articles and modifiers may sit between the
// verb and its object; a preposition ("date announced for Rajab moon
// sighting") means the verb's object is something else and the clause
// stays a plan, and so does a plan noun trailing the month phrase
// ("confirms Rajab moon sighting arrangements"): there the month and
// sighting modify the plan noun, which is what the verb acts on.
func verbActsOnOutcome(clause string, monthRe *regexp.Regexp) bool {
	for _, loc := range planVerbRe.FindAllStringIndex(clause, -1) {
		end := loc[1] + 40
		if end > len(clause) {
			end = len(clause)
		}
		tail := apostrophes.Replace(clause[loc[1]:end])
		outcome := -1
		if i := outcomeWordRe.FindStringIndex(tail); i != nil {
			outcome = i[0]
		}
		if monthRe != nil {
			if i := monthRe.FindStringIndex(tail); i != nil && (outcome == -1 || i[0] < outcome) {
				outcome = i[0]
			}
		}
		if outcome == -1 {
			continue
		}
		// A plan noun after the month phrase is the verb's object; the
		// month and sighting only modify it.
		if planNounRe.MatchString(tail[outcome:]) {
			continue
		}
		if i := gapPrepositionRe.FindStringIndex(tail); i == nil || i[0] > outcome {
			return true
		}
	}
	return false
}

// nounFirstConfirms reports whether the clause's announcement verb acts on
// a sighting stated before it — "After Ruet session Rajab moon sighting
// confirmed": the session is context, the sighting is what was confirmed.
// Two shapes stay plans: a preposition links the clause's plan noun to the
// month phrase ("meeting for Rajab moon sighting announced"), or a plan
// noun sits inside the pair ("sighting date announced") — then the verb
// acts on the plan, not on the outcome.
func nounFirstConfirms(clause string) bool {
	for _, m := range announcedPairRe.FindAllStringSubmatchIndex(clause, -1) {
		if m[2] < 0 {
			continue // verb-first pair; verbActsOnOutcome reads those
		}
		if planNounRe.MatchString(clause[m[2]:m[3]]) {
			continue // "sighting date announced": the date is the plan
		}
		linked := false
		for _, n := range planNounRe.FindAllStringIndex(clause[:m[0]], -1) {
			if gapPrepositionRe.MatchString(clause[n[1]:m[0]]) {
				linked = true
				break
			}
		}
		if !linked {
			return true
		}
	}
	return false
}

// clauseRelevant reports whether a clause is about the watched month's
// outcome: it names an outcome word, the watched month, or Ruet/Hilal.
// Forecast and dispute wording in a clause about anything else (the next
// month, the weather, another event) must not veto a reported outcome
// stated in a different clause.
func clauseRelevant(clause string, monthRe *regexp.Regexp, eidFallback bool) bool {
	if outcomeWordRe.MatchString(clause) || notSightedRe.MatchString(clause) ||
		hilalRe.MatchString(clause) {
		return true
	}
	normalized := apostrophes.Replace(clause)
	return (monthRe != nil && monthRe.MatchString(normalized)) ||
		(eidFallback && eidMoonRe.MatchString(normalized))
}

// anyRelevantClause reports whether re matches in any clause of text that
// is about the watched month's outcome (see clauseRelevant). Two
// carry-overs extend relevance to a matching clause that names no outcome
// of its own: a bare attribution ("PMD", "Suparco says") counts when the
// clause it introduces is relevant — it separates the source from the
// claim, not two propositions — and, when bindBack is set, a clause that
// qualifies the clause before it ("… moon sighted in Pakistan; reports
// unconfirmed") binds back to that claim, because a dispute trailing a
// claim disputes it. A full proposition in any other clause never
// inherits relevance: a forecast about the sky or a dispute about another
// subject must not veto a reported outcome stated elsewhere in the
// headline, in either clause order.
func anyRelevantClause(re *regexp.Regexp, text string, monthRe *regexp.Regexp, eidFallback bool, bindBack bool) bool {
	clauses := clauseRe.Split(text, -1)
	for i, clause := range clauses {
		if !re.MatchString(clause) {
			continue
		}
		if clauseRelevant(clause, monthRe, eidFallback) {
			return true
		}
		if i+1 < len(clauses) && bareAttribution(clause) &&
			clauseRelevant(clauses[i+1], monthRe, eidFallback) {
			return true
		}
		if bindBack && i > 0 && clauseRelevant(clauses[i-1], monthRe, eidFallback) {
			return true
		}
	}
	return false
}

// bareAttribution reports whether a clause names a source without stating
// a proposition of its own: "PMD", "Suparco says", "Committee denial". A
// clause with a verb of its own ("Suparco predicted clear skies") is a
// proposition about something and never inherits relevance from the clause
// it precedes.
func bareAttribution(clause string) bool {
	return len(strings.Fields(clause)) <= 2
}

// sentenceEndRe finds sentence ends in article text: closing punctuation
// followed by a capital, so "Dec. 11" stays whole.
var sentenceEndRe = regexp.MustCompile(`[.!?]["”’']?\s+(["“‘']?[A-Z])`)

func splitSentences(text string) []string {
	var out []string
	start := 0
	for _, m := range sentenceEndRe.FindAllStringSubmatchIndex(text, -1) {
		next := m[2] // where the next sentence opens
		out = append(out, strings.TrimSpace(text[start:next]))
		start = next
	}
	return append(out, strings.TrimSpace(text[start:]))
}

// usableBody returns the part of a fetched article lead that may count as
// evidence, or "". A body adds evidence and must not cost a good headline its
// place, so sentences that are not evidence are cut from it instead of
// rejecting the item:
//
//   - A body that never names the watched month is probably not the story (a
//     related-article card, say) and is ignored.
//   - When the headline states an outcome, sentences about something else (the
//     next meeting, a hedge, last year, a private committee) are cut.
//   - When it states none, preview wording anywhere means the article may
//     predate the decision, so the whole body is ignored.
func usableBody(title, body string, monthRe *regexp.Regexp) string {
	if monthRe == nil || !monthRe.MatchString(apostrophes.Replace(body)) {
		return ""
	}
	stated := sightingDirection(title) != dirUnknown
	var kept []string
	for _, s := range splitSentences(body) {
		// A bare hedge alone ("Rain is likely") is cut at sentence level
		// by hedgedPreview below, not a reason to discard the whole
		// body; "expected to" / "likely to" keep the whole-body discard.
		if !stated && (tentativeRe.MatchString(s) || hedgeRe.MatchString(s) || meetingTimeRe.MatchString(s)) {
			return ""
		}
		if tentativeRe.MatchString(s) || tentativeTitleRe.MatchString(s) || historicalRe.MatchString(s) ||
			privateRe.MatchString(s) || hedgedPreview(s, s) ||
			(meetingTimeRe.MatchString(s) && sightingDirection(s) == dirUnknown) {
			// Cutting the only mention of another country would hide that the
			// sentences around it may be about that country.
			if namesForeignCountry(s) {
				return ""
			}
			continue
		}
		kept = append(kept, s)
	}
	return strings.Join(kept, " ")
}

// privateAnnouncement reports whether an article body is about a private
// committee's decision. This is the one way a body rejects an item: a headline
// such as "Shawwal moon sighted" does not say whose sighting it is. A body that
// mentions a private committee beside an outcome the central committee
// announced is not rejected.
func privateAnnouncement(body string) bool {
	if !privateRe.MatchString(body) {
		return false
	}
	for _, s := range splitSentences(body) {
		if centralCommitteeRe.MatchString(s) && !privateRe.MatchString(s) && sightingDirection(s) != dirUnknown {
			return false
		}
	}
	return true
}

// screenAll applies every context gate to one item independently and returns
// the headline (outlet suffix removed for Google News items), the searchable
// text, whether the text names the watched month, and every reason the item
// was rejected, in canonical gate order (nil when it passed). An item can trip
// more than one gate — a foreign headline that also reads as a forecast — and
// the full list is what makes a quiet night diagnosable: the first reason
// alone can hide the gate that matters.
//
// reasons[0] is the primary reason: the first gate to fire in canonical order,
// exactly the reason the ordered switch reported before. The golden corpus
// pins that primary reason; rejectedOrder ranks it for the run.json listing
// and is a separate, diagnostic ordering.
//
// The private-committee and preview gates read the summary too, so a summary can
// veto a headline that looks like an announcement. That is deliberate (it fails
// closed); rejected items are listed in run.json with their reasons. A fetched
// body is filtered first (usableBody) and vetoes only as privateAnnouncement.
func screenAll(item Item, monthRe *regexp.Regexp, month int) (title, text string, mentionedMonth bool, reasons []string) {
	title = stripTags(item.Title)
	if isGoogleLink(item.Link) {
		// Google News appends " - Outlet"; the outlet name is not evidence about
		// the story ("... in Sri Lanka - Daily Pakistan" is not about Pakistan).
		title = stripPublisherSuffix(title)
	}
	text = title
	body := ""
	if !isGoogleLink(item.Link) {
		// Body was fetched only for direct links, so it belongs with the
		// summary: the article's lead states the outcome the headline may
		// compress. Google News items never carry one.
		body = stripTags(item.Body)
		text += " " + stripTags(item.Summary) + " " + usableBody(title, body, monthRe)
	}
	norm := normalizeNegations(title)
	// The "Eid moon" fallback is decided once here, from the full screened
	// text, before the clause-splitting gates: a clause cannot regain the
	// phrase after an explicit month elsewhere has disabled it.
	eidFallback := eidMoonFallback(text, month)
	// add records a fired gate once, in the canonical order below, so
	// reasons[0] is the gate the ordered switch used to report first.
	add := func(reason string) {
		for _, seen := range reasons {
			if seen == reason {
				return
			}
		}
		reasons = append(reasons, reason)
	}
	// The gates are evaluated independently — the first to fire no longer
	// hides the rest — but in the same canonical order the ordered switch
	// used, so the primary reason (reasons[0]) is unchanged.
	if namesForeignCountry(title) { // fail closed: foreign announcements are never evidence
		add(reasonForeign)
	}
	if privateRe.MatchString(text) || privateAnnouncement(body) { // the summary is searched too: a private committee quoted in it vetoes a headline that looks like an announcement
		add(reasonPrivate)
	}
	if zonalRe.MatchString(title) && !centralCommitteeRe.MatchString(title) {
		// a zonal report is not the central announcement; a headline that
		// references the central committee ("…central…zonal…") recalls zonal
		// reports and still passes
		add(reasonZonal)
	}
	if tentativeTitleRe.MatchString(title) || strings.Contains(title, "?") || tentativeRe.MatchString(text) || meetingPreview(title, text) ||
		meetingPlanPreview(title, monthRe, eidFallback) ||
		anyRelevantClause(forecastRe, norm, monthRe, eidFallback, false) || anyRelevantClause(disputeRe, title, monthRe, eidFallback, true) || preDecisionRe.MatchString(norm) ||
		progressivePreview(title, monthRe, eidFallback) || questionHeadline(title) || historicalHeadline(title) || conditionalPreview(title) || pendingOutcome(title, monthRe) || expertForecast(title) || hedgedPreview(title, text) {
		add(reasonPreview)
	}
	dir := sightingDirection(title)
	if dir != dirUnknown && cityCommitteeRe.MatchString(title) && !centralCommitteeRe.MatchString(title) {
		// a city committee's decision is not the central announcement, even
		// when it claims a national scope ("sighted in Pakistan"): only a
		// central-committee reference lets such a headline through, as with
		// the zonal gate above
		add(reasonCityScoped)
	}
	if dir == dirNotSighted && majorCityRe.MatchString(title) &&
		!nationalScopeRe.MatchString(title) && !centralCommitteeRe.MatchString(title) {
		// a city-scoped "not sighted" is an interim local report; the central
		// announcement is national ("in Pakistan", "in the country") or
		// attributed to the central committee
		add(reasonCityScoped)
	}
	if !hasSightingKeyword(strings.ToLower(text)) {
		add(reasonNoKeyword)
	}
	mentioned := namesWatchedMonth(text, monthRe, month)
	if !mentioned && !hilalRe.MatchString(text) {
		add(reasonNoContext)
	}
	// Only items that passed every gate report a month; a rejected item
	// returns false even when the text names one.
	if len(reasons) > 0 {
		return title, text, false, reasons
	}
	return title, text, mentioned, nil
}

// screen applies the context gates to one item. It returns the headline
// (outlet suffix removed for Google News items), the searchable text, whether
// the text names the watched month, and the reason the item was rejected ("" if
// it passed) — the first gate screenAll reports. Google News summaries are
// never searched: they are clusters of other outlets' headlines.
func screen(item Item, monthRe *regexp.Regexp, month int) (title, text string, mentionedMonth bool, reason string) {
	title, text, mentionedMonth, reasons := screenAll(item, monthRe, month)
	if len(reasons) > 0 {
		return title, text, mentionedMonth, reasons[0]
	}
	return title, text, mentionedMonth, ""
}

// considered reports whether an item passes the context gates.
func considered(item Item, monthRe *regexp.Regexp, month int) (title, text string, mentionedMonth, ok bool) {
	title, text, mentionedMonth, reason := screen(item, monthRe, month)
	return title, text, mentionedMonth, reason == ""
}

// RejectedItem is an item a gate dropped even though its headline names the
// watched month or Ruet/Hilal, so a quiet night can be diagnosed.
type RejectedItem struct {
	Publisher string `json:"publisher"`
	Title     string `json:"title"`
	Link      string `json:"link"`
	// Reason is the first gate that dropped the item; Reasons lists every gate
	// that fired, in canonical order (Reason is Reasons[0]). An item can trip
	// more than one, and the full list is what makes a quiet night diagnosable:
	// the first reason alone can hide the gate that matters.
	Reason  string   `json:"reason"`
	Reasons []string `json:"reasons,omitempty"`
	// BodySays, when set, is the direction the item's fetched article body
	// states about the watched decision (sighted / not-sighted). The item is
	// still rejected, but such a body is worth a human check: the article may
	// corroborate an outcome the screening missed, or the rejection may have
	// come from the body itself. Empty when the body was not fetched or states
	// no outcome about the decision.
	BodySays string `json:"body_says,omitempty"`
}

const maxRejected = 25

// rejectedOrder lists the reasons from the likeliest to hide a genuine
// announcement to the least, so the cap keeps the useful ones.
var rejectedOrder = map[string]int{
	reasonPreview: 0, reasonNoKeyword: 1, reasonPrivate: 2,
	reasonZonal: 3, reasonCityScoped: 4, reasonForeign: 5,
}

// RejectedItems lists items that a gate rejected although the headline names
// the watched month or Ruet/Hilal, most suspicious reasons first, at most limit.
func RejectedItems(items []Item, month overrides.HijriMonth, limit int) []RejectedItem {
	monthRe := monthRegexp(month.Month)
	var out []RejectedItem
	for _, it := range items {
		title, text, _, reasons := screenAll(it, monthRe, month.Month)
		if len(reasons) == 0 || reasons[0] == reasonNoContext {
			continue
		}
		// The headline names the month: by a plain spelling — the title
		// alone, as always — or, for the two Eid months, by the generic
		// "Eid moon" while the screened text names no other Hijri month.
		// A summary naming another month is why screening rejected the
		// item (no-month-or-hilal), so the title alone must not claim
		// the fallback.
		namesMonth := monthRe != nil && monthRe.MatchString(apostrophes.Replace(title))
		if !namesMonth && eidMonth(month.Month) &&
			eidMoonRe.MatchString(apostrophes.Replace(title)) &&
			!namesOtherHijriMonth(text, month.Month) {
			namesMonth = true
		}
		if !namesMonth && !hilalRe.MatchString(title) {
			continue
		}
		rj := RejectedItem{Publisher: it.Publisher, Title: it.Title, Link: it.Link, Reason: reasons[0], Reasons: reasons}
		// A rejected item whose fetched body states an outcome about the watched
		// decision is worth a human check: the article may corroborate an outcome
		// the screening missed, or the rejection may have come from the body
		// itself (the private-committee gate reads it). The item stays rejected —
		// screening is not loosened.
		if d := bodyEvidence(it.Body, monthRe); d != dirUnknown {
			rj.BodySays = d.String()
		}
		out = append(out, rj)
	}
	sort.SliceStable(out, func(i, j int) bool { return rejectedOrder[out[i].Reason] < rejectedOrder[out[j].Reason] })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// NearMiss is an announcement-shaped item that produced no sighting.
type NearMiss struct {
	Publisher string `json:"publisher"`
	Title     string `json:"title"`
	Link      string `json:"link"`
}

const maxNearMisses = 25

// NearMisses lists items that passed Extract's gates but matched no candidate,
// so a silent run can be diagnosed from run.json.
func NearMisses(items []Item, sightings []Sighting, month overrides.HijriMonth, limit int) []NearMiss {
	matched := make(map[string]bool, len(sightings))
	for _, s := range sightings {
		matched[itemKey(s.Item)] = true
	}
	monthRe := monthRegexp(month.Month)
	var out []NearMiss
	for _, it := range items {
		if matched[itemKey(it)] {
			continue
		}
		if _, _, _, ok := considered(it, monthRe, month.Month); !ok {
			continue
		}
		out = append(out, NearMiss{Publisher: it.Publisher, Title: it.Title, Link: it.Link})
		if len(out) == limit {
			break
		}
	}
	return out
}

// itemKey identifies an item without treating every item that lacks a link as
// the same item.
func itemKey(it Item) string {
	if it.Link != "" {
		return it.Publisher + "\x00" + it.Link
	}
	return it.Publisher + "\x00" + it.Title
}
