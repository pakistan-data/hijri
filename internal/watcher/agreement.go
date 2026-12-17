package watcher

import (
	"sort"
	"strings"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/overrides"
)

type Agreement struct {
	Date             date.Date            `json:"date"`
	Sources          []string             `json:"sources"`
	Publishers       []string             `json:"publishers"`
	NeedsSourceLinks bool                 `json:"needs_source_links"`
	Sightings        []Sighting           `json:"sightings"`
	Confidence       overrides.Confidence `json:"confidence"`
}

func isGoogleLink(link string) bool { return strings.Contains(link, "news.google.com") }

// ResolveAgreement returns (agreement, conflictDates).
// If multiple dates have >=2 publishers, it returns (nil, dates) requiring human intervention.
func ResolveAgreement(sightings []Sighting) (*Agreement, []date.Date) {
	byDate := make(map[date.Date]map[string]Sighting)
	for _, s := range sightings {
		pub := PublisherFamily(s.Item.Publisher)
		if isAggregator(pub) {
			continue
		}
		pubs, ok := byDate[s.Candidate]
		if !ok {
			pubs = make(map[string]Sighting)
			byDate[s.Candidate] = pubs
		}
		cur, exists := pubs[pub]
		if !exists || betterSighting(s, cur) {
			pubs[pub] = s
		}
	}

	var eligible []date.Date
	for d, pubs := range byDate {
		if len(pubs) >= 2 && statesDirection(pubs) {
			eligible = append(eligible, d)
		}
	}
	sort.Slice(eligible, func(i, j int) bool { return eligible[i].Less(eligible[j]) })

	if len(eligible) == 0 {
		return nil, nil
	}
	if len(eligible) > 1 {
		return nil, eligible
	}

	d := eligible[0]
	pubs := byDate[d]
	keys := make([]string, 0, len(pubs))
	for k := range pubs {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	agr := &Agreement{Date: d, Publishers: keys, Confidence: overrides.Confirmed}
	for _, k := range keys {
		s := pubs[k]
		agr.Sources = append(agr.Sources, s.Item.Link)
		agr.Sightings = append(agr.Sightings, s)
		if isGoogleLink(s.Item.Link) {
			agr.NeedsSourceLinks = true
		}
	}
	return agr, nil
}

func hasDirection(s Sighting) bool {
	return s.Direction == dirSighted.String() || s.Direction == dirNotSighted.String()
}

// betterSighting reports whether s should replace cur as a publisher's
// representative: a sighting that states a direction beats one that does
// not; among equals a direct link beats a Google News redirect.
func betterSighting(s, cur Sighting) bool {
	if hasDirection(s) != hasDirection(cur) {
		return hasDirection(s)
	}
	return isGoogleLink(cur.Item.Link) && !isGoogleLink(s.Item.Link)
}

func statesDirection(pubs map[string]Sighting) bool {
	for _, s := range pubs {
		if hasDirection(s) {
			return true
		}
	}
	return false
}
