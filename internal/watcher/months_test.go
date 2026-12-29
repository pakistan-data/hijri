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
// one Eid month can be meant: both Eid months claim the phrase, and no
// other month does.
func TestEidMoonNamesTheWatchedEidMonth(t *testing.T) {
	for _, m := range []int{10, 12} {
		month := overrides.HijriMonth{Year: 1448, Month: m}
		items := []Item{art("a", "Eid moon sighted in Pakistan", "https://a/1")}
		got := Extract(items, decCands, month)
		if len(got) != 1 || got[0].Candidate != d11 {
			t.Errorf("month %d: got %+v, want one sighting for %s", m, got, d11)
		}
	}
	for m := 1; m <= 12; m++ {
		if m == 10 || m == 12 {
			continue
		}
		if monthRegexp(m).MatchString("Eid moon sighted in Pakistan") {
			t.Errorf("month %d must not claim %q", m, "Eid moon sighted in Pakistan")
		}
	}
}
