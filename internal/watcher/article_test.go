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
