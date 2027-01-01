package watcher

import "testing"

// Headlines that carry a past-form outcome word while the decision is still
// open. Each is a preview for the watched month (Shaban).
func TestPendingOutcomeHeadlinesArePreviews(t *testing.T) {
	re := monthRegexp(8)
	for _, title := range []string{
		"Shaban moon sighted in Pakistan or not: what we know",
		"After Shaban moon is sighted, Pakistan to mark Shab-e-Barat",
		"Until Shaban moon is sighted, Rajab continues",
		"As soon as Shaban moon is sighted, Ruet to announce Shab-e-Barat date",
		"Ruet committee gathers: Shaban starts Saturday when moon is sighted",
		"Shaban to begin on Saturday only when moon is sighted",
		"Shab-e-Barat date to be fixed once Shaban moon is sighted",
		"Ruet to set Shab-e-Barat date after Shaban moon sighting is announced",
		"Anyone who has spotted Shaban moon should contact Ruet committee",
		"Citizens who sighted Shaban moon can call Ruet committee numbers",
		"Ruet committee collects testimonies of people who observed Shaban moon",
		"Shaban moon must be sighted today for Saturday start: Ruet",
	} {
		it := Item{Title: title, Link: "https://www.dawn.com/news/1"}
		if _, _, _, reason := screen(it, re, 8); reason != reasonPreview {
			t.Errorf("screen(%q) reason = %q, want %q", title, reason, reasonPreview)
		}
	}
}

// A stated decision still counts when the same headline goes on to speak of
// a condition or of witnesses, and "is sighted" alone is not a condition.
func TestStatedOutcomeSurvivesPendingWording(t *testing.T) {
	re := monthRegexp(8)
	for _, title := range []string{
		"Shaban moon sighted, Ramadan date to be fixed when moon is sighted next month",
		"Shaban moon sighted; people who spotted it share photos",
		"Once again, Shaban moon is sighted in Pakistan",
		"After meeting, Ruet says Shaban moon is sighted",
		"When Ruet committee met in Karachi, Shaban moon was sighted",
		"Shaban moon sighted after meeting of Ruet committee",
	} {
		it := Item{Title: title, Link: "https://www.dawn.com/news/1"}
		_, text, _, reason := screen(it, re, 8)
		if reason != "" {
			t.Errorf("screen(%q) reason = %q, want it to pass", title, reason)
		}
		if got := itemDirection(title, text, re); got != dirSighted {
			t.Errorf("itemDirection(%q) = %s, want sighted", title, got)
		}
	}
}

// Wording that looks pending but reports a decision still counts:
// repetition ("once again"), a witness confirmation, "believe it or not"
// in its own clause, and holiday observance rather than a moon sighting.
func TestPendingOutcomeFalsePositivesStillCount(t *testing.T) {
	re := monthRegexp(8)
	for _, title := range []string{
		"Ruet: once again Shaban moon is sighted in Pakistan; first Shaban on January 9",
		"Once again Shaban moon is sighted in Pakistan",
		"Witnesses who sighted Shaban moon confirm first Shaban on January 9",
		"Shaban moon sighted; believe it or not, first Shaban on January 9",
		"Shaban moon sighted in Pakistan; Shab-e-Barat must be observed nationwide",
	} {
		it := Item{Title: title, Link: "https://www.dawn.com/news/1"}
		_, text, _, reason := screen(it, re, 8)
		if reason != "" {
			t.Errorf("screen(%q) reason = %q, want it to pass", title, reason)
		}
		if got := itemDirection(title, text, re); got != dirSighted {
			t.Errorf("itemDirection(%q) = %s, want sighted", title, got)
		}
	}
}

// The moon-must-be-seen rule in a summary or body is background, not a veto.
func TestMustBeSightedInSummaryDoesNotVeto(t *testing.T) {
	it := Item{
		Title:   "Shaban moon sighted in Pakistan",
		Link:    "https://www.dawn.com/news/1",
		Summary: "Under the rule, the moon must be sighted by reliable witnesses.",
	}
	if _, _, _, reason := screen(it, monthRegexp(8), 8); reason != "" {
		t.Errorf("reason = %q, want it to pass", reason)
	}
}
