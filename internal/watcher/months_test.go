package watcher

import (
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

var numericLeaf = regexp.MustCompile(`^\d+$`)

// A recorded month must be recognisable by the extractor: at least one of its
// source URLs must name the month (any spelling in MonthNameVariants) or
// Ruet/Hilal, so the watcher can match that month's announcements from a
// known spelling. A source whose leaf is only an article id (Dawn-style
// numeric paths) has no slug to check; an entry with no checkable slug at all
// passes, there being no spelling to compare against months.go. This test
// deliberately reads the real overrides.json. If a new month fails here, no
// source spells the month the way months.go lists it: add that spelling there.
func TestMonthVariantsCoverKnownSources(t *testing.T) {
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range set.Entries() {
		monthRe := monthRegexp(e.Hijri.Month)
		var covered, checkable bool
		for _, src := range e.Sources {
			u, err := url.Parse(src)
			if err != nil {
				continue
			}
			path := strings.Trim(u.Path, "/")
			leaf := path[strings.LastIndex(path, "/")+1:]
			if numericLeaf.MatchString(leaf) {
				continue // article id only, no slug to check (e.g. dawn.com/news/1920308)
			}
			checkable = true
			text := strings.ReplaceAll(path, "/", " ")
			if monthRe.MatchString(text) || hilalRe.MatchString(text) {
				covered = true
				break
			}
		}
		if checkable && !covered {
			t.Errorf("%s: no source URL names the month (any spelling of hijri.MonthNameVariants) "+
				"or Ruet/Hilal; if an outlet spells the month in a way months.go does not "+
				"list yet, add that spelling there", e.Hijri)
		}
	}
}

func TestMonthRegexpSpellings(t *testing.T) {
	for _, c := range []struct {
		month int
		text  string
	}{
		{4, "Rabi ul Thani moon sighted"},
		{5, "Jumada ul Awwal moon sighted"},
		{11, "Zil Qadah moon sighted"},
		{11, "Dhu al-Qadah moon sighted"},
		{12, "Zil Hijjah moon sighted"},
		{12, "zilhajj moon sighted"},
		{1, "Moharram moon sighted"},
		{4, "Rabi al-Akhir moon sighted"},
		{6, "Jumada al-Akhira moon sighted"},
		{11, "Zul Qadah moon sighted"},
		{11, "Zil-Qada moon sighted"},
		{12, "Zil Hijja moon sighted"},
		{12, "Zul Hajj moon sighted"},
		{12, "Eid-ul-Azha moon sighted"},
		{12, "Zil Haj moon sighted"},
		{9, "Ramadhan moon sighted"},
		// Seen in real headlines of the 1448-05 and 1448-06 nights (Daily Pakistan,
		// Dunya, Express): "Jumadi" with an i, and "Jamadusani".
		{5, "Jumadi-ul-Awwal 1448 AH Moon Sighted in Pakistan"},
		{5, "Jumadi al-Awwal Moon Not Sighted in Pakistan"},
		{6, "Jumadi ul-Sani moon not sighted"},
		{6, "Jumadi-ul-Thani moon sighted"},
		{6, "jamadusani moon not sighted"},
	} {
		if !monthRegexp(c.month).MatchString(c.text) {
			t.Errorf("month %d: %q not matched", c.month, c.text)
		}
	}
}

// Extraction must never contradict a recorded start date. Each recorded
// source slug stands in for a headline; if it yields a sighting at all, the
// sighting must be for the date recorded in overrides.json. This replays the
// real entries (including the three Nation headlines that say "sighted" for a
// 30-day month) without needing recorded run.json files.
func TestExtractNeverContradictsRecordedDates(t *testing.T) {
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	es := set.Entries()
	for i := 1; i < len(es); i++ {
		prev, cur := es[i-1], es[i]
		cands := []Candidate{
			{Date: prev.Start.AddDays(29), Sighted: true},
			{Date: prev.Start.AddDays(30), Sighted: false},
		}
		for _, src := range cur.Sources {
			u, err := url.Parse(src)
			if err != nil {
				continue
			}
			p := strings.TrimRight(u.Path, "/")
			slug := p[strings.LastIndex(p, "/")+1:]
			if numericLeaf.MatchString(slug) {
				continue // article id only, no slug to read
			}
			title := strings.ReplaceAll(slug, "-", " ")
			for _, s := range Extract([]Item{{Publisher: "x", Title: title, Link: src}}, cands, cur.Hijri) {
				if s.Candidate != cur.Start {
					t.Errorf("%s: %q gave %s, recorded start is %s", cur.Hijri, title, s.Candidate, cur.Start)
				}
			}
		}
	}
}

// Every Google query name must be matched by the month regexp, or the
// watcher would fetch articles it then ignores. The list stays short (at most
// three names per month) because each name is one request per run.
func TestMonthQueryNamesAreMatchable(t *testing.T) {
	for m := 1; m <= 12; m++ {
		names := hijri.MonthQueryNames(m)
		if len(names) < 1 || len(names) > 3 {
			t.Errorf("month %d: %d query names, want 1-3", m, len(names))
		}
		for _, n := range names {
			if !monthRegexp(m).MatchString(n) {
				t.Errorf("month %d: query name %q is not matched by the month regexp", m, n)
			}
		}
	}
}

// No spelling of one month may be read as another month: the wider list must
// not make the watcher mistake one announcement for the next.
func TestMonthVariantsDoNotCollide(t *testing.T) {
	for m := 1; m <= 12; m++ {
		for _, v := range hijri.MonthNameVariants(m) {
			for other := 1; other <= 12; other++ {
				if other != m && monthRegexp(other).MatchString(v+" moon sighted") {
					t.Errorf("%q (month %d) is also matched as month %d", v, m, other)
				}
			}
		}
	}
}

// Spellings used in headlines about these months.
func TestMonthRegexpMatchesPublishedSpellings(t *testing.T) {
	for headline, month := range map[string]int{
		"Jamadi-ul-Awwal moon sighted, first day to fall on Tuesday":             5,
		"Jumadi-ul-Awwal 1448 AH Moon Sighted in Pakistan, first day on Oct. 13": 5,
		"Fifth Islamic Month Jumada ul Awwal Moon Sighted in Pakistan":           5,
		"Jumada-ul-Sani moon not sighted in Pakistan":                            6,
		"Jamadi-ul-Sani Moon Not Sighted in Pakistan; First Day on Nov. 12":      6,
		"Jumada al-Thani moon not sighted in Pakistan":                           6,
		"Jumada al-Akhir moon sighted in Pakistan":                               6,
		"Jumada-ul-Akhir moon sighted in Pakistan":                               6,
		"Jumada al-Thaniyah moon sighted in Pakistan":                            6,
		"Jumada al-Thaniya moon sighted in Pakistan":                             6,
	} {
		if !monthRegexp(month).MatchString(headline) {
			t.Errorf("month %d not recognised in %q", month, headline)
		}
	}
}

// "Eid moon" does not spell out which Eid, but in one watched window only
// one Eid month can be meant: both Eid months claim the phrase, only while
// the full screened text names no other month — eligibility is decided
// once for the whole item, so an isolated clause cannot regain the phrase
// — and a plain month name is authoritative; no other month does.
func TestEidMoonNamesTheWatchedEidMonth(t *testing.T) {
	shawwal := overrides.HijriMonth{Year: 1448, Month: 10}
	dhulHijjah := overrides.HijriMonth{Year: 1448, Month: 12}
	for _, c := range []struct {
		name  string
		title string
		month overrides.HijriMonth
		want  int
	}{
		{"bare phrase, watching Shawwal", "Eid moon sighted in Pakistan", shawwal, 1},
		{"bare phrase, watching Dhul-Hijjah", "Eid moon sighted in Pakistan", dhulHijjah, 1},
		{"hyphenated bare phrase", "Eid-moon sighted in Pakistan", dhulHijjah, 1},
		{"explicit month agrees with the watched one", "Eid moon sighting confirmed for Shawwal in Pakistan", shawwal, 1},
		{"explicit month conflicts with the watched one", "Eid moon sighting confirmed for Dhul Hijjah in Pakistan", shawwal, 0},
		{"conflict the other way", "Eid moon sighting confirmed for Shawwal in Pakistan", dhulHijjah, 0},
		{"explicit date through the fallback", "Eid moon sighted, December 11", shawwal, 1},
		{"explicit date, conflicting month", "Eid moon sighting confirmed for Dhul Hijjah on December 11", shawwal, 0},
		{"another month elsewhere: the Eid clause is not the forecast's subject", "Shawwal moon sighted in Pakistan; for Dhul Hijjah, PMD predicts Eid moon", shawwal, 1},
		{"another month elsewhere: no date context for the isolated Eid clause", "Eid moon confirmed, December 11. Shawwal moon sighted in Pakistan. The Ruet committee confirmed Dhul Hijjah", shawwal, 0},
		{"the watched month's own spelling does not disable the fallback", "Eid moon confirmed, December 11. Shawwal moon sighted in Pakistan. The Ruet committee announced the month", shawwal, 1},
		{"a non-Eid month does not claim the phrase", "Eid moon sighted in Pakistan", rajab, 0},
	} {
		got := Extract([]Item{art("a", c.title, "https://a/1")}, decCands, c.month)
		if len(got) != c.want {
			t.Errorf("%s: got %d sighting(s) %+v, want %d", c.name, len(got), got, c.want)
			continue
		}
		if c.want == 1 && got[0].Candidate != d11 {
			t.Errorf("%s: got %+v, want the sighting for %s", c.name, got, d11)
		}
	}
}

// The fallback's eligibility is decided once from the full screened text,
// summary included: a summary naming another month disables it for the
// whole item. The summary's Ruet mention lets the item past the mention
// gate (hilalRe), so the isolated "Eid moon" clause must not regain the
// phrase in the context checks and evidence the date.
func TestEidMoonFallbackEligibilityUsesTheFullText(t *testing.T) {
	shawwal := overrides.HijriMonth{Year: 1448, Month: 10}
	it := Item{Publisher: "a", Title: "Eid moon sighted, December 11.", Summary: "The Ruet committee confirmed Dhul Hijjah.", Link: "https://a/1"}
	if got := Extract([]Item{it}, decCands, shawwal); len(got) != 0 {
		t.Errorf("got %+v, want no sighting: the summary names another month", got)
	}
}
