package watcher

import (
	"fmt"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/overrides"
)

type Candidate struct {
	Date    date.Date `json:"date"`
	Sighted bool      `json:"sighted"` // true = 29-day month, false = 30-day month
}

func Candidates(set *overrides.Set) ([]Candidate, error) {
	last, ok := set.Latest()
	if !ok {
		return nil, fmt.Errorf("no confirmed anchors")
	}
	return []Candidate{
		{Date: last.Start.AddDays(29), Sighted: true},
		{Date: last.Start.AddDays(30), Sighted: false},
	}, nil
}
