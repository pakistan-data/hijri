package watcher

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	paragraphRe = regexp.MustCompile(`(?is)<p\b[^>]*>(.*?)</p>`)
	// nonContentRe removes script and style blocks and HTML comments, tags
	// and all: their text is not visible on the page, but it survives plain
	// tag-stripping, and a related-article headline embedded in a script
	// ("moon not sighted") would contradict the announcement the article
	// reports. It also keeps the paragraph search from matching markup
	// written inside a script string.
	nonContentRe = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>|<!--.*?-->`)
	// containerRe prefers the article's own container: cookie, navigation
	// and subscription paragraphs precede the lead on many pages and would
	// use up the paragraph budget before the announcement is reached.
	articleContainerRe = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article>`)
	mainContainerRe    = regexp.MustCompile(`(?is)<main\b[^>]*>(.*?)</main>`)
	// chromeRe removes site furniture from the text that remains.
	chromeRe = regexp.MustCompile(`(?is)<nav\b[^>]*>.*?</nav>|<header\b[^>]*>.*?</header>|<footer\b[^>]*>.*?</footer>|<aside\b[^>]*>.*?</aside>`)
)

// extractArticleText pulls the lead text out of an article page: the first
// few paragraphs, tags stripped. Announcements state the committee's
// decision in the lead ("the Central Ruet-e-Hilal Committee announced the
// moon ... had been sighted"), which a headline often compresses to an
// ambiguous fragment, so this is the strongest evidence the watcher can
// get. Only visible content is read: script, style and comment text is
// removed, an <article> or <main> container is preferred when present, and
// navigation, header, footer and aside blocks are skipped. Pages without
// paragraphs fall back to the stripped page text.
// The result is capped: extraction only needs the opening, and run.json
// must not carry whole articles.
func extractArticleText(body []byte) string {
	page := nonContentRe.ReplaceAllString(string(body), " ")
	if m := articleContainerRe.FindStringSubmatch(page); m != nil {
		page = m[1]
	} else if m := mainContainerRe.FindStringSubmatch(page); m != nil {
		page = m[1]
	}
	page = chromeRe.ReplaceAllString(page, " ")
	var paras []string
	for _, m := range paragraphRe.FindAllSubmatch([]byte(page), -1) {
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
	return truncateRunes(collapseSpace(stripTags(page)), maxFallbackRunes)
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
