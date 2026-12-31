// Command hijri-watch looks for the announcement of the next Hijri month start
// and writes what it found to run.json, plus a pull request description when
// independent outlets agree on a date. The Watch workflow runs it hourly. It
// exits non-zero when too few outlets could be read to draw any conclusion.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/overrides"
	"github.com/pakistan-data/hijri/internal/watcher"
)

// version is set at build time by goreleaser via -X main.version.
var version = "dev"

func main() {
	configPath := flag.String("config", "feeds.yaml", "path to feeds.yaml")
	dataPath := flag.String("data", "", "path to an overrides.json, overriding the embedded data")
	outPath := flag.String("out", "run.json", "path to write run result")
	prBodyPath := flag.String("pr-body", "", "write the PR description here when a month start is proposed")
	nowStr := flag.String("now", "", "override current time (RFC3339), for testing")
	flag.Parse()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	now := time.Now()
	if *nowStr != "" {
		var err error
		now, err = time.Parse(time.RFC3339, *nowStr)
		if err != nil {
			slog.Error("bad --now value", "err", err)
			os.Exit(2)
		}
	}

	cfg, err := watcher.LoadConfig(*configPath)
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}

	raw := data.OverridesJSON()
	if *dataPath != "" {
		var err error
		raw, err = os.ReadFile(*dataPath)
		if err != nil {
			slog.Error("read overrides", "err", err)
			os.Exit(1)
		}
	}
	set, err := overrides.Parse(raw)
	if err != nil {
		slog.Error("parse overrides", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	fetcher := watcher.NewHTTPFetcher()
	fetcher.Version = version
	w := watcher.NewWatcher(cfg, fetcher)
	result, err := w.Run(ctx, set, now)
	if err != nil {
		slog.Error("watcher run", "err", err)
		os.Exit(1)
	}

	dataOut, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		slog.Error("marshal run result", "err", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outPath, dataOut, 0o644); err != nil {
		slog.Error("write run.json", "err", err)
		os.Exit(1)
	}
	if *prBodyPath != "" && result.Status == "proposed" {
		if err := os.WriteFile(*prBodyPath, []byte(result.PRBody()), 0o644); err != nil {
			slog.Error("write pr body", "err", err)
			os.Exit(1)
		}
	}

	slog.Info("watcher complete",
		"version", version,
		"status", result.Status,
		"catch_up", result.CatchUp,
		"feeds", len(result.Feeds),
		"items", len(result.Items),
		"fetch_errors", result.FetchErrors,
		"now", now.Format(time.RFC3339),
		"out", *outPath,
	)
	if result.Status == "degraded" {
		os.Exit(1)
	}
}
