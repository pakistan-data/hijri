package watcher

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// The golden corpus pins the extractor's exact behaviour: for one item, the
// screened title, whether the watched month is named, the rejection reason and
// every sighting with its candidate, matched string, direction and the rule
// that matched it. It is the baseline a change to the extraction logic must
// prove itself against.
//
// An intentional behaviour change updates the file and reviews the diff:
//
//	go test ./internal/watcher -run TestGoldenExtract -update
var updateGolden = flag.Bool("update", false,
	"rewrite testdata/golden/extract.json from the current extractor")

const goldenPath = "testdata/golden/extract.json"

// goldenItem is the fixture item. Published is a pointer so an item without
// one serialises as absent rather than as year 1.
type goldenItem struct {
	Publisher string     `json:"publisher"`
	Title     string     `json:"title"`
	Summary   string     `json:"summary,omitempty"`
	Body      string     `json:"body,omitempty"`
	Link      string     `json:"link"`
	Published *time.Time `json:"published,omitempty"`
}

func (gi goldenItem) toItem() Item {
	it := Item{Publisher: gi.Publisher, Title: gi.Title, Link: gi.Link, Summary: gi.Summary, Body: gi.Body}
	if gi.Published != nil {
		it.Published = *gi.Published
	}
	return it
}

// goldenWant is the behaviour the corpus records.
type goldenWant struct {
	Title          string           `json:"title"`           // screened headline: tags stripped, Google outlet suffix removed
	MentionedMonth bool             `json:"mentioned_month"` // whether the searchable text names the watched month
	Reason         string           `json:"reason"`          // "" when the item passed every gate
	Sightings      []goldenSighting `json:"sightings"`
}

type goldenSighting struct {
	Candidate  date.Date `json:"candidate"`
	MatchedStr string    `json:"matched_str"`
	Direction  string    `json:"direction"`
	Rule       string    `json:"rule"`
}

type goldenCase struct {
	Name       string      `json:"name"`
	Note       string      `json:"note,omitempty"`
	Month      string      `json:"watched_month"` // Hijri month as "YYYY-MM"
	Candidates []Candidate `json:"candidates"`
	Item       goldenItem  `json:"item"`
	Want       goldenWant  `json:"want"`
}

type goldenDoc struct {
	Cases []goldenCase `json:"cases"`
}

func loadGolden(t *testing.T) goldenDoc {
	t.Helper()
	var doc goldenDoc
	readJSON(t, goldenPath, &doc)
	if len(doc.Cases) == 0 {
		t.Fatal("no golden cases")
	}
	seen := make(map[string]bool, len(doc.Cases))
	for _, c := range doc.Cases {
		switch {
		case c.Name == "":
			t.Error("case with an empty name")
		case seen[c.Name]:
			t.Errorf("duplicate case name %q", c.Name)
		}
		seen[c.Name] = true
		if _, err := goldenMonth(c.Month); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
		if len(c.Candidates) == 0 {
			t.Errorf("%s: no candidates", c.Name)
		}
	}
	return doc
}

func goldenMonth(s string) (overrides.HijriMonth, error) {
	var y, m int
	n, err := fmt.Sscanf(s, "%d-%d", &y, &m)
	if err != nil || n != 2 || y < 1 || m < 1 || m > 12 {
		return overrides.HijriMonth{}, fmt.Errorf("watched_month %q: want YYYY-MM", s)
	}
	return overrides.HijriMonth{Year: y, Month: m}, nil
}

func TestGoldenExtract(t *testing.T) {
	doc := loadGolden(t)
	if *updateGolden {
		recordGolden(t, &doc)
		return
	}
	for _, c := range doc.Cases {
		c := c
		t.Run(c.Name, func(t *testing.T) {
			month, err := goldenMonth(c.Month)
			if err != nil {
				t.Fatal(err)
			}
			item := c.Item.toItem()
			title, _, mentionedMonth, reason := screen(item, monthRegexp(month.Month), month.Month)
			if title != c.Want.Title {
				t.Errorf("screen title = %q, want %q", title, c.Want.Title)
			}
			if mentionedMonth != c.Want.MentionedMonth {
				t.Errorf("mentioned_month = %v, want %v", mentionedMonth, c.Want.MentionedMonth)
			}
			if reason != c.Want.Reason {
				t.Errorf("reason = %q, want %q", reason, c.Want.Reason)
			}
			got := Extract([]Item{item}, c.Candidates, month)
			if len(got) != len(c.Want.Sightings) {
				t.Fatalf("got %d sightings %+v, want %d: %+v",
					len(got), got, len(c.Want.Sightings), c.Want.Sightings)
			}
			for i, w := range c.Want.Sightings {
				g := got[i]
				if g.Candidate != w.Candidate || g.MatchedStr != w.MatchedStr ||
					g.Direction != w.Direction || g.Rule != w.Rule {
					t.Errorf("sighting[%d] = candidate %s matched %q direction %q rule %q, want candidate %s matched %q direction %q rule %q",
						i, g.Candidate, g.MatchedStr, g.Direction, g.Rule, w.Candidate, w.MatchedStr, w.Direction, w.Rule)
				}
			}
		})
	}
}

// recordGolden fills every Want from the current implementation and rewrites
// the file. It exists so a behaviour change is a reviewed diff, never a
// silently re-recorded baseline.
func recordGolden(t *testing.T, doc *goldenDoc) {
	t.Helper()
	for i := range doc.Cases {
		c := &doc.Cases[i]
		month, err := goldenMonth(c.Month)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		item := c.Item.toItem()
		title, _, mentionedMonth, reason := screen(item, monthRegexp(month.Month), month.Month)
		want := goldenWant{
			Title:          title,
			MentionedMonth: mentionedMonth,
			Reason:         reason,
			Sightings:      []goldenSighting{},
		}
		for _, s := range Extract([]Item{item}, c.Candidates, month) {
			want.Sightings = append(want.Sightings, goldenSighting{
				Candidate:  s.Candidate,
				MatchedStr: s.MatchedStr,
				Direction:  s.Direction,
				Rule:       s.Rule,
			})
		}
		c.Want = want
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goldenPath, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d cases)", goldenPath, len(doc.Cases))
}
