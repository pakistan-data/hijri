// Command hijri-static renders the static JSON copy of the API from the
// embedded data. See internal/site.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/overrides"
	"github.com/pakistan-data/hijri/internal/site"
)

// version is set at build time via -X main.version, or with -version.
var version = "dev"

func main() {
	out := flag.String("out", "_site", "directory to write; its v1/, index.html, 404.html and icons are replaced")
	flag.StringVar(&version, "version", version, "version reported in v1/meta.json")
	flag.Parse()

	// The API handler logs every request at info level; only problems matter here.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))

	set, err := overrides.Parse(data.OverridesJSON())
	if err == nil {
		err = site.Build(set, *out, version)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "hijri-static:", err)
		os.Exit(1)
	}
}
