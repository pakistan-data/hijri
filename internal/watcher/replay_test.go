package watcher

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
			var fresh []Item
			if len(cands) > 0 {
				// The first candidate is 29 days after the newest month's start.
				lastStart := cands[0].Date.AddDays(-29)
				fresh, _ = freshItems(run.Items, ref, lastStart)
				if run.CatchUp {
					from, to := catchUpWindow(lastStart)
					fresh, _ = itemsBetween(run.Items, from, to)
				}
			}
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
