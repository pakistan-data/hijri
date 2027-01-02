package watcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// TestReplay re-runs extraction and agreement over recorded watcher runs. Each
// directory under testdata/replay holds a run.json and an expect.json with the
// status and date it should produce; see the README there for where they come
// from.
func TestReplay(t *testing.T) {
	dirs, err := filepath.Glob("testdata/replay/*")
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, dir := range dirs {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			continue
		}
		ran++
		t.Run(filepath.Base(dir), func(t *testing.T) {
			// Only the fields extraction needs; RunResult itself is write-only
			// JSON (overrides.Confidence has no UnmarshalJSON).
			var run struct {
				StartedAt    time.Time `json:"started_at"`
				Now          time.Time `json:"now"`
				Items        []Item    `json:"items"`
				Candidates   []string  `json:"candidates"`
				WatchedMonth string    `json:"watched_month"`
				CatchUp      bool      `json:"catch_up"`
			}
			readJSON(t, filepath.Join(dir, "run.json"), &run)
			var want struct {
				Status string `json:"status"`
				Date   string `json:"date"`
			}
			readJSON(t, filepath.Join(dir, "expect.json"), &want)

			// run.Candidates is [29-day candidate, 30-day candidate].
			cands := make([]Candidate, 0, len(run.Candidates))
			for i, s := range run.Candidates {
				d, err := date.Parse(s)
				if err != nil {
					t.Fatal(err)
				}
				cands = append(cands, Candidate{Date: d, Sighted: i == 0})
			}
			var y, m int
			if _, err := fmt.Sscanf(run.WatchedMonth, "%d-%d-01", &y, &m); err != nil {
				t.Fatalf("watched_month %q: %v", run.WatchedMonth, err)
			}

			ref := run.Now
			if ref.IsZero() { // older recordings have no "now"
				ref = run.StartedAt
			}
			fresh := replayFreshItems(run.Items, ref, cands, run.CatchUp)
			agr, conflict := ResolveAgreement(Extract(fresh, cands, overrides.HijriMonth{Year: y, Month: m}))

			gotStatus, gotDate := "no-announcement", ""
			switch {
			case agr != nil:
				gotStatus, gotDate = "proposed", agr.Date.String()
			case len(conflict) > 0:
				gotStatus = "conflict"
			}
			if gotStatus != want.Status || gotDate != want.Date {
				t.Errorf("got %s %q, want %s %q", gotStatus, gotDate, want.Status, want.Date)
			}
		})
	}
	if ran == 0 {
		t.Fatal("no recorded runs in testdata/replay")
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// replayFreshItems applies to a recording the freshness filter the live Run
// would have applied at ref: the due filter while the window is open, the
// whole announcement window (bounded by ref+maxFutureSkew, like a plain
// overdue run) once it is past the window's close, and the catch-up window's
// fixed bounds for a catch-up run. The replay has to agree with the live
// filter, or a recording of a late run replays as something its run never
// was.
func replayFreshItems(items []Item, ref time.Time, cands []Candidate, catchUp bool) []Item {
	if len(cands) == 0 {
		return nil
	}
	// The first candidate is 29 days after the newest month's start.
	lastStart := cands[0].Date.AddDays(-29)
	if catchUp {
		from, to := catchUpWindow(lastStart)
		kept, _ := itemsBetween(items, from, to)
		return kept
	}
	// A live run past the window's close (noon PKT on day 30) keeps the
	// announcement window bounded by now+maxFutureSkew instead of the
	// 72-hour floor, so day-29 reports still count while the month is
	// merely overdue. A missed run never reaches here — it records
	// catch_up and takes the fixed bounds above.
	windowClose := pktMidnight(lastStart.AddDays(day30Offset)).Add(windowEndHour * time.Hour)
	if !ref.Before(windowClose) {
		from, _ := catchUpWindow(lastStart)
		kept, _ := itemsBetween(items, from, ref.Add(maxFutureSkew))
		return kept
	}
	kept, _ := freshItems(items, ref, lastStart)
	return kept
}

// The replay filter tracks the live run's filter at every point of the
// watch: the due filter while the window is open (its 72-hour floor always
// precedes the window's open then), the announcement window once the window
// has closed but before the month is missed, and the catch-up window's
// fixed bounds afterwards.
func TestReplayFilterAgreesWithLiveRuns(t *testing.T) {
	// Geometry of the rebuilt Rajab fixture: the month starts 2026-12-11,
	// so the window opens 17:00 PKT on 2027-01-08 and closes noon PKT on
	// 2027-01-09; the month is missed from 2027-01-13 on.
	cands := []Candidate{
		{Date: date.Date{Year: 2027, Month: 1, Day: 9}, Sighted: true},
		{Date: date.Date{Year: 2027, Month: 1, Day: 10}},
	}
	at := func(y, mo, d, h int) time.Time {
		return time.Date(y, time.Month(mo), d, h, 0, 0, 0, pktLoc)
	}
	item := func(p time.Time) Item { return Item{Published: p} }
	before := item(at(2027, 1, 7, 20))    // before the window: never counts
	day29 := item(at(2027, 1, 8, 19))     // the window's opening evening
	day30 := item(at(2027, 1, 9, 11))     // the window's last morning
	afterEnd := item(at(2027, 1, 13, 12)) // past the catch-up window's fixed end
	items := []Item{before, day29, day30, afterEnd}
	keptAt := func(got []Item) []time.Time {
		out := make([]time.Time, len(got))
		for i, it := range got {
			out[i] = it.Published
		}
		return out
	}

	// Due (the window's last morning): the floor precedes the open, so
	// everything the window holds so far counts.
	got := replayFreshItems(items, at(2027, 1, 9, 11), cands, false)
	if want := []time.Time{day29.Published, day30.Published}; !slices.Equal(keptAt(got), want) {
		t.Errorf("due run: kept %v, want %v", keptAt(got), want)
	}

	// Late overdue (2027-01-12 18:00 PKT): the 72-hour floor is now past
	// the window's open, and would drop the day-29 report — but the live
	// run keeps the whole window, and so must the replay.
	got = replayFreshItems(items, at(2027, 1, 12, 18), cands, false)
	if want := []time.Time{day29.Published, day30.Published}; !slices.Equal(keptAt(got), want) {
		t.Errorf("late overdue: kept %v, want %v", keptAt(got), want)
	}

	// Missed: the catch-up window's fixed end (midnight PKT on day 33,
	// 2027-01-13) excludes what ref+maxFutureSkew would still keep, as
	// the live catch-up run does.
	got = replayFreshItems(items, at(2027, 1, 14, 10), cands, true)
	if want := []time.Time{day29.Published, day30.Published}; !slices.Equal(keptAt(got), want) {
		t.Errorf("catch-up: kept %v, want %v", keptAt(got), want)
	}
}
