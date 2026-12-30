package watcher

import (
	"strings"
	"testing"
)

func TestPRBody(t *testing.T) {
	a := Sighting{Item: Item{Publisher: "a.example", Title: "Rajab [moon] sighted", Link: "https://a/1"},
		Candidate: d11, MatchedStr: "December 11", Direction: "sighted"}
	b := Sighting{Item: Item{Publisher: "b.example", Title: "Moon sighted", Link: "https://b/1"},
		Candidate: d11, MatchedStr: "Friday", Direction: "sighted"}
	c := Sighting{Item: Item{Publisher: "c.example", Title: "x", Link: "https://c/1"},
		Candidate: d12, MatchedStr: "Dec 12", Direction: "not-sighted"}
	res := &RunResult{
		WatchedMonth: "1448-07-01",
		Candidates:   []string{"2026-12-11", "2026-12-12"},
		Agreement:    &Agreement{Date: d11, Sightings: []Sighting{a, b}},
		Sightings:    []Sighting{a, b, c},
	}
	body := res.PRBody()
	for _, want := range []string{
		"Rajab 1448", "Friday / جمعہ", "Saturday / ہفتہ", "← proposed",
		"https://a/1", "Rajab (moon) sighted", "c.example", "zonal committee", "29 days",
		"pick it up when redeployed",
		// The candidate table: each row shows the month length the start
		// implies for the previous month, and the proposed one is marked.
		"### Candidate dates",
		"| 2026-12-11 (Friday / جمعہ) ← proposed | 29 days | sighted |",
		"| 2026-12-12 (Saturday / ہفتہ) | 30 days | not sighted |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PR body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "need a new release") {
		t.Errorf("PR body still says a release is needed:\n%s", body)
	}
	if (&RunResult{}).PRBody() != "" {
		t.Error("no agreement must give an empty body")
	}
}

// The proposed date can be the 30-day candidate; the table's mark and the
// checklist's implied length must follow it, not the first row.
func TestPRBodyProposedSecondCandidate(t *testing.T) {
	s1 := Sighting{Item: Item{Publisher: "a.example", Title: "Moon not sighted", Link: "https://a/1"},
		Candidate: d12, MatchedStr: "December 12", Direction: "not-sighted"}
	s2 := Sighting{Item: Item{Publisher: "b.example", Title: "Moon not sighted", Link: "https://b/1"},
		Candidate: d12, MatchedStr: "tomorrow", Direction: "not-sighted"}
	res := &RunResult{
		WatchedMonth: "1448-07-01",
		Candidates:   []string{"2026-12-11", "2026-12-12"},
		Agreement: &Agreement{Date: d12, Families: []string{"a.example", "b.example"},
			Outlets: []string{"a.example", "b.example"}, Sightings: []Sighting{s1, s2}},
		Sightings: []Sighting{s1, s2},
	}
	body := res.PRBody()
	for _, want := range []string{
		"| 2026-12-11 (Friday / جمعہ) | 29 days | sighted |",
		"| 2026-12-12 (Saturday / ہفتہ) ← proposed | 30 days | not sighted |",
		"This implies the previous month had **30 days** (moon not sighted)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PR body missing %q:\n%s", want, body)
		}
	}
}

// Feed text must never reach the PR body as live markdown.
func TestPRBodySanitizesFeedText(t *testing.T) {
	evil := Sighting{
		Item: Item{Publisher: "evil`.example\n# Heading @octocat",
			Title: "x](https://evil.example) @octocat", Link: "https://a/1"},
		Candidate: d11, MatchedStr: "Dec`11", Direction: "sighted"}
	ok := Sighting{Item: Item{Publisher: "b.example", Title: "Moon sighted", Link: "https://b/1"},
		Candidate: d11, MatchedStr: "Friday", Direction: "sighted"}
	dissent := Sighting{
		Item:      Item{Publisher: "x.example @octocat", Title: "t", Link: "https://c/1) [click](https://evil.example"},
		Candidate: d12, MatchedStr: "Dec 12", Direction: "not-sighted"}
	res := &RunResult{
		WatchedMonth: "1448-07-01",
		Candidates:   []string{"2026-12-11", "2026-12-12"},
		Agreement:    &Agreement{Date: d11, Sightings: []Sighting{evil, ok}},
		Sightings:    []Sighting{evil, ok, dissent},
	}
	body := res.PRBody()
	for _, want := range []string{
		"`evil.example # Heading @octocat`", // one line, one code span
		"`Dec11`",
		"`x.example @octocat`",
		"wire story",
		"`https://c/1) [click](https://evil.example`",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PR body missing %q:\n%s", want, body)
		}
	}
	for _, bad := range []string{"\n# Heading", "](https://evil.example)"} {
		if strings.Contains(body, bad) {
			t.Errorf("PR body contains live markup %q:\n%s", bad, body)
		}
	}
}

// Dissenting links render like the evidence, rejected and near-miss lists:
// a well-formed http(s) URL is a clickable autolink, anything else falls
// back to a code span.
func TestPRBodyDissentLinksAreClickable(t *testing.T) {
	agreed := Sighting{Item: Item{Publisher: "a.example", Title: "Moon sighted", Link: "https://a/1"},
		Candidate: d11, MatchedStr: "Friday", Direction: "sighted"}
	dissent := Sighting{Item: Item{Publisher: "b.example", Title: "t", Link: "https://d/1"},
		Candidate: d12, MatchedStr: "Dec 12", Direction: "not-sighted"}
	malformed := Sighting{Item: Item{Publisher: "c.example", Title: "t", Link: "https://c/1) [click](https://evil.example"},
		Candidate: d12, MatchedStr: "Dec 12", Direction: "not-sighted"}
	res := &RunResult{
		WatchedMonth: "1448-07-01",
		Candidates:   []string{"2026-12-11", "2026-12-12"},
		Agreement:    &Agreement{Date: d11, Sightings: []Sighting{agreed}},
		Sightings:    []Sighting{agreed, dissent, malformed},
	}
	body := res.PRBody()
	for _, want := range []string{
		"<https://d/1>", // clickable autolink
		"`https://c/1) [click](https://evil.example`", // malformed falls back to a code span
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PR body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "](https://evil.example)") {
		t.Errorf("PR body contains live markup:\n%s", body)
	}
}

func TestPRBodyNamesOutletsAndWireCopySuspects(t *testing.T) {
	res := &RunResult{
		WatchedMonth: "1448-07-01",
		Candidates:   []string{"2026-12-11", "2026-12-12"},
		Agreement: &Agreement{
			Date:     d11,
			Families: []string{"dawn.com", "state-media"},
			Outlets:  []string{"dawn.com", "app.com.pk"},
			WireCopySuspects: []WireCopy{
				{A: "dawn.com", B: "state-media", Similarity: 0.82},
			},
		},
	}
	body := res.PRBody()
	for _, want := range []string{
		"2 independent sources report", "`dawn.com`, `app.com.pk`", "Outlets with one owner count once",
		"possible wire copy", "82% of the words match",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("PR body missing %q:\n%s", want, body)
		}
	}
}

// Only http(s) URLs become links; "<word>" would be read as HTML.
func TestLinkTo(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.example/x":     "<https://a.example/x>",
		"http://a.example/x":      "<http://a.example/x>",
		"details":                 "`details`",
		"javascript:alert(1)":     "`javascript:alert(1)`",
		"mailto:a@b.example":      "`mailto:a@b.example`",
		"@octocat":                "`@octocat`",
		"https://a.example/<img>": "`https://a.example/<img>`",
	} {
		if got := linkTo(in); got != want {
			t.Errorf("linkTo(%q) = %q, want %q", in, got, want)
		}
	}
}
