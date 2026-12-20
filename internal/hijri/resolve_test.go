package hijri_test

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// The pinned window: 1447-01 = 2025-06-27 .. 1448-06 = 2026-11-12. Every
// literal date in this file is derived from it, so months merged at either
// end (new ones, or a backfill) never change what the tests mean.
// Keys are zero-padded, so string comparison works.
const (
	pinFirst = "1447-01-01"
	pinLast  = "1448-06-01"
)

// newResolver pins the real data to [pinFirst, pinLast].
func newResolver(t *testing.T) *hijri.Resolver {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data.OverridesJSON(), &doc); err != nil {
		t.Fatalf("unmarshal overrides: %v", err)
	}
	pinned := map[string]json.RawMessage{}
	for k, v := range doc {
		if k >= pinFirst && k <= pinLast {
			pinned[k] = v
		}
	}
	raw, err := json.Marshal(pinned)
	if err != nil {
		t.Fatal(err)
	}
	set, err := overrides.Parse(raw)
	if err != nil {
		t.Fatalf("parse overrides: %v", err)
	}
	return hijri.NewResolver(set, hijri.TabularPredictor{})
}

func TestResolve(t *testing.T) {
	r := newResolver(t)
	cases := []struct {
		name string
		greg date.Date
		hY   int
		hM   int
		hD   int
		conf overrides.Confidence
		hops int
	}{
		{
			name: "first anchor, day 1",
			greg: date.Date{Year: 2025, Month: 6, Day: 27},
			hY:   1447, hM: 1, hD: 1,
			conf: overrides.Confirmed, hops: 0,
		},
		{
			name: "mid-month confirmed",
			greg: date.Date{Year: 2026, Month: 11, Day: 21},
			hY:   1448, hM: 6, hD: 10,
			conf: overrides.Confirmed, hops: 0,
		},
		{
			name: "day 29 of last confirmed month",
			greg: date.Date{Year: 2026, Month: 12, Day: 10},
			hY:   1448, hM: 6, hD: 29,
			conf: overrides.Confirmed, hops: 0,
		},
		{
			name: "day 30 of a 30-day month whose successor is confirmed",
			greg: date.Date{Year: 2026, Month: 11, Day: 11},
			hY:   1448, hM: 5, hD: 30,
			conf: overrides.Confirmed, hops: 0,
		},
		{
			name: "first day of first predicted month",
			greg: date.Date{Year: 2026, Month: 12, Day: 11},
			hY:   1448, hM: 7, hD: 1,
			conf: overrides.Predicted, hops: 1,
		},
		{
			name: "day 5 of first predicted month",
			greg: date.Date{Year: 2026, Month: 12, Day: 15},
			hY:   1448, hM: 7, hD: 5,
			conf: overrides.Predicted, hops: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := r.Resolve(c.greg)
			if err != nil {
				t.Fatalf("Resolve(%s): %v", c.greg, err)
			}
			if res.Hijri.Year != c.hY || res.Hijri.Month != c.hM || res.HijriDay != c.hD {
				t.Errorf("got %d-%d-%d, want %d-%d-%d",
					res.Hijri.Year, res.Hijri.Month, res.HijriDay, c.hY, c.hM, c.hD)
			}
			if res.Confidence != c.conf {
				t.Errorf("Confidence = %v, want %v", res.Confidence, c.conf)
			}
			if res.PredictionHops != c.hops {
				t.Errorf("PredictionHops = %d, want %d", res.PredictionHops, c.hops)
			}
		})
	}
}

func TestResolveOutOfRange(t *testing.T) {
	r := newResolver(t)
	cases := []struct {
		name string
		greg date.Date
	}{
		{"before first anchor", date.Date{Year: 2025, Month: 6, Day: 26}},
		{"far before coverage", date.Date{Year: 2000, Month: 1, Day: 1}},
		{"beyond 24-month forward limit", date.Date{Year: 2030, Month: 1, Day: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := r.Resolve(c.greg)
			if !errors.Is(err, hijri.ErrOutOfRange) {
				t.Errorf("Resolve(%s) err = %v, want ErrOutOfRange", c.greg, err)
			}
		})
	}
}

func TestResolveCoverage(t *testing.T) {
	r := newResolver(t)
	from, to, ok := r.Coverage()
	if !ok {
		t.Fatal("Coverage ok=false")
	}
	if from != (date.Date{Year: 2025, Month: 6, Day: 27}) {
		t.Errorf("from = %s, want 2025-06-27", from)
	}
	if !from.Less(to) {
		t.Fatalf("to (%s) must be after from (%s)", to, from)
	}
	if _, err := r.Resolve(to); err != nil {
		t.Errorf("Resolve(to=%s): %v", to, err)
	}
	if _, err := r.Resolve(to.AddDays(1)); !errors.Is(err, hijri.ErrOutOfRange) {
		t.Errorf("Resolve(to+1) err = %v, want ErrOutOfRange", err)
	}
}

func TestDays(t *testing.T) {
	r := newResolver(t)
	from := date.Date{Year: 2026, Month: 11, Day: 10}
	to := date.Date{Year: 2026, Month: 11, Day: 14}

	type triple struct{ y, m, d int }
	var got []triple
	var days []date.Date
	for d, res := range r.Days(from, to) {
		days = append(days, d)
		got = append(got, triple{res.Hijri.Year, res.Hijri.Month, res.HijriDay})
	}
	if len(got) != 5 {
		t.Fatalf("got %d days, want 5", len(got))
	}
	want := []triple{
		{1448, 5, 29},
		{1448, 5, 30},
		{1448, 6, 1},
		{1448, 6, 2},
		{1448, 6, 3},
	}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("day %d (%s): got %d-%d-%d, want %d-%d-%d",
				i, days[i], got[i].y, got[i].m, got[i].d, w.y, w.m, w.d)
		}
	}
}

// Days must agree with Resolve for every day, including when it crosses
// confirmed anchors and predicted months in one pass.
func TestDaysMatchesResolve(t *testing.T) {
	r := newResolver(t)
	from := date.Date{Year: 2026, Month: 11, Day: 10} // before the 1448-06 anchor
	to := date.Date{Year: 2026, Month: 12, Day: 20}   // into the predicted 1448-07 month
	count := 0
	for d, got := range r.Days(from, to) {
		want, err := r.Resolve(d)
		if err != nil {
			t.Fatalf("Resolve(%s): %v", d, err)
		}
		if got.Hijri != want.Hijri || got.HijriDay != want.HijriDay ||
			got.Confidence != want.Confidence || got.PredictionHops != want.PredictionHops ||
			got.Before.Hijri != want.Before.Hijri || got.Before.Start != want.Before.Start ||
			(got.After == nil) != (want.After == nil) ||
			(got.After != nil && (got.After.Hijri != want.After.Hijri || got.After.Start != want.After.Start)) {
			t.Fatalf("Days[%s] = %+v, want Resolve %+v", d, got, want)
		}
		count++
	}
	if want := to.ToJDN() - from.ToJDN() + 1; count != want {
		t.Fatalf("yielded %d days, want %d", count, want)
	}
}

func TestDaysClampsToCoverage(t *testing.T) {
	r := newResolver(t)
	from := date.Date{Year: 2025, Month: 6, Day: 20}
	to := date.Date{Year: 2025, Month: 6, Day: 30}
	count := 0
	first := date.Date{}
	for d := range r.Days(from, to) {
		if count == 0 {
			first = d
		}
		count++
	}
	if count != 4 {
		t.Errorf("got %d days, want 4", count)
	}
	if first != (date.Date{Year: 2025, Month: 6, Day: 27}) {
		t.Errorf("first day = %s, want 2025-06-27", first)
	}
}

func TestDaysClampsBothEnds(t *testing.T) {
	r := newResolver(t)
	_, toCov, _ := r.Coverage()
	from := toCov.AddDays(-2)
	to := toCov.AddDays(5)
	count := 0
	for range r.Days(from, to) {
		count++
	}
	// 3 days: toCov-2, toCov-1, toCov.
	if count != 3 {
		t.Errorf("got %d days, want 3", count)
	}
}

func TestDaysEmptyWhenRangeOutsideCoverage(t *testing.T) {
	r := newResolver(t)
	from := date.Date{Year: 2000, Month: 1, Day: 1}
	to := date.Date{Year: 2000, Month: 1, Day: 31}
	for range r.Days(from, to) {
		t.Fatal("expected no days yielded")
	}
}

func TestStartOfMonth(t *testing.T) {
	r := newResolver(t) // pinned: last anchor 1448-06 = 2026-11-12
	cases := []struct {
		name string
		hm   overrides.HijriMonth
		want date.Date
		conf overrides.Confidence
		hops int
		err  error
	}{
		{"confirmed", overrides.HijriMonth{Year: 1448, Month: 6}, date.Date{Year: 2026, Month: 11, Day: 12}, overrides.Confirmed, 0, nil},
		{"first predicted", overrides.HijriMonth{Year: 1448, Month: 7}, date.Date{Year: 2026, Month: 12, Day: 11}, overrides.Predicted, 1, nil},
		{"before coverage", overrides.HijriMonth{Year: 1446, Month: 12}, date.Date{}, 0, 0, hijri.ErrOutOfRange},
		{"hop 24 is the limit", overrides.HijriMonth{Year: 1450, Month: 6}, date.Date{}, overrides.Predicted, 24, nil},
		{"hop 25 is out", overrides.HijriMonth{Year: 1450, Month: 7}, date.Date{}, 0, 0, hijri.ErrOutOfRange},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, conf, hops, err := r.StartOfMonth(c.hm)
			if !errors.Is(err, c.err) {
				t.Fatalf("err = %v, want %v", err, c.err)
			}
			if c.err != nil {
				return
			}
			if conf != c.conf || hops != c.hops || (!c.want.IsZero() && got != c.want) {
				t.Errorf("got %s %v hops=%d", got, conf, hops)
			}
		})
	}
}

func TestPredictNext(t *testing.T) {
	r := newResolver(t)
	if got := r.PredictNext(overrides.HijriMonth{Year: 1448, Month: 6}, date.Date{Year: 2026, Month: 11, Day: 12}); got != (date.Date{Year: 2026, Month: 12, Day: 11}) {
		t.Errorf("even month = %s, want 2026-12-11 (29 days)", got)
	}
	if got := r.PredictNext(overrides.HijriMonth{Year: 1448, Month: 7}, date.Date{Year: 2026, Month: 12, Day: 11}); got != (date.Date{Year: 2027, Month: 1, Day: 10}) {
		t.Errorf("odd month = %s, want 2027-01-10 (30 days)", got)
	}
}

func TestConcurrentReplaceAndResolve(t *testing.T) {
	small, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	big, err := overrides.Parse([]byte(`{
		"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]},
		"1448-06-01": {"date": "2026-11-12", "sources": ["https://b.example/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := hijri.NewResolver(small, nil)

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-done:
				return
			default:
			}
			if i%2 == 0 {
				r.Replace(big)
			} else {
				r.Replace(small)
			}
		}
	}()
	d := date.Date{Year: 2026, Month: 10, Day: 20}
	for i := 0; i < 2000; i++ {
		if _, err := r.Resolve(d); err != nil {
			t.Fatal(err)
		}
		_, _, _ = r.Coverage()
		_, _, _, _ = r.StartOfMonth(overrides.HijriMonth{Year: 1448, Month: 6})
	}
	close(done)
	wg.Wait()
}

const stableFixture = `{
  "1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://b.example/2"]},
  "1448-07-01": {"date": "2026-12-12", "sources": ["https://c.example/3"]},
  "1448-08-01": {"date": "2027-01-11", "sources": ["https://d.example/4"]}
}`

func TestStable(t *testing.T) {
	set, err := overrides.Parse([]byte(stableFixture))
	if err != nil {
		t.Fatal(err)
	}
	v := hijri.NewResolver(set, nil).View()
	for _, c := range []struct {
		month int
		want  bool
	}{{4, false}, {5, true}, {6, true}, {7, false}, {8, false}, {9, false}} {
		if got := v.Stable(overrides.HijriMonth{Year: 1448, Month: c.month}); got != c.want {
			t.Errorf("Stable(1448-%02d) = %v, want %v", c.month, got, c.want)
		}
	}
}

func TestViewIsSnapshot(t *testing.T) {
	small, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	big, err := overrides.Parse([]byte(`{
		"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]},
		"1448-06-01": {"date": "2026-11-12", "sources": ["https://b.example/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	r := hijri.NewResolver(small, nil)
	v := r.View()
	r.Replace(big)
	if l, _ := v.Latest(); l.Hijri.Month != 5 {
		t.Errorf("old view latest = %d, want 5", l.Hijri.Month)
	}
	if l, _ := r.Latest(); l.Hijri.Month != 6 {
		t.Errorf("resolver latest = %d, want 6", l.Hijri.Month)
	}
}
