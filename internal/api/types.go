package api

import "github.com/pakistan-data/hijri/internal/overrides"

const schemaVersion = "hijri-api/v1"

type hijriPoint struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day,omitempty"`
}

type hijriMonthRef struct {
	Year  int `json:"year"`
	Month int `json:"month"`
}

type anchorRef struct {
	Hijri     hijriMonthRef `json:"hijri"`
	Gregorian string        `json:"gregorian"`
}

type boundingAnchors struct {
	Before *anchorRef `json:"before"`
	After  *anchorRef `json:"after"`
}

type indexResponse struct {
	Schema    string   `json:"schema"`
	Name      string   `json:"name"`
	Docs      string   `json:"docs"`
	Endpoints []string `json:"endpoints"`
}

type metaResponse struct {
	Schema            string        `json:"schema"`
	Version           string        `json:"version,omitempty"`
	DataHash          string        `json:"data_hash"`
	LatestConfirmed   *anchorRef    `json:"latest_confirmed"`
	Coverage          coverageRange `json:"coverage"`
	PredictionHopsMax int           `json:"prediction_hops_max"`
}

type coverageRange struct {
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

type todayResponse struct {
	Schema     string               `json:"schema"`
	TZ         string               `json:"tz"`
	Gregorian  string               `json:"gregorian"`
	Hijri      hijriPoint           `json:"hijri"`
	Confidence overrides.Confidence `json:"confidence"`
}

// monthBody is one month's data. It is embedded in monthResponse for
// /v1/hijri/{y}/{m} and listed bare in the year response, so "schema" appears
// once per response rather than once per month.
type monthBody struct {
	Hijri            hijriMonthRef        `json:"hijri"`
	Start            string               `json:"start"`
	StartConfidence  overrides.Confidence `json:"start_confidence"`
	Length           int                  `json:"length"`
	LengthConfidence overrides.Confidence `json:"length_confidence"`
	Sources          []string             `json:"sources,omitempty"`
}

type monthResponse struct {
	Schema string `json:"schema"`
	monthBody
}

type hijriYearResponse struct {
	Schema string `json:"schema"`
	Hijri  struct {
		Year int `json:"year"`
	} `json:"hijri"`
	Months []monthBody `json:"months"`
}

type hijriDayResponse struct {
	Schema          string               `json:"schema"`
	Gregorian       string               `json:"gregorian"`
	Hijri           hijriPoint           `json:"hijri"`
	Confidence      overrides.Confidence `json:"confidence"`
	PredictionHops  int                  `json:"prediction_hops"`
	BoundingAnchors boundingAnchors      `json:"bounding_anchors"`
}

type convertInput struct {
	Calendar string `json:"calendar"`
	Date     string `json:"date"`
}

type convertOutput struct {
	Calendar string `json:"calendar"`
	Date     string `json:"date,omitempty"`
	Year     int    `json:"year,omitempty"`
	Month    int    `json:"month,omitempty"`
	Day      int    `json:"day,omitempty"`
}

type convertResponse struct {
	Schema     string               `json:"schema"`
	Input      convertInput         `json:"input"`
	Output     convertOutput        `json:"output"`
	Confidence overrides.Confidence `json:"confidence"`
}

type gregorianDay struct {
	Gregorian  string               `json:"gregorian"`
	Hijri      hijriPoint           `json:"hijri"`
	Confidence overrides.Confidence `json:"confidence"`
}

type gregorianMonthResponse struct {
	Schema    string `json:"schema"`
	Gregorian struct {
		Year  int `json:"year"`
		Month int `json:"month"`
	} `json:"gregorian"`
	CoverageFrom string         `json:"coverage_from"`
	CoverageTo   string         `json:"coverage_to"`
	Days         []gregorianDay `json:"days"`
}

type gregorianYearResponse struct {
	Schema    string `json:"schema"`
	Gregorian struct {
		Year int `json:"year"`
	} `json:"gregorian"`
	CoverageFrom string         `json:"coverage_from"`
	CoverageTo   string         `json:"coverage_to"`
	Days         []gregorianDay `json:"days"`
}
