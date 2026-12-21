// Command server is hijri-api: it serves Hijri dates as observed in Pakistan
// over HTTP. It is configured by environment variables (PORT, OVERRIDES_URL,
// OVERRIDES_TOKEN). It lives in cmd/server, one of the entry points Vercel
// detects.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/pakistan-data/hijri/internal/api"
	"github.com/pakistan-data/hijri/internal/audit"
	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/httpsurl"
	"github.com/pakistan-data/hijri/internal/overrides"
	"github.com/pakistan-data/hijri/internal/refresh"
)

// version is set at build time via -X main.version.
var version = "dev"

// maxHeaderBytes caps request headers. The API is GET-only and its longest
// legitimate request line is a few dozen bytes, so 16 KiB is generous
// (net/http's default is 1 MiB).
const maxHeaderBytes = 16 << 10

// overridesEnv is the runtime-refresh configuration read from the environment.
type overridesEnv struct {
	URL   string // empty: refresh disabled
	Token string // sent only to api.github.com
	Warn  string // a non-fatal problem for main to log
}

// overridesFromEnv reads OVERRIDES_URL and OVERRIDES_TOKEN. Both are trimmed
// of surrounding whitespace: a leading space once failed the https check and
// put the container in a crash loop. A URL that is not a valid https URL is an
// error; a token without a URL is ignored with a warning, because it would
// otherwise look like a working setup that never refreshes.
func overridesFromEnv(get func(string) string) (overridesEnv, error) {
	u := strings.TrimSpace(get("OVERRIDES_URL"))
	tok := strings.TrimSpace(get("OVERRIDES_TOKEN"))
	if u == "" {
		var e overridesEnv
		if tok != "" {
			e.Warn = "OVERRIDES_TOKEN is set but OVERRIDES_URL is not; the token is ignored and no refresh runs"
		}
		return e, nil
	}
	if err := httpsurl.Validate(u); err != nil {
		return overridesEnv{}, fmt.Errorf("OVERRIDES_URL must be a valid https URL: %w", err)
	}
	return overridesEnv{URL: u, Token: tok}, nil
}

// listenAddr returns ":" + PORT (default 8080). PORT is trimmed for the same
// reason as OVERRIDES_URL: stray whitespace must not become a crash loop.
func listenAddr(get func(string) string) string {
	port := strings.TrimSpace(get("PORT"))
	if port == "" {
		port = "8080"
	}
	return ":" + port
}

// buildVersion returns built, or, for an unstamped build on Vercel, the short
// hash of the deployed commit.
func buildVersion(built string, get func(string) string) string {
	if sha := strings.TrimSpace(get("VERCEL_GIT_COMMIT_SHA")); built == "dev" && len(sha) >= 7 {
		return sha[:7]
	}
	return built
}

func usage() {
	_, _ = fmt.Fprintf(flag.CommandLine.Output(), `Usage: %s

Serves the Hijri calendar API. There are no flags; configure it with:
  PORT             port to listen on (default 8080)
  OVERRIDES_URL    https URL of an overrides.json to follow (default: embedded data only)
  OVERRIDES_TOKEN  bearer token for OVERRIDES_URL, sent only to api.github.com
`, os.Args[0])
}

func main() {
	flag.Usage = usage
	flag.Parse() // so -h prints help and a mistyped flag is an error, not ignored
	if flag.NArg() > 0 {
		usage()
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	addr := listenAddr(os.Getenv)
	version = buildVersion(version, os.Getenv)

	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		slog.Error("failed to parse overrides", "err", err)
		os.Exit(1)
	}

	for _, e := range audit.Check(set) {
		slog.Warn("embedded overrides fail audit", "err", e)
	}

	env, err := overridesFromEnv(os.Getenv)
	if err != nil {
		slog.Error("invalid overrides configuration", "err", err)
		os.Exit(1)
	}
	if env.Warn != "" {
		slog.Warn(env.Warn)
	}

	resolver := hijri.NewResolver(set, hijri.TabularPredictor{})
	server := api.New(resolver, api.WithVersion(version))

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		MaxHeaderBytes:    maxHeaderBytes,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Optional: pick up merged data PRs without redeploying.
	if env.URL != "" {
		// Refresh once before accepting requests, so a cold start never serves
		// the (older) embedded data while the first poll is still in flight.
		// Bounded, so a slow or unreachable host only delays startup briefly.
		ref := refresh.New(env.URL, resolver).WithBearer(env.Token)
		bootCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := ref.Once(bootCtx); err != nil {
			slog.Warn("initial overrides refresh failed", "err", err)
		}
		cancel()
		go ref.Run(ctx, 15*time.Minute)
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("hijri-api listening", "addr", addr, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
	slog.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "err", err)
	}
}
