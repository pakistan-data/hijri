package watcher

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
)

// urduWeekdays is indexed by time.Weekday (Sunday first).
var urduWeekdays = [7]string{"اتوار", "پیر", "منگل", "بدھ", "جمعرات", "جمعہ", "ہفتہ"}

func weekdayLabel(d date.Date) string {
	wd := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC).Weekday()
	return fmt.Sprintf("%s / %s", wd, urduWeekdays[wd])
}

var mdLinkText = strings.NewReplacer("[", "(", "]", ")", "\n", " ")

// inline renders feed-controlled text (publisher, headline, matched text,
// link) as one single-line code span, so a crafted feed cannot add links,
// @mentions, headings or other markdown to the PR description.
func inline(s string) string {
	s = strings.NewReplacer("`", "", "\r", " ", "\n", " ").Replace(s)
	return "`" + strings.TrimSpace(s) + "`"
}

// linkTo returns a clickable autolink for an http(s) URL. Anything else, or a
// URL with characters that could break out of the autolink, becomes a code span:
// a feed's <link> is free text, and "<word>" would otherwise be read as HTML.
func linkTo(u string) string {
	web := strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
	if !web || strings.ContainsAny(u, " \t\r\n<>`") {
		return inline(u)
	}
	// url.Parse rejects malformed hosts (a missing "]" and the like) and
	// ASCII control characters, which CommonMark excludes from autolink
	// URIs: such a value would not render as an autolink, and anything
	// inside it could then parse as live markdown. An empty host is no URL
	// either. Anything unparseable falls back to the code span.
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		return inline(u)
	}
	return "<" + u + ">"
}

// PRBody renders the pull request description for a proposed month start.
// It returns "" unless the run reached agreement.
func (r *RunResult) PRBody() string {
	agr := r.Agreement
	if agr == nil {
		return ""
	}
	var y, m int
	_, _ = fmt.Sscanf(r.WatchedMonth, "%d-%d-01", &y, &m)
	name := "month"
	if v := hijri.MonthNameVariants(m); len(v) > 0 {
		name = v[0]
	}

	var b strings.Builder
	fmt.Fprintf(&b, "## Proposed Hijri month start: %s %d\n\n", name, y)
	fmt.Fprintf(&b, "%d independent sources report that **1 %s %d** begins on **%s** (%s).\n\n",
		len(agr.Families), name, y, agr.Date, weekdayLabel(agr.Date))
	// Sources are counted by ownership family, so two outlets of one group
	// would be one source. Say which outlets stand behind the count.
	outlets := make([]string, len(agr.Outlets))
	for i, o := range agr.Outlets {
		outlets[i] = inline(o)
	}
	fmt.Fprintf(&b, "Counted from: %s. Outlets with one owner count once.\n\n", strings.Join(outlets, ", "))
	if r.CatchUp {
		b.WriteString("> **Catch-up run.** The announcement window for this month had already passed, " +
			"so these articles come from a search of past news. Check when each one was published.\n\n")
	}
	if agr.NeedsSourceLinks {
		b.WriteString("> **Draft.** Some sources are Google News links. Replace them with the publishers' own article URLs before merging.\n\n")
	}
	if agr.HeadlineOnly {
		b.WriteString("> **Draft: headline-only evidence.** Every counted source states the outcome, but no explicit date was found in their headlines, summaries or any article text the watcher could use: the proposed date is inferred from the outcome and the publish date. Open the articles and confirm the first day before marking this ready.\n\n")
	}
	if len(agr.WireCopySuspects) > 0 {
		b.WriteString("> **Draft: possible wire copy.** These sources read like one story, so they may be a single " +
			"report carried twice rather than two independent ones. Open both and, if they are one report, " +
			"find another independent source or add the month by hand. Mark the pull request ready once checked:\n")
		for _, w := range agr.WireCopySuspects {
			fmt.Fprintf(&b, "> - %s and %s (%.0f%% of the words match)\n", inline(w.A), inline(w.B), w.Similarity*100)
		}
		b.WriteString("\n")
	}

	// Candidates are [29-day, 30-day]; the proposed one fixes the month length.
	// The table shows what each candidate implies, so the two readings can be
	// compared side by side instead of reconstructed from the checklist.
	days := 30
	b.WriteString("### Candidate dates\n\n")
	b.WriteString("Each candidate implies a length for the previous month:\n\n")
	b.WriteString("| Start of the new month | Previous month had | Moon |\n")
	b.WriteString("| --- | --- | --- |\n")
	for i, c := range r.Candidates {
		d, err := date.Parse(c)
		if err != nil {
			continue
		}
		rowDays := 29 + i
		mark := ""
		if d == agr.Date {
			mark = " ← proposed"
			days = rowDays
		}
		rowVerdict := "not sighted"
		if rowDays == 29 {
			rowVerdict = "sighted"
		}
		fmt.Fprintf(&b, "| %s (%s)%s | %d days | %s |\n", d, weekdayLabel(d), mark, rowDays, rowVerdict)
	}

	b.WriteString("\n### Evidence\n")
	for _, s := range agr.Sightings {
		fmt.Fprintf(&b, "- %s (%s, matched %s): %s %s\n",
			inline(s.Item.Publisher), s.Direction, inline(s.MatchedStr),
			inline(mdLinkText.Replace(s.Item.Title)), linkTo(s.Item.Link))
	}

	var dissent []string
	for _, s := range r.Sightings {
		if s.Candidate != agr.Date {
			dissent = append(dissent, fmt.Sprintf("- %s: %s (%s)", inline(s.Item.Publisher), linkTo(s.Item.Link), s.Candidate))
		}
	}
	if len(dissent) > 0 {
		b.WriteString("\n### Dissenting single-source reports\n")
		b.WriteString("Not enough to count as a conflict, but check them:\n")
		b.WriteString(strings.Join(dissent, "\n"))
		b.WriteString("\n")
	}
	// Items the gates dropped or that matched no candidate, so a quiet
	// night is diagnosable from the pull request itself.
	if len(r.Rejected) > 0 {
		b.WriteString("\n### Rejected items naming this month\n")
		anyBody := false
		for _, rej := range r.Rejected {
			if rej.BodySays != "" {
				anyBody = true
				break
			}
		}
		if anyBody {
			b.WriteString("\"body states …\" marks a rejected item whose fetched article states that outcome — a possible false negative worth a check.\n")
		}
		for _, rej := range r.Rejected {
			reason := rej.Reason
			if rej.BodySays != "" {
				reason += "; body states " + rej.BodySays
			}
			fmt.Fprintf(&b, "- %s (%s): %s %s\n", inline(rej.Publisher), inline(reason),
				inline(mdLinkText.Replace(rej.Title)), linkTo(rej.Link))
		}
	}
	if len(r.NearMisses) > 0 {
		b.WriteString("\n### Near misses\n")
		b.WriteString("Passed the gates but matched no candidate date:\n")
		for _, nm := range r.NearMisses {
			fmt.Fprintf(&b, "- %s: %s %s\n", inline(nm.Publisher),
				inline(mdLinkText.Replace(nm.Title)), linkTo(nm.Link))
		}
	}

	verdict := "not sighted"
	if days == 29 {
		verdict = "sighted"
	}
	b.WriteString("\n### Before merging\n")
	b.WriteString("- [ ] The sources report the Central Ruet-e-Hilal Committee, not a zonal committee or a private announcement.\n")
	b.WriteString("- [ ] The sources are independent reports, not one wire story republished (APP copy carried by Business Recorder or The Nation counts as one).\n")
	fmt.Fprintf(&b, "- [ ] The announced date is %s.\n", agr.Date)
	fmt.Fprintf(&b, "- [ ] This implies the previous month had **%d days** (moon %s); the articles should say so.\n", days, verdict)
	fmt.Fprintf(&b, "- [ ] The month name is %s.\n", name)
	b.WriteString("\nMerging updates `internal/data/overrides.json`. Instances that follow it with " +
		"`OVERRIDES_URL` pick the change up at their next refresh; others pick it up when redeployed.\n")
	return b.String()
}
