package watcher

import (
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
