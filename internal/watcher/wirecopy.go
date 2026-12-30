package watcher

import (
	"strings"
	"unicode"
)

// WireCopy names two counted outlets whose articles read like one story;
// A and B are the outlet names (Agreement.Outlets), not ownership families.
type WireCopy struct {
	A          string  `json:"a"`
	B          string  `json:"b"`
	Similarity float64 `json:"similarity"`
}

const (
	// wireTitleThreshold is the word overlap (Jaccard) at which two headlines
	// are treated as one story. Independent outlets writing the same news
	// usually share well under this; a republished wire headline shares
	// nearly all of it.
	wireTitleThreshold = 0.75
	// wireSummaryThreshold is lower because summaries are longer and carry
	// more of each outlet's own wording.
	wireSummaryThreshold = 0.6
	// The shortest texts that are compared, in words. A very short headline
	// overlaps with anything by chance, so near-duplicates below these
	// minima are not evidence of one story.
	wireTitleMinWords   = 6
	wireSummaryMinWords = 20
	// Below those minima only a verbatim word-set duplicate counts: an
	// identical five-word APP headline carried by two outlets is one story,
	// and flagging costs only a draft for a person to check. A three-word
	// headline ("Rajab moon sighted") is still too generic to flag even
	// when identical.
	wireTitleExactMinWords   = 4
	wireSummaryExactMinWords = 8
)

// findWireCopies compares the counted sources pairwise; outlets[i] names the
// outlet behind sightings[i]. Ownership families catch outlets that share an
// owner; this catches one report carried by outlets that do not (APP copy on
// Business Recorder or The Nation, say). It is a heuristic, so it only flags:
// the proposal stays a draft until a person has checked, and nothing is
// dropped from the count.
func findWireCopies(outlets []string, sightings []Sighting) []WireCopy {
	var out []WireCopy
	for i := range sightings {
		for j := i + 1; j < len(sightings); j++ {
			if sim, ok := wireSimilarity(sightings[i], sightings[j]); ok {
				out = append(out, WireCopy{A: outlets[i], B: outlets[j], Similarity: sim})
			}
		}
	}
	return out
}

func wireSimilarity(a, b Sighting) (float64, bool) {
	best, flagged := 0.0, false
	check := func(x, y string, minWords, exactMin int, threshold float64) {
		wx, wy := words(x), words(y)
		if len(wx) < minWords || len(wy) < minWords {
			if len(wx) >= exactMin && len(wy) >= exactMin && jaccard(wx, wy) == 1.0 {
				best, flagged = 1.0, true
			}
			return
		}
		sim := jaccard(wx, wy)
		if sim > best {
			best = sim
		}
		if sim >= threshold {
			flagged = true
		}
	}
	check(stripPublisherSuffix(stripTags(a.Item.Title)), stripPublisherSuffix(stripTags(b.Item.Title)),
		wireTitleMinWords, wireTitleExactMinWords, wireTitleThreshold)
	// Google News summaries are clusters of other outlets' headlines, so two
	// of them on one story always overlap. Extract never reads them either.
	if !isGoogleLink(a.Item.Link) && !isGoogleLink(b.Item.Link) {
		check(stripTags(a.Item.Summary), stripTags(b.Item.Summary), wireSummaryMinWords, wireSummaryExactMinWords, wireSummaryThreshold)
	}
	return best, flagged
}

// words returns the set of lower-case words in s.
func words(s string) map[string]struct{} {
	set := make(map[string]struct{})
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		set[w] = struct{}{}
	}
	return set
}

func jaccard(a, b map[string]struct{}) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for w := range a {
		if _, ok := b[w]; ok {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}
