package watcher

import "testing"

func wireSighting(pub, title, summary string) Sighting {
	return Sighting{
		Item:      Item{Publisher: pub, Title: title, Summary: summary, Link: "https://" + pub + "/1"},
		Candidate: d11, Direction: "sighted",
	}
}

func TestResolveAgreementFlagsRepublishedWireStory(t *testing.T) {
	const headline = "Rajab moon sighted in Pakistan, first Rajab on December 11 announces Ruet-e-Hilal Committee"
	s := []Sighting{
		wireSighting("app.com.pk", headline, ""),
		wireSighting("brecorder.com", headline+" - Business Recorder", ""),
	}
	agr, _ := ResolveAgreement(s)
	if agr == nil {
		t.Fatal("the two sources are still counted: the heuristic only flags")
	}
	if len(agr.WireCopySuspects) != 1 || !agr.NeedsReview() {
		t.Fatalf("want one wire-copy suspect and a draft, got %+v", agr.WireCopySuspects)
	}
}

func TestResolveAgreementDoesNotFlagIndependentReports(t *testing.T) {
	s := []Sighting{
		wireSighting("dawn.com", "Moon sighted, Rajab to begin on Friday: Ruet-e-Hilal Committee chairman says", ""),
		wireSighting("tribune.com.pk", "Hilal committee confirms December 11 as first of Rajab after witness testimony", ""),
	}
	agr, _ := ResolveAgreement(s)
	if agr == nil {
		t.Fatal("want agreement")
	}
	if len(agr.WireCopySuspects) != 0 || agr.NeedsReview() {
		t.Fatalf("different wording must not be flagged, got %+v", agr.WireCopySuspects)
	}
}

func TestWireCopyIgnoresShortHeadlines(t *testing.T) {
	a := wireSighting("a.example", "Rajab moon sighted", "")
	b := wireSighting("b.example", "Rajab moon sighted", "")
	if _, ok := wireSimilarity(a, b); ok {
		t.Fatal("a headline under the minimum length overlaps with everything and must not be compared")
	}
}

const wireBody = "The central committee met in Islamabad on Thursday evening and, after hearing testimony from witnesses " +
	"in Punjab, Sindh, Khyber Pakhtunkhwa and Balochistan, announced the start of the new month."

func TestWireCopyComparesSummaries(t *testing.T) {
	a := wireSighting("a.example", "Rajab on December 11", wireBody)
	b := wireSighting("b.example", "First of Rajab is Friday", wireBody)
	if _, ok := wireSimilarity(a, b); !ok {
		t.Fatal("identical summaries must be flagged")
	}
}

func TestWireCopyIgnoresGoogleSummaries(t *testing.T) {
	a := wireSighting("a.example", "Rajab on December 11", wireBody)
	b := wireSighting("b.example", "First of Rajab is Friday", wireBody)
	a.Item.Link = "https://news.google.com/rss/articles/a"
	if _, ok := wireSimilarity(a, b); ok {
		t.Fatal("a Google News summary is a headline cluster and must not be compared")
	}
}

func TestWireSimilarityCases(t *testing.T) {
	googleSummary := wireSighting("a.example", "Rajab on December 11", wireBody)
	googleSummary.Item.Link = "https://news.google.com/rss/articles/a"
	otherSummary := "The Karachi meteorological office expects cloudy skies over Sindh and Balochistan " +
		"through the weekend while coastal winds remain mild and humidity stays high."

	cases := []struct {
		name string
		a, b Sighting
		want bool
	}{
		{
			"identical headlines",
			wireSighting("a.example", "Rajab moon sighted in Pakistan, first Rajab on Friday", ""),
			wireSighting("b.example", "Rajab moon sighted in Pakistan, first Rajab on Friday", ""),
			true,
		},
		{
			"near-identical headlines below threshold",
			wireSighting("a.example", "Rajab moon sighted in Pakistan on Friday December 11", ""),
			wireSighting("b.example", "Rajab moon sighted in Pakistan on Friday morning", ""),
			false,
		},
		{
			"short identical headlines ignored",
			wireSighting("a.example", "Rajab moon sighted", ""),
			wireSighting("b.example", "Rajab moon sighted", ""),
			false,
		},
		{
			"identical summaries",
			wireSighting("a.example", "Rajab on December 11", wireBody),
			wireSighting("b.example", "First of Rajab is Friday", wireBody),
			true,
		},
		{
			"different summaries",
			wireSighting("a.example", "Rajab on December 11", wireBody),
			wireSighting("b.example", "First of Rajab is Friday", otherSummary),
			false,
		},
		{
			"Google News summaries ignored",
			googleSummary,
			wireSighting("b.example", "First of Rajab is Friday", wireBody),
			false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sim, flagged := wireSimilarity(c.a, c.b)
			if flagged != c.want {
				t.Fatalf("wireSimilarity flagged = %v (similarity %.3f), want %v", flagged, sim, c.want)
			}
			copies := findWireCopies([]string{"a", "b"}, []Sighting{c.a, c.b})
			if !c.want {
				if len(copies) != 0 {
					t.Fatalf("findWireCopies = %+v, want no suspects", copies)
				}
				return
			}
			if len(copies) != 1 || copies[0].A != "a" || copies[0].B != "b" || copies[0].Similarity != sim {
				t.Fatalf("findWireCopies = %+v, want one a-b pair with similarity %.3f", copies, sim)
			}
		})
	}
}

func TestAgreementOutletsAreNamedAndFamiliesAreKept(t *testing.T) {
	s := []Sighting{
		sight("Radio Pakistan", "https://radio.gov.pk/1", d11),
		sight("dawn.com", "https://www.dawn.com/news/1", d11),
	}
	agr, _ := ResolveAgreement(s)
	if agr == nil {
		t.Fatal("want agreement")
	}
	if len(agr.Families) != 2 || len(agr.Outlets) != 2 {
		t.Fatalf("families = %v outlets = %v", agr.Families, agr.Outlets)
	}
	for _, o := range agr.Outlets {
		if o == "state-media" || o == "" {
			t.Errorf("outlets must name outlets, not families: %v", agr.Outlets)
		}
	}
}
