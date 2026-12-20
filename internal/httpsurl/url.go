// Package httpsurl validates HTTPS URLs used for remote configuration and feeds.
package httpsurl

import (
	"errors"
	"fmt"
	"net/url"
)

// Validate reports whether raw is an absolute HTTPS URL with a host and no
// credentials. Errors never include raw, which may contain a token in its
// query string.
func Validate(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("unparseable URL")
	}
	if u.Scheme != "https" {
		return fmt.Errorf("must be https, got %q", u.Scheme)
	}
	if u.Hostname() == "" {
		return errors.New("missing host")
	}
	if u.User != nil {
		return errors.New("must not contain credentials")
	}
	return nil
}
