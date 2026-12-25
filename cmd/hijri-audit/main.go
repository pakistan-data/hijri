// Command hijri-audit checks override data the way the data tests and the
// watcher's data gate do: format and continuity (overrides.Parse), source
// independence (audit.Check), preview-shaped source slugs
// (data.CheckPreviewSlugs), and source slugs against the month length the
// anchors imply (data.CheckSourceSlugs), plus review entries whose URL no
// longer appears in the data (data.CheckStaleReviews). With no argument it audits the
// embedded data; with a path it audits that file, so a candidate data change
// can be checked before a pull request is opened. The source reviews come
// from the build's embedded source_reviews.json.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/pakistan-data/hijri/internal/audit"
	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/overrides"
)

func main() {
	flag.Usage = func() {
		_, _ = fmt.Fprintf(flag.CommandLine.Output(), `usage: hijri-audit [overrides.json]

Audits the embedded override data, or the JSON file given as an argument.
Source reviews always come from the source_reviews.json embedded in the
build, not from a file beside the one being audited.
Exits 0 when no problems are found, 1 when any are.
`)
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}

	source := "embedded data"
	raw := data.OverridesJSON()
	if flag.NArg() == 1 {
		path := flag.Arg(0)
		b, err := os.ReadFile(path)
		if err != nil {
			log.Fatalf("reading %s: %v", path, err)
		}
		raw, source = b, path
	}

	s, err := overrides.Parse(raw)
	if err != nil {
		log.Fatalf("parsing %s: %v", source, err)
	}
	reviews, err := data.ParseSourceReviews(data.SourceReviewsJSON())
	if err != nil {
		log.Fatal(err)
	}

	var problems []error
	problems = append(problems, audit.Check(s)...)
	problems = append(problems, data.CheckPreviewSlugs(s, reviews)...)
	problems = append(problems, data.CheckSourceSlugs(s, reviews)...)
	problems = append(problems, data.CheckStaleReviews(s, reviews)...)

	fmt.Printf("audited %s: %d entries, %s\n", source, s.Len(), s.Hash())
	if first, ok := s.First(); ok {
		last, _ := s.Latest()
		fmt.Printf("coverage: %s (%s) → %s (%s)\n", first.Hijri, first.Start, last.Hijri, last.Start)
	}

	if len(problems) > 0 {
		for _, p := range problems {
			_, _ = fmt.Fprintf(os.Stderr, "- %v\n", p)
		}
		_, _ = fmt.Fprintf(os.Stderr, "audit: %d problem(s)\n", len(problems))
		os.Exit(1)
	}
	fmt.Println("audit: no problems found")
}
