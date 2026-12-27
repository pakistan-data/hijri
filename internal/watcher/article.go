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
	// The article's own container is preferred: cookie, navigation and
	// subscription paragraphs precede the lead on many pages and would use
	// up the paragraph budget before the announcement is reached.
	articleTagRe    = regexp.MustCompile(`(?is)<(/?)article\b[^>]*>`)
	mainContainerRe = regexp.MustCompile(`(?is)<main\b[^>]*>(.*?)</main>`)
	// chromeRe removes site furniture from the text that remains.
	chromeRe = regexp.MustCompile(`(?is)<nav\b[^>]*>.*?</nav>|<header\b[^>]*>.*?</header>|<footer\b[^>]*>.*?</footer>|<aside\b[^>]*>.*?</aside>`)
)

// extractArticleText pulls the lead text out of an article page: the first
// few paragraphs, tags stripped. Announcements state the committee's
// decision in the lead ("the Central Ruet-e-Hilal Committee announced the
// moon ... had been sighted"), which a headline often compresses to an
// ambiguous fragment, so this is the strongest evidence the watcher can
// get. Only visible content is read: script, style and comment text is
// removed, and navigation, header, footer and aside blocks are skipped.
//
// Many pages mark related-story cards as <article> too, often above the story,
// so the block with the most paragraph text is taken: each <article>, and
// whatever <main> holds outside them. Pages without paragraphs fall back to
// the stripped text of the container.
// The result is capped: extraction only needs the opening, and run.json
// must not carry whole articles.
func extractArticleText(body []byte) string {
	page := nonContentRe.ReplaceAllString(string(body), " ")
	articles, rest := splitArticles(page)

	blocks := articles
	main := mainContainerRe.FindStringSubmatch(rest)
	if main != nil {
		blocks = append(blocks, main[1])
	}
	var best []string
	for _, b := range blocks {
		if paras := paragraphs(b); runeTotal(paras) > runeTotal(best) {
			best = paras
		}
	}
	if len(best) == 0 {
		best = paragraphs(rest)
	}
	if len(best) > 0 {
		return truncateRunes(strings.Join(best[:min(len(best), maxParagraphs)], " "), maxBodyRunes)
	}

	switch {
	case len(articles) > 0:
		page = articles[0]
	case main != nil:
		page = main[1]
	}
	return truncateRunes(collapseSpace(stripTags(chromeRe.ReplaceAllString(page, " "))), maxFallbackRunes)
}

// splitArticles returns the content of each <article> element, without the
// elements nested in it, and the page with all of them removed.
func splitArticles(page string) (articles []string, rest string) {
	var outside strings.Builder
	var open []*strings.Builder // innermost last
	write := func(s string) {
		if len(open) > 0 {
			open[len(open)-1].WriteString(s)
			return
		}
		outside.WriteString(s)
	}
	last := 0
	for _, m := range articleTagRe.FindAllStringSubmatchIndex(page, -1) {
		write(page[last:m[0]])
		last = m[1]
		switch {
		case m[2] == m[3]: // no slash: an opening tag
			open = append(open, &strings.Builder{})
		case len(open) > 0:
			articles = append(articles, open[len(open)-1].String())
			open = open[:len(open)-1]
		}
	}
	write(page[last:])
	for _, b := range open { // never closed
		articles = append(articles, b.String())
	}
	return articles, outside.String()
}

// paragraphs returns the text of the non-empty paragraphs in a block.
func paragraphs(block string) []string {
	var out []string
	for _, m := range paragraphRe.FindAllStringSubmatch(chromeRe.ReplaceAllString(block, " "), -1) {
		if text := collapseSpace(stripTags(m[1])); text != "" {
			out = append(out, text)
		}
	}
	return out
}

func runeTotal(paras []string) int {
	n := 0
	for _, p := range paras {
		n += utf8.RuneCountInString(p)
	}
	return n
}

const (
	maxParagraphs    = 3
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
