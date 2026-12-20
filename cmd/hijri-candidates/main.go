// Command hijri-candidates prints the plausible dates for the month before and after
// the current override range, so they can be researched and added one at a time.
package main

import (
	"fmt"
	"log"

	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/overrides"
)

func main() {
	s, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		log.Fatalf("parse overrides: %v", err)
	}

	first, ok := s.First()
	if !ok {
		log.Fatal("overrides contain no entries")
	}
	last, ok := s.Latest()
	if !ok {
		log.Fatal("overrides contain no entries")
	}

	fmt.Printf("coverage: %d entries, %s (%s) → %s (%s)\n\n",
		s.Len(), first.Hijri, first.Start, last.Hijri, last.Start)

	next := last.Hijri.Next()
	fmt.Printf("candidates for %s (after %s):\n", next, last.Hijri)
	fmt.Printf("  research news from %s evening\n", last.Start.AddDays(28))
	for _, delta := range []int{29, 30} {
		fmt.Printf("  %s = %s  (if %s is %d days)\n",
			next, last.Start.AddDays(delta), last.Hijri, delta)
	}
	fmt.Println()

	prev := first.Hijri.Prev()
	fmt.Printf("candidates for %s (before %s):\n", prev, first.Hijri)
	for _, delta := range []int{29, 30} {
		fmt.Printf("  %s = %s  (if %s is %d days)\n",
			prev, first.Start.AddDays(-delta), prev, delta)
	}
}
