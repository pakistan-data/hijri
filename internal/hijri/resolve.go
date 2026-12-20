package hijri

import (
	"errors"
	"fmt"
	"iter"
	"sort"
	"sync/atomic"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// MaxPredictionHops is how many predicted months past the last confirmed
// anchor the resolver will serve.
const MaxPredictionHops = 24

// Predictor predicts the start of the Hijri month following (month, start).
//
// Precondition: start is the first day of month. The returned date must be
// strictly after start, and (start, returned) must span exactly one Hijri
// month.
type Predictor interface {
	PredictNext(month overrides.HijriMonth, start date.Date) date.Date
}

// TabularPredictor uses the tabular (Kuwaiti) Hijri calendar lengths.
type TabularPredictor struct{}

func (TabularPredictor) PredictNext(month overrides.HijriMonth, start date.Date) date.Date {
	n := month.Next()
	length := HijriToJDN(n.Year, n.Month, 1) - HijriToJDN(month.Year, month.Month, 1)
	return start.AddDays(length)
}

// ErrOutOfRange is returned when a date falls outside the coverage range.
var ErrOutOfRange = errors.New("date outside coverage range")

// Result is a resolved Hijri date with confidence and provenance.
type Result struct {
	Hijri          overrides.HijriMonth
	HijriDay       int
	Confidence     overrides.Confidence
	PredictionHops int
	Before         overrides.Override
	After          *overrides.Override
}

// state is an immutable snapshot of the data, replaced as a whole.
type state struct {
	set     *overrides.Set
	entries []overrides.Override
	last    date.Date // last covered day, inclusive
}

// Resolver maps Gregorian civil dates to Hijri dates. It is safe for
// concurrent use, including Replace.
//
// Code that needs more than one read for one answer must take a single View
// and use it for all of them, so a concurrent Replace cannot mix two data sets.
type Resolver struct {
	st        atomic.Pointer[state]
	predictor Predictor
}

// NewResolver returns a Resolver. If predictor is nil, TabularPredictor is used.
func NewResolver(set *overrides.Set, predictor Predictor) *Resolver {
	if predictor == nil {
		predictor = TabularPredictor{}
	}
	r := &Resolver{predictor: predictor}
	r.Replace(set)
	return r
}

// Replace atomically swaps in a new data set.
func (r *Resolver) Replace(set *overrides.Set) {
	s := &state{set: set, entries: set.Entries()}
	if latest, ok := set.Latest(); ok {
		s.last = r.coverageEnd(latest)
	}
	r.st.Store(s)
}

// coverageEnd returns the last day of the MaxPredictionHops-th predicted month.
func (r *Resolver) coverageEnd(last overrides.Override) date.Date {
	m, s := last.Hijri, last.Start
	for i := 0; i <= MaxPredictionHops; i++ {
		s = r.predictor.PredictNext(m, s)
		m = m.Next()
	}
	return s.AddDays(-1)
}

// View returns an immutable snapshot of the current data. Every method on the
// returned View answers from that one snapshot, whatever Replace does later.
func (r *Resolver) View() *View {
	return &View{st: r.st.Load(), predictor: r.predictor}
}

// One-shot wrappers: each is a single read of the current data.

func (r *Resolver) Entries() []overrides.Override      { return r.View().Entries() }
func (r *Resolver) Latest() (overrides.Override, bool) { return r.View().Latest() }
func (r *Resolver) Raw() []byte                        { return r.View().Raw() }
func (r *Resolver) Summary() (Summary, bool)           { return r.View().Summary() }
func (r *Resolver) Coverage() (from, to date.Date, ok bool) {
	return r.View().Coverage()
}
func (r *Resolver) Lookup(year, month int) (overrides.Override, bool) {
	return r.View().Lookup(year, month)
}
func (r *Resolver) Resolve(d date.Date) (Result, error) { return r.View().Resolve(d) }
func (r *Resolver) Days(from, to date.Date) iter.Seq2[date.Date, Result] {
	return r.View().Days(from, to)
}
func (r *Resolver) StartOfMonth(hm overrides.HijriMonth) (date.Date, overrides.Confidence, int, error) {
	return r.View().StartOfMonth(hm)
}

// PredictNext exposes the predictor for callers beyond the prediction horizon.
func (r *Resolver) PredictNext(m overrides.HijriMonth, start date.Date) date.Date {
	return r.predictor.PredictNext(m, start)
}

// View is an immutable snapshot of a Resolver's data.
type View struct {
	st        *state
	predictor Predictor
}

// Entries returns the confirmed overrides in this snapshot.
func (v *View) Entries() []overrides.Override { return v.st.set.Entries() }

// Raw returns the JSON this snapshot was parsed from. Callers must not modify it.
func (v *View) Raw() []byte { return v.st.set.Raw() }

// Lookup returns the confirmed override for the given Hijri month, if any.
func (v *View) Lookup(year, month int) (overrides.Override, bool) {
	return v.st.set.Lookup(year, month)
}

// Latest returns the most recent confirmed override.
func (v *View) Latest() (overrides.Override, bool) { return v.st.set.Latest() }

// PredictNext exposes the predictor for callers beyond the prediction horizon.
func (v *View) PredictNext(m overrides.HijriMonth, start date.Date) date.Date {
	return v.predictor.PredictNext(m, start)
}

// Coverage returns the resolvable range [from, to], both inclusive.
func (v *View) Coverage() (from, to date.Date, ok bool) {
	if len(v.st.entries) == 0 {
		return date.Date{}, date.Date{}, false
	}
	return v.st.entries[0].Start, v.st.last, true
}

// Summary is a consistent view of one data snapshot.
type Summary struct {
	From, To date.Date
	Latest   overrides.Override
	Hash     string // "sha256:<hex>" of the JSON the snapshot was parsed from
}

// Summary returns the coverage range, latest confirmed override and data hash
// of this snapshot. Hash is always filled; ok is false when it has no anchors.
func (v *View) Summary() (sum Summary, ok bool) {
	sum.Hash = v.st.set.Hash()
	if len(v.st.entries) == 0 {
		return sum, false
	}
	sum.From, sum.To = v.st.entries[0].Start, v.st.last
	sum.Latest, _ = v.st.set.Latest()
	return sum, true
}

// Stable reports whether an answer about Hijri month hm can only change if
// history is rewritten: hm, hm+1 and hm+2 are all confirmed. The latest
// confirmed anchor is the only one refresh may still correct, and a month's
// length and day-30 status depend on its successor's start, so any answer that
// leans on the latest anchor is not stable.
func (v *View) Stable(hm overrides.HijriMonth) bool {
	n := hm.Next()
	for _, m := range []overrides.HijriMonth{hm, n, n.Next()} {
		if _, ok := v.Lookup(m.Year, m.Month); !ok {
			return false
		}
	}
	return true
}

// resolveCursor walks Hijri months forward from the anchor that precedes a
// date. Resolve builds one for a single date; Days keeps one across the range
// so it neither re-searches the anchors nor re-predicts a month for each day.
type resolveCursor struct {
	v             *View
	entries       []overrides.Override
	anchorBefore  overrides.Override
	anchorAfter   *overrides.Override
	cur           overrides.HijriMonth
	start         date.Date
	confirmed     bool
	hops          int
	nextIdx       int
	nextStart     date.Date
	nextConfirmed bool
}

// cursorAt returns a cursor positioned on the anchor that covers d.
func (v *View) cursorAt(d date.Date) (*resolveCursor, error) {
	st := v.st
	entries := st.entries
	if len(entries) == 0 {
		return nil, ErrOutOfRange
	}
	idx := sort.Search(len(entries), func(i int) bool { return d.Less(entries[i].Start) }) - 1
	if idx < 0 || st.last.Less(d) {
		return nil, ErrOutOfRange
	}

	c := &resolveCursor{
		v: v, entries: entries,
		anchorBefore: entries[idx],
		cur:          entries[idx].Hijri,
		start:        entries[idx].Start,
		confirmed:    true,
		nextIdx:      idx + 1,
	}
	if idx+1 < len(entries) {
		a := entries[idx+1] // copy, so callers cannot mutate shared state
		c.anchorAfter = &a
	}
	var err error
	c.nextStart, c.nextConfirmed, err = c.next()
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (c *resolveCursor) next() (date.Date, bool, error) {
	if c.nextIdx < len(c.entries) && c.entries[c.nextIdx].Hijri == c.cur.Next() {
		return c.entries[c.nextIdx].Start, true, nil
	}
	nextStart := c.v.predictor.PredictNext(c.cur, c.start)
	if !c.start.Less(nextStart) {
		return date.Date{}, false, fmt.Errorf("predictor returned %s for the month after %s starting %s; it must be later",
			nextStart, c.cur, c.start)
	}
	return nextStart, false, nil
}

func (c *resolveCursor) resolve(d date.Date) (Result, error) {
	for !d.Less(c.nextStart) {
		if c.nextConfirmed {
			c.anchorBefore = c.entries[c.nextIdx]
			c.cur = c.anchorBefore.Hijri
			c.start = c.anchorBefore.Start
			c.nextIdx++
			if c.nextIdx < len(c.entries) {
				a := c.entries[c.nextIdx]
				c.anchorAfter = &a
			} else {
				c.anchorAfter = nil
			}
			c.confirmed = true
			c.hops = 0
		} else {
			c.cur = c.cur.Next()
			c.start = c.nextStart
			c.confirmed = false
			c.hops++
		}
		nextStart, nextConfirmed, err := c.next()
		if err != nil {
			return Result{}, err
		}
		c.nextStart, c.nextConfirmed = nextStart, nextConfirmed
	}

	dayInMonth := d.ToJDN() - c.start.ToJDN() + 1
	var conf overrides.Confidence
	if c.confirmed {
		switch {
		case dayInMonth <= 29:
			conf = overrides.Confirmed
		case c.nextConfirmed:
			conf = overrides.Confirmed
		default:
			conf = overrides.Predicted
		}
	} else {
		conf = overrides.Predicted
	}

	return Result{
		Hijri:          c.cur,
		HijriDay:       dayInMonth,
		Confidence:     conf,
		PredictionHops: c.hops,
		Before:         c.anchorBefore,
		After:          c.anchorAfter,
	}, nil
}

// Resolve maps a Gregorian civil date to a Hijri date with confidence.
func (v *View) Resolve(d date.Date) (Result, error) {
	c, err := v.cursorAt(d)
	if err != nil {
		return Result{}, err
	}
	return c.resolve(d)
}

// Days yields each day in [from, to] inside coverage, in order. All days come
// from this one snapshot.
func (v *View) Days(from, to date.Date) iter.Seq2[date.Date, Result] {
	fromCov, toCov, ok := v.Coverage()
	if !ok {
		return func(yield func(date.Date, Result) bool) {}
	}
	if from.Less(fromCov) {
		from = fromCov
	}
	if toCov.Less(to) {
		to = toCov
	}
	if to.Less(from) {
		return func(yield func(date.Date, Result) bool) {}
	}

	return func(yield func(date.Date, Result) bool) {
		c, err := v.cursorAt(from)
		if err != nil {
			return
		}
		for d := from; !to.Less(d); d = d.AddDays(1) {
			res, err := c.resolve(d)
			if err != nil {
				return
			}
			if !yield(d, res) {
				return
			}
		}
	}
}

// StartOfMonth returns the civil start date of the given Hijri month, its
// start confidence, and the prediction hops from the nearest confirmed anchor.
func (v *View) StartOfMonth(hm overrides.HijriMonth) (date.Date, overrides.Confidence, int, error) {
	st := v.st
	entries := st.entries
	if len(entries) == 0 {
		return date.Date{}, 0, 0, ErrOutOfRange
	}

	if ov, ok := st.set.Lookup(hm.Year, hm.Month); ok {
		return ov.Start, overrides.Confirmed, 0, nil
	}

	if monthsBetween(entries[0].Hijri, hm) < 0 {
		return date.Date{}, 0, 0, ErrOutOfRange
	}

	var anchor *overrides.Override
	for i := range entries {
		if monthsBetween(entries[i].Hijri, hm) >= 0 {
			anchor = &entries[i]
		} else {
			break
		}
	}
	if anchor == nil {
		return date.Date{}, 0, 0, ErrOutOfRange
	}

	cur := anchor.Hijri
	start := anchor.Start
	hops := 0
	for cur != hm {
		if hops >= MaxPredictionHops {
			return date.Date{}, 0, 0, ErrOutOfRange
		}
		start = v.predictor.PredictNext(cur, start)
		cur = cur.Next()
		hops++
	}
	return start, overrides.Predicted, hops, nil
}

func monthsBetween(a, b overrides.HijriMonth) int {
	return (b.Year*12 + b.Month) - (a.Year*12 + a.Month)
}
