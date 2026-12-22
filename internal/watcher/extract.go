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
}

// pktLoc is a fixed zone: Pakistan has no DST, and this avoids needing tzdata.
var pktLoc = time.FixedZone("PKT", 5*3600)

var (
	tagRe     = regexp.MustCompile(`<[^>]*>`)
	hilalRe   = regexp.MustCompile(`(?i)\b(?:ruet|hilal)\b`)
	sightedRe = regexp.MustCompile(`(?i)\bsighted\b`)
	// "no moon sighted", "no Rajab moon sighted" and "no moon was sighted":
	// one adjective may sit between "no" and the moon word, and auxiliaries
	// may sit between the moon word and the outcome.
	notSightedRe = regexp.MustCompile(`(?i)\b(?:not|nowhere)\b(?:\W+\w+){0,3}?\W+(?:sighted|sighting|seen|visible)\b` +
		`|\bno\W+(?:sighted|sighting|seen|visible)\b` +
		`|\bno\b(?:\W+\w+){0,1}?\W+(?:moon|crescent|hilal)\b(?:\W+\w+){0,3}?\W+(?:sighted|sighting|seen|visible)\b`)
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

	// "to be sighted tonight" reads as a sighting to sightedRe, so future-tense
	// forms are previews too. "could not be sighted" does not match: "not" sits
	// between the words. "meets on Friday" / "meets on December 11" announces
	// the meeting, not its outcome, so it is a preview as well.
	tentativeRe = regexp.MustCompile(`(?i)\b(?:will meet|to meet|meets? (?:today|tonight|on\b)|meeting (?:underway|today|tonight)|(?:to|will|may|might|can|could|should|would) be sighted)\b`)

	// Hedges are previews only when no outcome comes before them:
	// "Shaban moon sighted, Ramadan expected to start March 1" reports a
	// sighting, "Rajab moon not expected to be visible" and "committee expected
	// to announce" do not.
	hedgeRe = regexp.MustCompile(`(?i)\b(?:expected to|likely to)\b`)

	// forecastRe marks a headline that predicts the sighting instead of
	// reporting it. "Moon will not be visible, says Suparco" would otherwise
	// read as not sighted, and "can be easily sighted" as sighted. It is matched
	// against the headline only, after normalizeNegations ("won't" is "wo not"),
	// because reports of the announcement often recall the forecast in their
	// summary.
	forecastRe = regexp.MustCompile(`(?i)\b(?:suparco|pmd|met\s+(?:office|department)|meteorologi\w*|forecast\w*|predict\w*|chances?|possibility|unlikely|impossible)\b` +
		`|\b(?:will|wo|can|ca|may|might)\s+(?:not\s+)?be\s+(?:\w+\s+)?(?:visible|seen|sighted)\b`)

	weekdayRe  = regexp.MustCompile(`(?i)\b(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	tomorrowRe = regexp.MustCompile(`(?i)\b(day\s+after\s+)?tomorrow\b`)
	startCueRe = regexp.MustCompile(`(?i)\b(?:begin|begins|start|starts|commence|commences|fall|falls|observed|first)\b`)
	pakistanRe = regexp.MustCompile(`(?i)\bpakistan\b`)
	// Announcements from other countries are never evidence about Pakistan's
	// month start, whatever date they name.
	foreignRe = regexp.MustCompile(`(?i)\b(?:saudi|ksa|uae|emirates|gulf|oman|kuwait|qatar|bahrain|indonesia|malaysia|india|indian|bangladesh|afghanistan|iran|egypt|` +
		`makkah|mecca|madinah|medina|haramain|arab|turkey|turkiye|morocco|brunei|singapore|sri\s+lanka|uk|britain|south\s+africa|jordan|iraq|yemen|middle\s+east|` +
		`emirati|omani|kuwaiti|qatari|bahraini|turkish|iranian|afghan|bangladeshi|malaysian|indonesian|british|lankan|egyptian|moroccan|jordanian|iraqi|yemeni|` +
		`riyadh|jeddah|dubai|abu\s+dhabi|sharjah|muscat|doha|cairo|tehran|kabul|dhaka|delhi|mumbai|colombo|london|ankara|istanbul|jakarta|kuala\s+lumpur)\b`)
	privateRe   = regexp.MustCompile(`(?i)\b(?:popalzai|qasim\s+ali\s+khan)\b`)
	apostrophes = strings.NewReplacer("'", "", "\u2019", "", "\u2018", "", "\u02bf", "", "\u02bb", "")
)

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
		title, text, mentionedMonth, ok := considered(item, monthRe)
		if !ok {
			continue
		}

		// The headline states the outcome; a summary often quotes other
		// announcements ("not sighted in Saudi Arabia"), so it is only a
		// fallback for the direction. A summary that names another country is
		// quoting that country's outcome, which is never evidence about
		// Pakistan's month start — so then the headline alone sets the
		// direction (screen has already guaranteed the headline itself names
		// no foreign country). Without this, two foreign quotes could satisfy
		// the two-source rule's direction requirement, and a foreign "not
		// sighted" could suppress a date the domestic headline states.
		dir := itemDirection(title, text)
		if foreignRe.MatchString(text) {
			dir = sightingDirection(title)
		}

		// A summary that mentions another country may quote that country's
		// dates, which can equal a candidate. Then only the headline may name
		// the date. Fails closed.
		searchText := text
		if foreignRe.MatchString(text) {
			searchText = title
		}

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
			!foreignRe.MatchString(text)

		for _, t := range targets {
			if (dir == dirSighted && !t.c.Sighted) || (dir == dirNotSighted && t.c.Sighted) {
				continue
			}
			matched := ""
			for _, re := range t.pats {
				if m := re.FindString(searchText); m != "" {
					matched = m
					break
				}
			}
			if matched == "" && dirOnly {
				matched = "direction only: " + dir.String()
			}
			if matched == "" {
				matched = relativeMatch(searchText, item.Published, t.c.Date)
			}
			if matched != "" {
				out = append(out, Sighting{
					Item: item, Candidate: t.c.Date,
					MatchedStr: matched, Direction: dir.String(),
				})
			}
		}
	}
	return out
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
	if ahead := target.ToJDN() - pubDay.ToJDN(); ahead < 0 || ahead > 2 {
		return ""
	}

	wd := strings.ToLower(time.Date(target.Year, time.Month(target.Month), target.Day,
		0, 0, 0, 0, time.UTC).Weekday().String())
	for _, clause := range clauseRe.Split(text, -1) {
		if !startCueRe.MatchString(clause) {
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
// whole text only when the headline states none.
func itemDirection(title, text string) direction {
	if d := sightingDirection(title); d != dirUnknown {
		return d
	}
	return sightingDirection(text)
}

func sightingDirection(text string) direction {
	text = normalizeNegations(text)
	switch {
	case notSightedRe.MatchString(text):
		return dirNotSighted
	case sightedRe.MatchString(text):
		return dirSighted
	}
	return dirUnknown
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

func monthRegexp(month int) *regexp.Regexp {
	var parts []string
	for _, v := range hijri.MonthNameVariants(month) {
		fields := strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '-' })
		for i := range fields {
			fields[i] = regexp.QuoteMeta(fields[i])
		}
		parts = append(parts, strings.Join(fields, `[\s\-]*`))
	}
	if len(parts) == 0 {
		return nil
	}
	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(parts, "|") + `)\b`)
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
	reasonForeign   = "foreign"           // the headline names another country
	reasonPrivate   = "private-committee" // Popalzai / Qasim Ali Khan
	reasonPreview   = "preview"           // if/whether, "?", "expected to", "to be sighted", forecasts
	reasonNoKeyword = "no-keyword"        // no moon/sighting/hilal word
	reasonNoContext = "no-month-or-hilal" // names neither the watched month nor Ruet/Hilal
)

// hedgedPreview reports whether text hedges ("expected to", "likely to")
// without the headline having stated an outcome before the hedge.
// text starts with title, so an index into one is an index into the other. The
// outcome must end before the hedge: "moon not expected to be visible" states
// "not ... visible" across the hedge and stays a preview.
func hedgedPreview(title, text string) bool {
	h := hedgeRe.FindStringIndex(text)
	if h == nil {
		return false
	}
	m := notSightedRe.FindStringIndex(title)
	if m == nil {
		m = sightedRe.FindStringIndex(title)
	}
	return m == nil || m[1] > h[0]
}

// gateInput is what a context gate reads: the screened headline, the
// searchable text and whether the text names the watched month.
type gateInput struct {
	title          string
	text           string
	mentionedMonth bool
}

// gate is one context check screen applies to an item. check returns the
// reason the item is rejected, or "" when the item passes.
type gate struct {
	name  string
	check func(gateInput) string
}

// screenGates lists the context gates in evaluation order. The order is
// behaviour: the first gate to fire sets the item's reason, so an item that
// trips several checks is reported under the first one in the list (a forecast
// about a foreign country is "foreign", not "preview"). The golden corpus
// pins the order; rejectedOrder ranks the reasons for the run.json listing
// and is a separate, diagnostic ordering.
var screenGates = []gate{
	{
		name: "foreign-announcement",
		check: func(in gateInput) string {
			// Fail closed: foreign announcements are never evidence.
			if foreignRe.MatchString(in.title) {
				return reasonForeign
			}
			return ""
		},
	},
	{
		name: "private-committee",
		check: func(in gateInput) string {
			// The summary is searched too, so a private committee quoted in it
			// vetoes a headline that looks like an announcement (fails closed).
			if privateRe.MatchString(in.text) {
				return reasonPrivate
			}
			return ""
		},
	},
	{
		name: "preview-or-forecast",
		check: func(in gateInput) string {
			if tentativeTitleRe.MatchString(in.title) || strings.Contains(in.title, "?") ||
				tentativeRe.MatchString(in.text) || forecastRe.MatchString(normalizeNegations(in.title)) ||
				hedgedPreview(in.title, in.text) {
				return reasonPreview
			}
			return ""
		},
	},
	{
		name: "no-moon-keyword",
		check: func(in gateInput) string {
			if !hasSightingKeyword(strings.ToLower(in.text)) {
				return reasonNoKeyword
			}
			return ""
		},
	},
	{
		name: "no-month-or-hilal",
		check: func(in gateInput) string {
			if !in.mentionedMonth && !hilalRe.MatchString(in.text) {
				return reasonNoContext
			}
			return ""
		},
	},
}

// screen applies the context gates to one item. It returns the headline
// (outlet suffix removed for Google News items), the searchable text, whether
// the text names the watched month, and the reason the item was rejected ("" if
// it passed). Google News summaries are never searched: they are clusters of
// other outlets' headlines.
//
// The private-committee and preview gates read the summary too, so a summary can
// veto a headline that looks like an announcement. That is deliberate (it fails
// closed); rejected items are listed in run.json with the reason.
func screen(item Item, monthRe *regexp.Regexp) (title, text string, mentionedMonth bool, reason string) {
	title = stripTags(item.Title)
	if isGoogleLink(item.Link) {
		// Google News appends " - Outlet"; the outlet name is not evidence about
		// the story ("... in Sri Lanka - Daily Pakistan" is not about Pakistan).
		title = stripPublisherSuffix(title)
	}
	text = title
	if !isGoogleLink(item.Link) {
		text += " " + stripTags(item.Summary)
	}
	mentionedMonth = monthRe != nil && monthRe.MatchString(apostrophes.Replace(text))
	in := gateInput{title: title, text: text, mentionedMonth: mentionedMonth}
	for _, g := range screenGates {
		if reason := g.check(in); reason != "" {
			// A rejected item reports no month, even when the text names one.
			return title, text, false, reason
		}
	}
	return title, text, mentionedMonth, ""
}

// considered reports whether an item passes the context gates.
func considered(item Item, monthRe *regexp.Regexp) (title, text string, mentionedMonth, ok bool) {
	title, text, mentionedMonth, reason := screen(item, monthRe)
	return title, text, mentionedMonth, reason == ""
}

// RejectedItem is an item a gate dropped even though its headline names the
// watched month or Ruet/Hilal, so a quiet night can be diagnosed.
type RejectedItem struct {
	Publisher string `json:"publisher"`
	Title     string `json:"title"`
	Link      string `json:"link"`
	Reason    string `json:"reason"`
}

const maxRejected = 25

// rejectedOrder lists the reasons from the likeliest to hide a genuine
// announcement to the least, so the cap keeps the useful ones.
var rejectedOrder = map[string]int{
	reasonPreview: 0, reasonNoKeyword: 1, reasonPrivate: 2, reasonForeign: 3,
}

// RejectedItems lists items that a gate rejected although the headline names
// the watched month or Ruet/Hilal, most suspicious reasons first, at most limit.
func RejectedItems(items []Item, month overrides.HijriMonth, limit int) []RejectedItem {
	monthRe := monthRegexp(month.Month)
	var out []RejectedItem
	for _, it := range items {
		title, _, _, reason := screen(it, monthRe)
		if reason == "" || reason == reasonNoContext {
			continue
		}
		namesMonth := monthRe != nil && monthRe.MatchString(apostrophes.Replace(title))
		if !namesMonth && !hilalRe.MatchString(title) {
			continue
		}
		out = append(out, RejectedItem{Publisher: it.Publisher, Title: it.Title, Link: it.Link, Reason: reason})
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
		if _, _, _, ok := considered(it, monthRe); !ok {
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
