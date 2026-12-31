// Package refresh keeps the served overrides current without a redeploy.
package refresh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pakistan-data/hijri/internal/audit"
	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/httpsurl"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// githubAPIHost is the only host that may receive OVERRIDES_TOKEN.
const githubAPIHost = "api.github.com"

// pktLoc is a fixed zone: Pakistan has no DST, and this avoids needing tzdata.
var pktLoc = time.FixedZone("PKT", 5*3600)

// Refresher polls a remote overrides.json and swaps it into the running
// Resolver when it validates and moves forward in time.
type Refresher struct {
	url        string
	resolver   *hijri.Resolver
	client     *http.Client
	etag       string
	bearer     string
	bearerHost string           // tests only: one more host that may receive the token
	healthy    bool             // the last attempt succeeded
	retryFirst time.Duration    // first retry delay after a failure; doubles up to the poll period
	now        func() time.Time // tests only: clock override; nil means time.Now
}

// New constructs a Refresher for the given HTTPS URL.
func New(rawURL string, resolver *hijri.Resolver) *Refresher {
	r := &Refresher{url: rawURL, resolver: resolver, retryFirst: time.Minute}
	r.client = &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing non-https redirect to %s", Redact(req.URL.String()))
			}
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			if r.bearer != "" && !r.bearerHostAllowed(req.URL.Host) {
				return fmt.Errorf("refusing redirect to %s: OVERRIDES_TOKEN is only sent to %s",
					req.URL.Host, githubAPIHost)
			}
			return nil
		},
	}
	return r
}

// stripDefaultPort drops an explicit :443, so api.github.com:443 is
// api.github.com. Other ports stay: a redirect to the same hostname on a
// different port is a different endpoint, and the token must not follow it.
func stripDefaultPort(host string) string {
	return strings.TrimSuffix(host, ":443")
}

func (r *Refresher) bearerHostAllowed(host string) bool {
	host = stripDefaultPort(host)
	if host == "" {
		return false
	}
	return host == githubAPIHost || (r.bearerHost != "" && host == stripDefaultPort(r.bearerHost))
}

// WithBearer sends "Authorization: Bearer <token>". The token never appears in
// the URL, logs or errors. Go drops the header on cross-host redirects.
func (r *Refresher) WithBearer(token string) *Refresher {
	r.bearer = token
	return r
}

// Run refreshes every `every` until ctx is done, backing off to shorter
// intervals after failures. It does not fetch on entry: the caller runs Once
// first (main does, bounded, before listening), so startup makes one request
// rather than two. If that initial fetch was unhealthy, Run starts
// with a capped retry delay rather than a full `every` interval. On error, it
// retries starting at r.retryFirst and doubles up to `every`; on success, it
// resets back to `every` and r.retryFirst.
func (r *Refresher) Run(ctx context.Context, every time.Duration) {
	slog.Info("overrides refresh enabled", "url", Redact(r.url), "every", every.String())
	retry := r.retryFirst
	wait := every
	if !r.healthy { // the boot refresh failed: consume the first backoff step
		wait, retry = nextRetry(retry, every)
	}
	for {
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		if err := r.Once(ctx); err != nil {
			slog.Warn("overrides refresh failed", "err", err)
			wait, retry = nextRetry(retry, every)
			continue
		}
		retry, wait = r.retryFirst, every
	}
}

// tomorrowPKT returns the civil date one day after today in PKT.
func (r *Refresher) tomorrowPKT() date.Date {
	now := time.Now()
	if r.now != nil {
		now = r.now()
	}
	n := now.In(pktLoc)
	return date.Date{Year: n.Year(), Month: int(n.Month()), Day: n.Day()}.AddDays(1)
}

// nextRetry returns the wait before the next attempt and the delay after that
// attempt fails, doubling the delay up to every.
func nextRetry(retry, every time.Duration) (wait, next time.Duration) {
	return min(every, retry), min(every, retry*2)
}

// Once runs one refresh attempt. It logs one "overrides source reachable" line
// the first time the source answers, and again the first time it answers after
// a failure, so a working refresh is visible at deploy time. Steady state
// stays silent.
//
// Once mutates unsynchronized fields; call it before Run starts, never
// concurrently with it.
func (r *Refresher) Once(ctx context.Context) error {
	if err := r.once(ctx); err != nil {
		r.healthy = false
		return err
	}
	if !r.healthy {
		r.healthy = true
		sum, _ := r.resolver.Summary()
		slog.Info("overrides source reachable", "url", Redact(r.url), "hash", sum.Hash)
	}
	return nil
}

// once fetches the remote file and swaps it in only if it validates and does
// not move backwards. Any failure leaves the current data untouched.
func (r *Refresher) once(ctx context.Context) error {
	if err := httpsurl.Validate(r.url); err != nil {
		return fmt.Errorf("OVERRIDES_URL: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return scrub(err)
	}
	if r.etag != "" {
		req.Header.Set("If-None-Match", r.etag)
	}
	if r.bearer != "" {
		// The token goes only to GitHub's API: a mistyped OVERRIDES_URL
		// must not hand it to another host. Fail before any request is made.
		if !r.bearerHostAllowed(req.URL.Host) {
			return fmt.Errorf("refusing to send OVERRIDES_TOKEN to %s: it is only sent to %s (check OVERRIDES_URL, or unset OVERRIDES_TOKEN for a public file)",
				req.URL.Host, githubAPIHost)
		}
		req.Header.Set("Authorization", "Bearer "+r.bearer)
	}
	if stripDefaultPort(req.URL.Host) == githubAPIHost {
		req.Header.Set("Accept", "application/vnd.github.raw+json")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return scrub(err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusNotModified:
		return nil
	case http.StatusOK:
	default:
		hint := ""
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
			hint = " (check OVERRIDES_URL, and that OVERRIDES_TOKEN is valid, unexpired and can read this repository)"
		}
		return fmt.Errorf("unexpected status %d%s", resp.StatusCode, hint)
	}

	const maxBody = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return err
	}
	if len(body) > maxBody {
		return fmt.Errorf("remote overrides exceed %d bytes", maxBody)
	}
	v := r.resolver.View() // one snapshot for the whole attempt
	if bytes.Equal(body, v.Raw()) {
		if etag := resp.Header.Get("ETag"); etag != "" {
			r.etag = etag
		}
		return nil
	}

	set, err := overrides.Parse(body)
	if err != nil {
		return fmt.Errorf("rejecting remote overrides: %w", err)
	}
	// A confirmed month is announced for tomorrow's day 1 at the latest, so
	// an anchor later than tomorrow PKT is a forecast, not a confirmation,
	// and must not be served as one. Parse and audit stay time-free; this
	// is the serving gate.
	tomorrow := r.tomorrowPKT()
	for _, e := range set.Entries() {
		if e.Start.ToJDN() > tomorrow.ToJDN() {
			return fmt.Errorf("refusing remote overrides: %s starts %s, later than tomorrow %s", e.Hijri, e.Start, tomorrow)
		}
	}
	if errs := audit.Check(set); len(errs) > 0 {
		return fmt.Errorf("rejecting remote overrides: %w", errors.Join(errs...))
	}
	cur, curOK := v.Latest()
	next, ok := set.Latest()
	if !ok {
		return fmt.Errorf("refusing remote overrides with no months")
	}
	// Compare Hijri months, not dates, so correcting the latest month's start
	// is accepted while a real roll-back is still refused. With no current
	// data there is no baseline, so the first valid file is accepted as-is.
	if curOK {
		if next.Hijri.Year*12+next.Hijri.Month < cur.Hijri.Year*12+cur.Hijri.Month {
			return fmt.Errorf("refusing to roll back from %s", cur.Hijri)
		}
		// Backfilling before the earliest confirmed month is refused too:
		// refresh only ever moves the front forward, never behind the start
		// of the confirmed range (that needs a redeploy, like rewriting an
		// older month's start). Entries are ascending, so the first entry
		// of each set is its earliest month.
		if first, nextFirst := v.Entries()[0], set.Entries()[0]; nextFirst.Hijri.Year*12+nextFirst.Hijri.Month < first.Hijri.Year*12+first.Hijri.Month {
			return fmt.Errorf("refusing remote overrides that backfill %s (earliest confirmed month is %s)", nextFirst.Hijri, first.Hijri)
		}
	}

	var rewritten []string
	for _, c := range v.Entries() {
		n, ok := set.Lookup(c.Hijri.Year, c.Hijri.Month)
		if !ok {
			return fmt.Errorf("refusing remote overrides that drop %s", c.Hijri)
		}
		if n.Start != c.Start {
			if c.Hijri != cur.Hijri {
				return fmt.Errorf("refusing remote overrides that rewrite %s (only the latest month %s may be corrected)", c.Hijri, cur.Hijri)
			}
			rewritten = append(rewritten, c.Hijri.String())
		}
	}
	if len(rewritten) > 0 {
		// Accepted (corrections are legitimate) but loud, so it shows up in logs.
		slog.Warn("remote overrides rewrite existing months", "months", rewritten)
	}

	r.resolver.Replace(set)
	if etag := resp.Header.Get("ETag"); etag != "" {
		r.etag = etag
	}
	slog.Info("overrides refreshed", "latest", next.Hijri.String(), "hash", set.Hash())
	return nil
}

// Redact returns raw without userinfo, query or fragment, so a URL that
// carries a credential (for example ?token= on a private raw file) can be logged.
func Redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "(unparseable url)"
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

// scrub drops the URL that *url.Error embeds in its message; it may carry a token.
func scrub(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}
