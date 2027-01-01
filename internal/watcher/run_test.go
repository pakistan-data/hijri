package watcher

import (
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
)

// A Google News item with a name-only publisher label must not inflate
// the degraded check; a domain-form label still counts.
func TestDistinctPublishersSkipsUnrecognisedGoogleNewsLabel(t *testing.T) {
	google := "https://news.google.com/rss/articles/x"
	if got := distinctPublishers([]Item{
		{Publisher: "Lahore Herald", Link: google},
		{Publisher: "humenglish.com", Link: "https://humenglish.com/1"},
	}); got != 1 {
		t.Errorf("distinctPublishers = %d, want 1", got)
	}
	if got := distinctPublishers([]Item{
		{Publisher: "someoutlet.example", Link: google},
		{Publisher: "humenglish.com", Link: "https://humenglish.com/1"},
	}); got != 2 {
		t.Errorf("distinctPublishers = %d, want 2", got)
	}
}

// A Google News label for a known outlet identifies that outlet, so the
// same story arriving via its direct feed counts once.
func TestDistinctPublishersKnownGoogleNewsLabels(t *testing.T) {
	google := "https://news.google.com/rss/articles/x"
	for _, pair := range [][2]string{
		{"HUM English", "humenglish.com"},
		{"Nawaiwaqt", "nawaiwaqt.com.pk"},
		{"GNN", "gnnhd.tv"},
		{"92 News HD", "92newshd.tv"},
		{"Urdu Point", "urdupoint.com"},
		{"The Current", "thecurrent.pk"},
	} {
		// The Google News item alone must count: without an alias it is
		// skipped as unrecognised, and the paired assertion below would
		// still pass on the direct-feed item alone.
		if got := distinctPublishers([]Item{{Publisher: pair[0], Link: google}}); got != 1 {
			t.Errorf("distinctPublishers(%q via Google News) = %d, want 1", pair[0], got)
		}
		if got := distinctPublishers([]Item{
			{Publisher: pair[0], Link: google},
			{Publisher: pair[1], Link: "https://" + pair[1] + "/1"},
		}); got != 1 {
			t.Errorf("distinctPublishers(%q + %s) = %d, want 1", pair[0], pair[1], got)
		}
	}
}

// lastOverdueDay must stay aligned with the overdue window and catch-up
// boundary: the watcher stays overdue through day 30 plus the three overdue
// days, then treats the month as missed.
func TestLastOverdueDayMatchesOverdueWindow(t *testing.T) {
	if want := day30Offset + overdueDays; lastOverdueDay != want || lastOverdueDay != 32 {
		t.Fatalf("lastOverdueDay = %d, want day30Offset (%d) + overdueDays (%d) = %d",
			lastOverdueDay, day30Offset, overdueDays, want)
	}
	set := testSet(t) // anchor starts 2026-11-12
	last, ok := set.Latest()
	if !ok {
		t.Fatal("test set has no anchor")
	}
	midnight := func(offset int) time.Time {
		d := last.Start.AddDays(offset)
		return time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, pktLoc)
	}
	if got, want := last.Start.AddDays(lastOverdueDay), (date.Date{Year: 2026, Month: 12, Day: 14}); got != want {
		t.Errorf("last overdue date = %s, want %s", got, want)
	}

	lastNoon := midnight(lastOverdueDay).Add(12 * time.Hour)
	if !isOverdue(set, lastNoon) {
		t.Errorf("isOverdue(%s) = false, want true on the last overdue day", lastNoon)
	}
	if isMissed(set, lastNoon) {
		t.Errorf("isMissed(%s) = true, want false on the last overdue day", lastNoon)
	}

	next := midnight(lastOverdueDay + 1)
	if isOverdue(set, next) {
		t.Errorf("isOverdue(%s) = true, want false once overdue ends", next)
	}
	if !isMissed(set, next) {
		t.Errorf("isMissed(%s) = false, want true after the last overdue day", next)
	}

	from, to := catchUpWindow(last.Start)
	if want := midnight(day29Offset).Add(17 * time.Hour); !from.Equal(want) {
		t.Errorf("catchUpWindow from = %s, want %s", from, want)
	}
	if !to.Equal(next) {
		t.Errorf("catchUpWindow to = %s, want %s", to, next)
	}
}
