package watcher

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var paragraphRe = regexp.MustCompile(`(?is)<p\b[^>]*>(.*?)</p>`)

// extractArticleText pulls the lead text out of an article page: the first
// few paragraphs, tags stripped. Announcements state the committee's
// decision in the lead ("the Central Ruet-e-Hilal Committee announced the
// moon ... had been sighted"), which a headline often compresses to an
// ambiguous fragment, so this is the strongest evidence the watcher can
// get. Pages without paragraphs fall back to the stripped page text.
// The result is capped: extraction only needs the opening, and run.json
// must not carry whole articles.
func extractArticleText(body []byte) string {
	var paras []string
	for _, m := range paragraphRe.FindAllSubmatch(body, -1) {
		if text := collapseSpace(stripTags(string(m[1]))); text != "" {
			paras = append(paras, text)
		}
		if len(paras) == 3 {
			break
		}
	}
	if len(paras) > 0 {
		return truncateRunes(strings.Join(paras, " "), maxBodyRunes)
	}
	return truncateRunes(collapseSpace(stripTags(string(body))), maxFallbackRunes)
}

const (
	maxBodyRunes     = 1500
	maxFallbackRunes = 800
)

func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)
	return string(r[:limit])
}
