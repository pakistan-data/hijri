package watcher

import (
	"regexp"
	"strings"
	"unicode"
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
	// chromeTagRe matches the opening and closing tags of site furniture.
	chromeTagRe = regexp.MustCompile(`(?is)<(/?)(nav|header|footer|aside)\b[^>]*>`)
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
// so a later block displaces an earlier one only when it has more paragraphs
// (a story below a teaser card), or the earlier block is nothing but short
// byline and dateline fragments and the later one is at least twice as long.
// Length alone never displaces a block that states a sentence: a related
// card below the announcement can be far longer than the announcement and
// still state the opposite outcome. Each <article>, and whatever <main>
// holds outside them, is a candidate. Site furniture is removed before
// splitting, so an <article> nested in a nav, header, footer or aside
// cannot become a candidate. Pages without paragraphs fall back to the
// stripped text of the container.
// The result is capped: extraction only needs the opening, and run.json
// must not carry whole articles.
func extractArticleText(body []byte) string {
	page := nonContentRe.ReplaceAllString(string(body), " ")
	page = removeChrome(page)
	articles, rest := splitArticles(page)

	blocks := articles
	main := mainContainerRe.FindStringSubmatch(rest)
	if main != nil {
		blocks = append(blocks, main[1])
	}
	var best []string
	bestRunes := 0
	for _, b := range blocks {
		paras := paragraphs(b)
		if n := runeTotal(paras); displaces(paras, n, best, bestRunes) {
			best, bestRunes = paras, n
		}
	}
	// With a <main> present, a paragraphless page falls through to the
	// stripped <main> below rather than a page-wide paragraph.
	if len(best) == 0 && main == nil {
		best = paragraphs(rest)
	}
	if len(best) > 0 {
		return truncateRunes(strings.Join(best[:min(len(best), maxParagraphs)], " "), maxBodyRunes)
	}

	// Paragraphless fallback: the first article in opening-tag order
	// with text of its own, then <main>, then the whole page. An outer
	// article holding only a nested article is empty and must not
	// shadow the inner one.
	block := ""
	for _, a := range articles {
		if collapseSpace(stripTags(a)) != "" {
			block = a
			break
		}
	}
	if block == "" && main != nil {
		block = main[1]
	}
	if block == "" {
		block = page
	}
	return truncateRunes(collapseSpace(stripTags(block)), maxFallbackRunes)
}

// removeChrome drops nav, header, footer and aside blocks, tracking
// nesting depth: a lazy match would stop at the first closing tag and
// leave the rest of a nested block (an <article> card inside an
// <aside> wrapping another <aside>) behind.
func removeChrome(page string) string {
	var out strings.Builder
	var stack []string
	last := 0
	for _, m := range chromeTagRe.FindAllStringSubmatchIndex(page, -1) {
		if len(stack) == 0 {
			out.WriteString(page[last:m[0]])
		}
		last = m[1]
		tag := strings.ToLower(page[m[4]:m[5]])
		if m[2] == m[3] { // opening tag
			if !strings.HasSuffix(page[m[0]:m[1]], "/>") {
				stack = append(stack, tag)
			}
		} else if len(stack) > 0 && stack[len(stack)-1] == tag {
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) == 0 {
		out.WriteString(page[last:])
	}
	return out.String()
}

// splitArticles returns the content of each <article> element, in
// opening-tag order, without the elements nested in it, and the page
// with all of them removed. Opening order puts an outer article ahead
// of one nested in it, which the paragraphless fallback relies on.
func splitArticles(page string) (articles []string, rest string) {
	var outside strings.Builder
	var open []*strings.Builder  // innermost last
	var order []*strings.Builder // opening-tag order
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
			b := &strings.Builder{}
			open = append(open, b)
			order = append(order, b)
		case len(open) > 0:
			open = open[:len(open)-1]
		}
	}
	write(page[last:])
	for _, b := range order {
		articles = append(articles, b.String())
	}
	return articles, outside.String()
}

// displaces reports whether a later block clearly outweighs the block
// chosen so far: more paragraphs, or at least twice as much paragraph
// text when the block chosen so far is nothing but short fragments
// (the rune counts are computed once by the caller and cached for the
// selected block). Length alone never displaces a block stating a
// sentence: a related card below the announcement can be far longer
// than the announcement and state the opposite outcome, while a story
// below a short teaser card, or below a byline-only block, does
// displace it.
func displaces(candidate []string, candidateRunes int, best []string, bestRunes int) bool {
	if len(candidate) == 0 {
		return false
	}
	if len(best) == 0 || len(candidate) > len(best) {
		return true
	}
	return candidateRunes >= 2*bestRunes && fragmentOnly(best)
}

// fragmentOnly reports whether every paragraph is a short fragment —
// a byline ("By APP", "By Staff Reporter") or dateline ("Islamabad")
// — rather than a sentence. A fragment-only block carries no outcome
// to lose, so a later block at least twice as long may replace it.
func fragmentOnly(paras []string) bool {
	if len(paras) == 0 {
		return false
	}
	for _, p := range paras {
		if utf8.RuneCountInString(p) > fragmentRunes && !isByline(p) {
			return false
		}
	}
	return true
}

// isByline reports whether a paragraph is a byline ("By Staff
// Reporter") rather than a sentence starting with "By". Bylines name
// only a person or outlet, so every word after "By" starts with a
// capital, the paragraph is short and it ends without sentence
// punctuation; a sentence stating an outcome fails at least one of
// those. The byline check is separate from fragmentRunes: raising
// the shared limit to cover a longer byline would also cover a short
// announcement sentence ("Rajab moon sighted.") and let a later card
// displace it again.
func isByline(p string) bool {
	if utf8.RuneCountInString(p) > bylineRunes {
		return false
	}
	fields := strings.Fields(p)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "by") {
		return false
	}
	if r := []rune(p); r[len(r)-1] == '.' || r[len(r)-1] == '!' || r[len(r)-1] == '?' {
		return false
	}
	for _, f := range fields[1:] {
		if !unicode.IsUpper([]rune(f)[0]) {
			return false
		}
	}
	return true
}

// paragraphs returns the text of the non-empty paragraphs in a block.
// The block comes from extractArticleText after removeChrome, so site
// furniture is already gone.
func paragraphs(block string) []string {
	var out []string
	for _, m := range paragraphRe.FindAllStringSubmatch(block, -1) {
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
	// fragmentRunes bounds a dateline paragraph. A sentence naming
	// an outcome ("Rajab moon sighted.") is longer; a byline is
	// recognised separately by isByline.
	fragmentRunes = 15
	// bylineRunes bounds a byline paragraph ("By Staff Reporter").
	// A sentence starting with "By" that states an outcome is
	// longer, or ends with sentence punctuation.
	bylineRunes = 30
)

func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	r := []rune(s)
	return string(r[:limit])
}
