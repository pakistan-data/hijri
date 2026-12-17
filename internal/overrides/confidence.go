// Package overrides parses, validates, and indexes confirmed Hijri month
// starts. Confirmed starts take precedence over the tabular predictor and
// are the authoritative source for the calendar.
package overrides

import "fmt"

// Confidence is the tier of a Hijri date, in ascending order of strength.
type Confidence int

const (
	// Unconfirmed means the date cannot be placed against a confirmed anchor.
	// Reserved: the API never emits it; unplaceable dates are rejected as out_of_range.
	Unconfirmed Confidence = iota

	// Predicted means the date falls in a month whose start was not
	// confirmed, but a plausible placement exists (e.g. tabular arithmetic
	// from the nearest confirmed anchor).
	Predicted

	// Confirmed means the date's month start was confirmed by the
	// Ruet-e-Hilal Committee. Parse requires one source; Audit requires two independent ones.
	Confirmed
)

func (c Confidence) String() string {
	switch c {
	case Confirmed:
		return "confirmed"
	case Predicted:
		return "predicted"
	case Unconfirmed:
		return "unconfirmed"
	}
	return fmt.Sprintf("Confidence(%d)", int(c))
}

// MarshalJSON emits the string form, so JSON output is stable.
func (c Confidence) MarshalJSON() ([]byte, error) {
	return []byte(`"` + c.String() + `"`), nil
}
