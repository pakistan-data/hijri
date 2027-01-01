package watcher

import (
	"sort"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/httpsurl"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// Agreement is the date that independent sources agree on.
type Agreement struct {
	Date    date.Date `json:"date"`
	Sources []string  `json:"sources"`
	// Families are the ownership groups that were counted, one per source
	// (for example "state-media" or "jang"). It is the number of these, not
	// of outlets, that the two-source rule applies to.
	Families []string `json:"families"`
	// Outlets are the outlets behind the chosen sources, in the same order
	// as Families.
	Outlets          []string `json:"outlets"`
	NeedsSourceLinks bool     `json:"needs_source_links"`
	// HeadlineOnly reports that every counted sighting is a direction-only
	// match, or a relative-date match not taken from an article body: the
	// date is inferred from the outcome or the publish date, not stated. It
	// is a diagnostic the PR body lists for the reviewer; every proposal
	// opens as a draft regardless, like Google News links and wire-copy
	// suspects.
	HeadlineOnly bool `json:"headline_only"`
	// WireCopySuspects lists pairs of counted sources whose articles read
	// like one story. Such a pair may be one wire report carried twice, which
	// the family rules cannot see, so a person has to check it.
	WireCopySuspects []WireCopy           `json:"wire_copy_suspects,omitempty"`
	Sightings        []Sighting           `json:"sightings"`
	Confidence       overrides.Confidence `json:"confidence"`
}

// minDirections is how many counted sources must each state a direction
// (sighted or not sighted). Only direction-stating sightings are counted at
// all, so every counted source states one; a source that only names the date
// is not counted and never appears among the proposal's sources.
const minDirections = 2

// ResolveAgreement returns (agreement, conflictDates).
// A date is eligible when at least two ownership families state a direction
// for it and the stated directions agree. If more than one date is eligible
// it returns (nil, dates), which needs a person.
func ResolveAgreement(sightings []Sighting) (*Agreement, []date.Date) {
	byDate := make(map[date.Date]map[string]Sighting)
	for _, s := range sightings {
		pub := PublisherFamily(s.Item.Publisher)
		if isAggregator(pub) {
			continue
		}
		// Only sightings that state a direction are counted. A source that
		// only names the date ("Rajab moon expected on December 11") may be
		// a forecast, and the data should cite sources that state the
		// outcome; such a sighting stays in run.json for review but never
		// joins the proposal.
		if !hasDirection(s) {
			continue
		}
		// A source link that cannot be added to overrides.json must not count
		// toward agreement: the proposal could never be merged.
		if httpsurl.Validate(s.Item.Link) != nil {
			continue
		}
		// A Google News label that does not canonicalise to a domain ("Lahore
		// Herald") identifies no outlet, so it must not count as a source
		// independent of the direct feed carrying the same story.
		if unrecognisedGooglePublisher(s.Item.Publisher, s.Item.Link) {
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
		if len(pubs) >= 2 && directionsAgree(pubs) {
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

	agr := &Agreement{Date: d, Families: keys, Confidence: overrides.Confirmed}
	agr.HeadlineOnly = true
	for _, k := range keys {
		s := pubs[k]
		agr.Sources = append(agr.Sources, s.Item.Link)
		agr.Outlets = append(agr.Outlets, outletName(s))
		agr.Sightings = append(agr.Sightings, s)
		if isGoogleLink(s.Item.Link) {
			agr.NeedsSourceLinks = true
		}
		if strongEvidence(s) {
			agr.HeadlineOnly = false
		}
	}
	agr.WireCopySuspects = findWireCopies(agr.Outlets, agr.Sightings)
	return agr, nil
}

func hasDirection(s Sighting) bool {
	return s.Direction == dirSighted.String() || s.Direction == dirNotSighted.String()
}

// evidenceRank orders sightings by how directly they state the date:
// article body, explicit date, relative date, direction alone.
func evidenceRank(s Sighting) int {
	switch s.Evidence {
	case "body":
		return 3
	case "explicit-date":
		return 2
	case "relative-date":
		return 1
	case "direction-only":
		return 0
	}
	switch s.Rule {
	case "explicit-date":
		return 2
	case "relative-date":
		return 1
	case "direction-only":
		return 0
	}
	return -1
}

// strongEvidence reports whether a sighting states the date directly or
// comes from a fetched article, as opposed to inferring it.
func strongEvidence(s Sighting) bool { return evidenceRank(s) >= 2 }

// betterSighting reports whether s should replace cur as a publisher's
// representative. Only direction-stating sightings are counted, so this
// decides between those: stronger evidence wins, and a direct link
// beats a Google News redirect at equal strength.
func betterSighting(s, cur Sighting) bool {
	if evidenceRank(s) != evidenceRank(cur) {
		return evidenceRank(s) > evidenceRank(cur)
	}
	return isGoogleLink(cur.Item.Link) && !isGoogleLink(s.Item.Link)
}

// outletName is the canonical outlet behind a sighting, falling back to the
// publisher as written when it has no canonical form.
func outletName(s Sighting) string {
	if c := CanonicalPublisher(s.Item.Publisher); c != "" {
		return c
	}
	return s.Item.Publisher
}

// directionsAgree reports whether at least minDirections of the sources state
// a direction and all the stated directions are the same. Two sources that
// disagree on sighted versus not sighted never agree, whatever date they name.
func directionsAgree(pubs map[string]Sighting) bool {
	stated := make(map[string]bool)
	n := 0
	for _, s := range pubs {
		if hasDirection(s) {
			stated[s.Direction] = true
			n++
		}
	}
	return n >= minDirections && len(stated) == 1
}
