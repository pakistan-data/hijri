package watcher

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Fetcher retrieves the raw bytes of a feed.
type Fetcher interface {
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// HTTPFetcher is the production Fetcher.
type HTTPFetcher struct {
	Client  *http.Client
	Version string // reported in the User-Agent; empty means "dev"
}

// maxFeedBytes caps one feed response, against pathological ones.
const maxFeedBytes = 5 << 20

func (f *HTTPFetcher) userAgent() string {
	v := f.Version
	if v == "" {
		v = "dev"
	}
	return "hijri-api-watcher/" + v + " (+https://github.com/pakistan-data/hijri)"
}

// NewHTTPFetcher returns an HTTPFetcher with a reasonable default timeout.
func NewHTTPFetcher() *HTTPFetcher {
	return &HTTPFetcher{
		Client: &http.Client{
			Timeout: 15 * time.Second,
			// Same rule as internal/refresh: a feed must not be redirected to
			// plain HTTP, where it could be rewritten in transit.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Scheme != "https" {
					return fmt.Errorf("refusing non-https redirect")
				}
				if len(via) >= 5 {
					return fmt.Errorf("stopped after 5 redirects")
				}
				return nil
			},
		},
	}
}

func (f *HTTPFetcher) Fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", f.userAgent())

	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", url, err)
	}
	// Explicitly discard Close error; a failed Close on a fully-read body
	// is not actionable here.
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: status %d", url, resp.StatusCode)
	}

	// One byte over the cap tells a full response from a cut-off one. A
	// truncated feed must be an error, not a shorter list of items.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", url, err)
	}
	if len(body) > maxFeedBytes {
		return nil, fmt.Errorf("read %s: feed is larger than %d bytes", url, maxFeedBytes)
	}
	return body, nil
}
