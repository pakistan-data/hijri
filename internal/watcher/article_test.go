package watcher

import (
	"fmt"
	"strings"
	"testing"
)

func TestExtractArticleTextTakesLeadParagraphs(t *testing.T) {
	body := []byte(`<html><head><title>x</title></head><body>
		<div>Navigation</div>
		<p>The Central Ruet-e-Hilal Committee announced that the Rajab moon had been sighted.</p>
		<p>As a result, the first day of Rajab will fall on Friday, December 11.</p>
		<p>Third paragraph.</p>
		<p>Fourth paragraph must not be included.</p>
		</body></html>`)
	got := extractArticleText(body)
	if !strings.Contains(got, "Central Ruet-e-Hilal Committee") || !strings.Contains(got, "December 11") {
		t.Errorf("lead paragraphs missing: %q", got)
	}
	if strings.Contains(got, "Fourth paragraph") || strings.Contains(got, "Navigation") {
		t.Errorf("extraction should take three paragraphs only: %q", got)
	}
}

func TestExtractArticleTextFallsBackToStrippedText(t *testing.T) {
	got := extractArticleText([]byte(`<div>The moon was sighted in Pakistan and Rajab begins on Friday.</div>`))
	if !strings.Contains(got, "moon was sighted") {
		t.Errorf("fallback extraction = %q", got)
	}
}

func TestExtractArticleTextEmpty(t *testing.T) {
	if got := extractArticleText([]byte(`<html></html>`)); got != "" {
		t.Errorf("empty page = %q, want empty", got)
	}
}

// Script, style and comment text is not visible on the page; it must not
// reach the extraction, where a related-article headline embedded in a
// script ("moon not sighted") would contradict the announcement the article
// reports and flip its direction.
func TestExtractArticleTextIgnoresNonContent(t *testing.T) {
	body := []byte(`<html><body>
		<script>var related = "Rajab moon not sighted; first day December 12";</script>
		<style>.related::before { content: "moon not sighted"; }</style>
		<!-- draft note: moon not sighted -->
		<div>The committee announced that the moon had been sighted.</div>
		</body></html>`)
	got := extractArticleText(body)
	if !strings.Contains(got, "had been sighted") {
		t.Errorf("visible text missing: %q", got)
	}
	for _, bad := range []string{"not sighted", "December 12", "content:", "draft note"} {
		if strings.Contains(got, bad) {
			t.Errorf("non-content text %q leaked into %q", bad, got)
		}
	}
}

// Markup written inside a script string must not be picked up as a
// paragraph.
func TestExtractArticleTextParagraphInsideScript(t *testing.T) {
	body := []byte(`<html><body>
		<script>var html = "<p>Hidden paragraph about the moon</p>";</script>
		<p>The committee announced the moon sighted.</p>
		</body></html>`)
	got := extractArticleText(body)
	if strings.Contains(got, "Hidden paragraph") {
		t.Errorf("script paragraph leaked: %q", got)
	}
	if !strings.Contains(got, "announced the moon sighted") {
		t.Errorf("real lead missing: %q", got)
	}
}

// Cookie, navigation and subscription paragraphs precede the lead on many
// pages; the article container must carry the paragraph budget, not the
// chrome.
func TestExtractArticleTextPrefersArticleContainer(t *testing.T) {
	body := []byte(`<html><body>
		<p>We use cookies to improve this site.</p>
		<p>Subscribe to our newsletter for updates.</p>
		<p>Advertisement.</p>
		<article>
			<p>The Central Ruet-e-Hilal Committee announced the moon sighted.</p>
			<p>The first day of Rajab will fall on Friday, December 11.</p>
		</article>
		</body></html>`)
	got := extractArticleText(body)
	if !strings.Contains(got, "December 11") {
		t.Errorf("article lead missed behind chrome: %q", got)
	}
	if strings.Contains(got, "cookies") || strings.Contains(got, "newsletter") {
		t.Errorf("chrome paragraphs leaked: %q", got)
	}
}

// Pages without an article container still skip nav, header, footer and
// aside blocks.
func TestExtractArticleTextExcludesChrome(t *testing.T) {
	body := []byte(`<html><body>
		<nav><p>Menu: Home | News | Contact</p></nav>
		<p>The committee announced the moon sighted.</p>
		<footer><p>Copyright 2026. Privacy policy.</p></footer>
		</body></html>`)
	got := extractArticleText(body)
	if strings.Contains(got, "Menu:") || strings.Contains(got, "Privacy policy") {
		t.Errorf("chrome leaked: %q", got)
	}
	if !strings.Contains(got, "moon sighted") {
		t.Errorf("lead missing: %q", got)
	}
}

// Related-story cards are often <article> elements too, above or inside the
// story. Taking the first one would read a different story.
func TestExtractArticleTextSkipsRelatedCards(t *testing.T) {
	const card = `<article class="card"><p>Shaban moon not sighted.</p></article>`
	const lead = `<p>The Central Ruet-e-Hilal Committee announced that the Rajab moon had been sighted.</p>`
	const more = `<p>The first day of Rajab will fall on Friday, December 11.</p>`
	for name, page := range map[string]string{
		"card above the story":       card + `<article>` + lead + more + `</article>`,
		"card inside the story":      `<article>` + lead + card + more + `</article>`,
		"story not in an <article>":  `<main>` + card + `<div>` + lead + more + `</div></main>`,
		"card without a paragraph":   `<article><h3>Moon not sighted</h3></article><div>` + lead + more + `</div>`,
		"story left open, card shut": card + `<article>` + lead + more,
	} {
		got := extractArticleText([]byte(`<html><body>` + page + `</body></html>`))
		if !strings.Contains(got, "had been sighted") || !strings.Contains(got, "December 11") {
			t.Errorf("%s: story missing: %q", name, got)
		}
		if strings.Contains(got, "not sighted") {
			t.Errorf("%s: card text leaked: %q", name, got)
		}
	}
}

// An <article> nested in site furniture (aside, nav, ...) is furniture,
// not a candidate: chrome is removed before articles are split, so the
// longer contradictory card cannot win on paragraph length.
func TestExtractArticleTextIgnoresArticlesInsideChrome(t *testing.T) {
	for name, furniture := range map[string]string{
		"aside":  "<aside>%s</aside>",
		"nav":    "<nav>%s</nav>",
		"header": "<header>%s</header>",
		"footer": "<footer>%s</footer>",
	} {
		page := `<article><p>Rajab moon sighted.</p></article>` +
			fmt.Sprintf(furniture, `<article><p>The committee confirms that the Rajab moon was not sighted in Pakistan.</p></article>`)
		got := extractArticleText([]byte(`<html><body>` + page + `</body></html>`))
		if !strings.Contains(got, "Rajab moon sighted.") || strings.Contains(got, "not sighted") {
			t.Errorf("%s: announcement replaced by chrome card: %q", name, got)
		}
	}
}

// Paragraph length alone does not distinguish a short announcement from
// a longer related card that follows it: with equal paragraph counts
// the first block wins, while a story below a short teaser card wins
// on more paragraphs.
func TestExtractArticleTextKeepsAnnouncementBeforeLongerCard(t *testing.T) {
	announcement := `<article><p>The Central Ruet-e-Hilal Committee announced that the Rajab moon had been sighted.</p></article>`
	longerCard := `<article><p>The committee confirms that the Shaban moon was not sighted in Pakistan and the first day of Shaban will fall on the 30th day of Rajab this year.</p></article>`
	got := extractArticleText([]byte(`<html><body>` + announcement + longerCard + `</body></html>`))
	if !strings.Contains(got, "had been sighted") || strings.Contains(got, "not sighted") {
		t.Errorf("announcement replaced by following card: %q", got)
	}

	card := `<article><p>Shaban moon not sighted.</p></article>`
	story := `<article><p>The Central Ruet-e-Hilal Committee announced that the Rajab moon had been sighted.</p>` +
		`<p>The first day of Rajab will fall on Friday, December 11.</p></article>`
	got = extractArticleText([]byte(`<html><body>` + card + story + `</body></html>`))
	if !strings.Contains(got, "had been sighted") || !strings.Contains(got, "December 11") || strings.Contains(got, "not sighted") {
		t.Errorf("story below a short card missed: %q", got)
	}
}

// Length alone never displaces a first block that states a sentence,
// however much longer the following card runs: the card can state the
// opposite outcome for the same month.
func TestExtractArticleTextKeepsFirstAnnouncementBeforeContradictoryCard(t *testing.T) {
	announcement := `<article><p>Rajab moon sighted.</p></article>`
	for name, card := range map[string]string{
		"card at least twice as long": `<article><p>The Rajab moon was not sighted in Pakistan, according to the committee.</p></article>`,
		"card several times as long":  `<article><p>The Rajab moon was not sighted in Pakistan, according to the committee, and the first day of Ramadan will fall on the 30th of Shaban this year.</p></article>`,
	} {
		got := extractArticleText([]byte(`<html><body>` + announcement + card + `</body></html>`))
		if !strings.Contains(got, "Rajab moon sighted.") || strings.Contains(got, "not sighted") {
			t.Errorf("%s: announcement replaced by following card: %q", name, got)
		}
	}
}

// A paragraphless <main> stays in scope: the stripped-text fallback
// reads <main>, not a page-wide paragraph that precedes it.
func TestExtractArticleTextParagraphlessMainStaysScoped(t *testing.T) {
	got := extractArticleText([]byte(`<html><body><p>Subscribe for updates.</p><main><div>Rajab moon sighted.</div></main></body></html>`))
	if !strings.Contains(got, "Rajab moon sighted.") {
		t.Errorf("paragraphless main missed: %q", got)
	}
	if strings.Contains(got, "Subscribe") {
		t.Errorf("page-wide paragraph leaked ahead of main: %q", got)
	}
}

// The paragraphless fallback takes the first <article> in opening-tag
// order (the outer one), not the innermost nested article.
func TestExtractArticleTextParagraphlessNestedArticleUsesOuter(t *testing.T) {
	got := extractArticleText([]byte(`<html><body><article><div>Rajab moon sighted.</div><article><h3>Related news</h3></article></article></body></html>`))
	if !strings.Contains(got, "Rajab moon sighted.") {
		t.Errorf("outer paragraphless article missed: %q", got)
	}
	if strings.Contains(got, "Related news") {
		t.Errorf("inner article selected instead of outer: %q", got)
	}
}

// A nested aside must not leave the outer aside's article behind: a
// lazy match stops at the inner </aside>, so removal has to track
// depth. The inner aside may also sit inside the card article itself.
func TestExtractArticleTextIgnoresNestedChrome(t *testing.T) {
	card := `<article><p>Shaban moon not sighted in Pakistan, first day of Shaban on the 30th of Rajab.</p></article>`
	announcement := `<article><p>Rajab moon sighted.</p></article>`
	for name, page := range map[string]string{
		"nested aside around the card": `<aside><aside>x</aside>` + card + `</aside>` + announcement,
		"inner aside inside the card":  `<aside><article><aside>ad</aside><p>Shaban moon not sighted in Pakistan, first day of Shaban on the 30th of Rajab.</p></article></aside>` + announcement,
	} {
		got := extractArticleText([]byte(`<html><body>` + page + `</body></html>`))
		if !strings.Contains(got, "Rajab moon sighted.") || strings.Contains(got, "not sighted") {
			t.Errorf("%s: announcement replaced by chrome card: %q", name, got)
		}
	}
}

// The paragraphless fallback skips articles whose stripped text is
// empty: an outer <article> holding only a nested article has no text
// of its own, and the announcement lives in the inner one.
func TestExtractArticleTextParagraphlessEmptyOuterArticle(t *testing.T) {
	got := extractArticleText([]byte(`<html><body><article><article><div>Rajab moon sighted.</div></article></article></body></html>`))
	if !strings.Contains(got, "Rajab moon sighted.") {
		t.Errorf("inner paragraphless article missed behind empty outer: %q", got)
	}
}

// A block of short fragments ("By APP", "Islamabad") carries no
// outcome to lose: a later block at least twice as long displaces it
// even with fewer paragraphs than the fragment block.
func TestExtractArticleTextLongerCandidateWithFewerParagraphs(t *testing.T) {
	for _, byline := range []string{"By APP", "By Staff Reporter"} {
		got := extractArticleText([]byte(`<html><body><article><p>` + byline + `</p><p>Islamabad</p>` +
			`<article><p>The Central Ruet-e-Hilal Committee announced that the Rajab moon had been sighted.</p></article></article></body></html>`))
		if !strings.Contains(got, "had been sighted") {
			t.Errorf("announcement missed behind %q outer paragraphs: %q", byline, got)
		}
	}
}

// A sentence starting with "By" is not a byline: length alone must
// not displace it, even when the later block is at least twice as
// long.
func TestExtractArticleTextBySentenceIsNotByline(t *testing.T) {
	first := `<article><p>By the committee, the Rajab moon was not sighted in Pakistan.</p></article>`
	second := `<article><p>The Central Ruet-e-Hilal Committee announced that the Rajab moon had been sighted and the first day of Rajab will fall on Friday, December 11.</p></article>`
	got := extractArticleText([]byte(`<html><body>` + first + second + `</body></html>`))
	if !strings.Contains(got, "not sighted") || strings.Contains(got, "had been sighted") {
		t.Errorf("first block replaced by longer later block: %q", got)
	}
}
