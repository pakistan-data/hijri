package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// ---- Index ------------------------------------------------------------------

// handleIndex answers "/". It is the one route with two representations: a
// browser (Accept: text/html) gets the landing page, everything else gets the
// JSON index. The answer depends on Accept, so both carry Vary: Accept and
// must be revalidated by caches (see cacheNegotiated).
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Accept")
	if prefersHTML(strings.Join(r.Header.Values("Accept"), ",")) {
		s.writeLanding(w, r)
		return
	}
	s.writePayload(w, r, payload{
		cacheControl: cacheNegotiated,
		body: indexResponse{
			Schema: schemaVersion,
			Name:   "Hijri dates as Pakistan observes them (unofficial)",
			Docs:   repoURL + "#readme",
			Endpoints: []string{
				"/v1/today",
				"/v1/convert",
				"/v1/hijri/{yyyy}",
				"/v1/hijri/{yyyy}/{mm}",
				"/v1/hijri/{yyyy}/{mm}/{dd}",
				"/v1/gregorian/{yyyy}",
				"/v1/gregorian/{yyyy}/{mm}",
				"/v1/overrides",
				"/v1/meta",
				"/healthz",
				"/readyz",
			},
		}})
}

// ---- Meta / health ----------------------------------------------------------

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	sum, ok := s.resolver.Summary() // one snapshot: hash and anchors always agree
	resp := metaResponse{
		Schema:            schemaVersion,
		Version:           s.version,
		DataHash:          sum.Hash,
		PredictionHopsMax: hijri.MaxPredictionHops,
	}
	if ok {
		resp.Coverage = coverageRange{From: sum.From.String(), To: sum.To.String()}
		resp.LatestConfirmed = &anchorRef{
			Hijri:     hijriMonthRef{Year: sum.Latest.Hijri.Year, Month: sum.Latest.Hijri.Month},
			Gregorian: sum.Latest.Start.String(),
		}
	}
	s.writePayload(w, r, payload{body: resp})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.resolver.Coverage(); !ok {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "no confirmed anchors loaded", "")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// ---- Today ------------------------------------------------------------------

func (s *Server) handleToday(w http.ResponseWriter, r *http.Request) {
	tz := "Asia/Karachi"
	if q := r.URL.Query(); q.Has("tz") {
		tz = q.Get("tz")
		if tz == "" {
			writeError(w, http.StatusBadRequest, "bad_timezone", "tz must not be empty", "tz")
			return
		}
	}
	if !plausibleZoneName(tz) {
		msg := "tz is not a valid time zone name"
		if strings.Contains(tz, " ") {
			msg += `; encode "+" as %2B, for example tz=Etc/GMT%2B5`
		}
		writeError(w, http.StatusBadRequest, "bad_timezone", msg, "tz")
		return
	}
	loc, err := loadLocation(tz)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_timezone",
			"unknown timezone; IANA names are case-sensitive, for example Asia/Karachi", "tz")
		return
	}
	now := s.now().In(loc)
	d := date.Date{Year: now.Year(), Month: int(now.Month()), Day: now.Day()}

	// Time left in the day, counted on the wall clock: where a clock change
	// skips midnight, time.Date for tomorrow 00:00 can name an instant that has
	// already passed, which made the TTL negative.
	left := 24*3600 - (now.Hour()*3600 + now.Minute()*60 + now.Second())
	if now.Nanosecond() > 0 {
		left-- // whole seconds only, never past midnight
	}
	ttl := min(60, left)

	res, err := s.resolver.Resolve(d)
	if errors.Is(err, hijri.ErrOutOfRange) {
		writeError(w, http.StatusUnprocessableEntity, "out_of_range",
			fmt.Sprintf("%s is outside the coverage range", d), "")
		return
	} else if err != nil {
		internalError(w, r, err)
		return
	}

	resp := todayResponse{
		Schema:     schemaVersion,
		TZ:         tz,
		Gregorian:  d.String(),
		Hijri:      hijriPoint{Year: res.Hijri.Year, Month: res.Hijri.Month, Day: res.HijriDay},
		Confidence: res.Confidence,
	}
	s.writePayload(w, r, payload{
		body:         resp,
		cacheControl: fmt.Sprintf("public, max-age=0, s-maxage=%d", ttl),
	})
}

// maxZoneNameLen bounds a time zone name; the longest IANA names are about 30 bytes.
const maxZoneNameLen = 64

// plausibleZoneName is a cheap syntax check run before any lookup:
// 1-64 bytes of letters, digits and "/_+-", which covers every IANA name
// ("America/Argentina/Buenos_Aires", "Etc/GMT+5"). A name may not start or
// end with "/" or contain "//", spellings time.LoadLocation accepts on a host
// with zoneinfo and that would each become a separate cache entry. It also
// keeps junk, control characters and very long values away from
// time.LoadLocation, which would try the file system for each of them.
func plausibleZoneName(s string) bool {
	if s == "" || len(s) > maxZoneNameLen ||
		strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || strings.Contains(s, "//") {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '/', c == '_', c == '+', c == '-':
		default:
			return false
		}
	}
	return true
}

// tzCache memoizes successfully loaded locations. The tz database holds far
// fewer names than maxCachedZones, but on a case-insensitive file system
// (macOS) every casing of a name loads too, so the cache stops growing there.
// Names past the limit still resolve, uncached.
var tzCache sync.Map // string -> *time.Location

const maxCachedZones = 1000

// tzCacheMu serializes admission so the capacity check, insertion and
// tzCached increment cannot race: two concurrent misses for distinct names
// must not both slip past the limit.
var tzCacheMu sync.Mutex
var tzCached int

// loadLocation is time.LoadLocation with a cache, rejecting names that load
// from a host's zoneinfo directory but do not name a place, so the answer
// never depends on the server's own zone.
func loadLocation(name string) (*time.Location, error) {
	if !allowedZoneName(name) {
		return nil, fmt.Errorf("unsupported timezone %q", name)
	}
	if v, ok := tzCache.Load(name); ok {
		return v.(*time.Location), nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}
	tzCacheMu.Lock()
	if tzCached < maxCachedZones {
		if _, loaded := tzCache.LoadOrStore(name, loc); !loaded {
			tzCached++
		}
	}
	tzCacheMu.Unlock()
	return loc, nil
}

// allowedZoneName rejects names that load from a host's zoneinfo directory
// but do not name a place: the host's own zone and internal aliases.
func allowedZoneName(name string) bool {
	l := strings.ToLower(name)
	switch l {
	case "local", "localtime", "posixrules", "factory":
		return false
	}
	return !strings.HasPrefix(l, "posix/") && !strings.HasPrefix(l, "right/")
}

// pathInt parses a path segment that is exactly `width` ASCII digits. Width is
// part of the parse because every value must have exactly one URL spelling:
// strconv.Atoi would accept "+1448", and a lenient width would accept "6",
// "06" and "006" for the same month, each a separate cache entry.
func pathInt(s string, width int) (int, bool) {
	if len(s) != width {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func allStable(v *hijri.View, year int, ms []monthBody) bool {
	for _, m := range ms {
		if !v.Stable(overrides.HijriMonth{Year: year, Month: m.Hijri.Month}) {
			return false
		}
	}
	return true
}

// ---- Convert ----------------------------------------------------------------

func (s *Server) handleConvert(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from := q.Get("from")
	dateStr := q.Get("date")
	if from == "" || dateStr == "" {
		writeError(w, http.StatusBadRequest, "missing_param", "from and date are required", "")
		return
	}
	if from != "gregorian" && from != "hijri" {
		writeError(w, http.StatusBadRequest, "bad_calendar", `from must be "gregorian" or "hijri"`, "from")
		return
	}

	y, m, d, err := parseYMD(dateStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_date", err.Error(), "date")
		return
	}

	v := s.resolver.View()
	switch from {
	case "gregorian":
		g := date.Date{Year: y, Month: m, Day: d}
		if !g.Valid() {
			writeError(w, http.StatusBadRequest, "bad_date", "not a valid Gregorian date", "date")
			return
		}
		res, err := v.Resolve(g)
		if errors.Is(err, hijri.ErrOutOfRange) {
			writeError(w, http.StatusUnprocessableEntity, "out_of_range",
				fmt.Sprintf("%s is outside the coverage range", g), "")
			return
		} else if err != nil {
			internalError(w, r, err)
			return
		}
		resp := convertResponse{
			Schema: schemaVersion,
			Input:  convertInput{Calendar: "gregorian", Date: g.String()},
			Output: convertOutput{
				Calendar: "hijri",
				Year:     res.Hijri.Year,
				Month:    res.Hijri.Month,
				Day:      res.HijriDay,
				Date:     fmt.Sprintf("%04d-%02d-%02d", res.Hijri.Year, res.Hijri.Month, res.HijriDay),
			},
			Confidence: res.Confidence,
		}
		s.writePayload(w, r, payload{body: resp, allConfirmed: v.Stable(res.Hijri)})
	case "hijri":
		if y < 1 || m < 1 || m > 12 || d < 1 || d > 30 {
			writeError(w, http.StatusBadRequest, "bad_date", "not a valid Hijri date", "date")
			return
		}
		g, res, err := hijriToGregorian(v, y, m, d)
		if err != nil {
			writeHijriLookupError(w, r, err, "date")
			return
		}
		resp := convertResponse{
			Schema:     schemaVersion,
			Input:      convertInput{Calendar: "hijri", Date: fmt.Sprintf("%04d-%02d-%02d", y, m, d)},
			Output:     convertOutput{Calendar: "gregorian", Date: g.String()},
			Confidence: res.Confidence,
		}
		s.writePayload(w, r, payload{body: resp, allConfirmed: v.Stable(overrides.HijriMonth{Year: y, Month: m})})
	}
}

var (
	errDayNotInMonth  = errors.New("day not in month")
	errDayUnconfirmed = errors.New("month length not confirmed")
)

func unconfirmedDay(hm overrides.HijriMonth, d int) error {
	return fmt.Errorf(
		"%w: %s has no day %d in its predicted length, but it may exist once the next month is confirmed",
		errDayUnconfirmed, hm, d)
}

// hijriToGregorian expects m in 1..12 and d in 1..30 (callers validate).
func hijriToGregorian(v *hijri.View, y, m, d int) (date.Date, hijri.Result, error) {
	hm := overrides.HijriMonth{Year: y, Month: m}
	start, _, _, err := v.StartOfMonth(hm)
	if err != nil {
		return date.Date{}, hijri.Result{}, err
	}
	target := start.AddDays(d - 1)
	res, err := v.Resolve(target)
	if errors.Is(err, hijri.ErrOutOfRange) && d == 30 {
		// The month is in coverage but its 30th day would fall one day past the
		// end of coverage: the last predicted month, predicted as 29 days long.
		return date.Date{}, hijri.Result{}, unconfirmedDay(hm, d)
	}
	if err != nil {
		return date.Date{}, hijri.Result{}, err
	}
	if res.Hijri.Year != y || res.Hijri.Month != m || res.HijriDay != d {
		if _, c, _, e := v.StartOfMonth(hm.Next()); e != nil || c != overrides.Confirmed {
			return date.Date{}, hijri.Result{}, unconfirmedDay(hm, d)
		}
		return date.Date{}, hijri.Result{}, fmt.Errorf("%w: %s has no day %d", errDayNotInMonth, hm, d)
	}
	return target, res, nil
}

func writeHijriLookupError(w http.ResponseWriter, r *http.Request, err error, field string) {
	switch {
	case errors.Is(err, hijri.ErrOutOfRange):
		writeError(w, http.StatusUnprocessableEntity, "out_of_range",
			"hijri date is outside the coverage range", "")
	case errors.Is(err, errDayUnconfirmed):
		writeError(w, http.StatusUnprocessableEntity, "unconfirmed_day", err.Error(), field)
	case errors.Is(err, errDayNotInMonth):
		writeError(w, http.StatusUnprocessableEntity, "day_not_in_month", err.Error(), field)
	default:
		internalError(w, r, err)
	}
}

var errBadDate = errors.New("date must be YYYY-MM-DD")

func parseYMD(s string) (y, m, d int, err error) {
	parts := strings.Split(s, "-")
	if len(parts) != 3 || len(parts[0]) != 4 || len(parts[1]) != 2 || len(parts[2]) != 2 {
		return 0, 0, 0, errBadDate
	}
	var n [3]int
	for i, p := range parts {
		for _, c := range p {
			if c < '0' || c > '9' {
				return 0, 0, 0, errBadDate
			}
			n[i] = n[i]*10 + int(c-'0')
		}
	}
	return n[0], n[1], n[2], nil
}

// ---- Hijri endpoints --------------------------------------------------------

func (s *Server) handleHijriYear(w http.ResponseWriter, r *http.Request) {
	yyyy, ok := pathInt(r.PathValue("yyyy"), 4)
	if !ok || yyyy <= 0 {
		writeError(w, http.StatusBadRequest, "bad_year", "year must be four digits (YYYY)", "yyyy")
		return
	}

	v := s.resolver.View() // one snapshot for all twelve months
	var months []monthBody
	for mm := 1; mm <= 12; mm++ {
		m, ok := buildMonth(v, yyyy, mm)
		if ok {
			months = append(months, m)
		}
	}
	if len(months) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "out_of_range",
			"no months of this Hijri year are in coverage", "")
		return
	}

	resp := hijriYearResponse{
		Schema: schemaVersion,
		Hijri: struct {
			Year int `json:"year"`
		}{Year: yyyy},
		Months: months,
	}
	s.writePayload(w, r, payload{body: resp, allConfirmed: allStable(v, yyyy, months)})
}

func (s *Server) handleHijriMonth(w http.ResponseWriter, r *http.Request) {
	yyyy, okY := pathInt(r.PathValue("yyyy"), 4)
	mm, okM := pathInt(r.PathValue("mm"), 2)
	if !okY || yyyy <= 0 {
		writeError(w, http.StatusBadRequest, "bad_year", "year must be four digits (YYYY)", "yyyy")
		return
	}
	if !okM || mm < 1 || mm > 12 {
		writeError(w, http.StatusBadRequest, "bad_month", "month must be two digits (01..12)", "mm")
		return
	}

	v := s.resolver.View()
	body, ok := buildMonth(v, yyyy, mm)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "out_of_range",
			fmt.Sprintf("hijri month %04d-%02d is outside coverage", yyyy, mm), "")
		return
	}
	s.writePayload(w, r, payload{
		body:         monthResponse{Schema: schemaVersion, monthBody: body},
		allConfirmed: v.Stable(overrides.HijriMonth{Year: yyyy, Month: mm}),
	})
}

func (s *Server) handleHijriDay(w http.ResponseWriter, r *http.Request) {
	yyyy, okY := pathInt(r.PathValue("yyyy"), 4)
	mm, okM := pathInt(r.PathValue("mm"), 2)
	dd, okD := pathInt(r.PathValue("dd"), 2)
	if !okY || yyyy <= 0 {
		writeError(w, http.StatusBadRequest, "bad_year", "year must be four digits (YYYY)", "yyyy")
		return
	}
	if !okM || mm < 1 || mm > 12 {
		writeError(w, http.StatusBadRequest, "bad_month", "month must be two digits (01..12)", "mm")
		return
	}
	if !okD || dd < 1 || dd > 30 {
		writeError(w, http.StatusBadRequest, "bad_day", "day must be two digits (01..30)", "dd")
		return
	}

	v := s.resolver.View()
	g, res, err := hijriToGregorian(v, yyyy, mm, dd)
	if err != nil {
		writeHijriLookupError(w, r, err, "dd")
		return
	}

	resp := hijriDayResponse{
		Schema:          schemaVersion,
		Gregorian:       g.String(),
		Hijri:           hijriPoint{Year: yyyy, Month: mm, Day: dd},
		Confidence:      res.Confidence,
		PredictionHops:  res.PredictionHops,
		BoundingAnchors: boundingAnchorsFrom(res),
	}
	// bounding_anchors.after is null until the next month is confirmed, so
	// the body can still change.
	s.writePayload(w, r, payload{
		body:         resp,
		allConfirmed: v.Stable(res.Hijri),
	})
}

func buildMonth(v *hijri.View, yyyy, mm int) (monthBody, bool) {
	hm := overrides.HijriMonth{Year: yyyy, Month: mm}
	start, startConf, _, err := v.StartOfMonth(hm)
	if err != nil {
		return monthBody{}, false
	}

	var length int
	var lengthConf overrides.Confidence
	if nextStart, nextConf, _, err := v.StartOfMonth(hm.Next()); err == nil {
		length = nextStart.ToJDN() - start.ToJDN()
		lengthConf = minConfidence(startConf, nextConf)
	} else {
		length = v.PredictNext(hm, start).ToJDN() - start.ToJDN()
		lengthConf = overrides.Predicted
	}

	var sources []string
	if ov, ok := v.Lookup(yyyy, mm); ok && startConf == overrides.Confirmed {
		sources = ov.Sources
	}

	return monthBody{
		Hijri:            hijriMonthRef{Year: yyyy, Month: mm},
		Start:            start.String(),
		StartConfidence:  startConf,
		Length:           length,
		LengthConfidence: lengthConf,
		Sources:          sources,
	}, true
}

// ---- Gregorian endpoints ----------------------------------------------------

func (s *Server) handleGregorianMonth(w http.ResponseWriter, r *http.Request) {
	yyyy, okY := pathInt(r.PathValue("yyyy"), 4)
	mm, okM := pathInt(r.PathValue("mm"), 2)
	if !okY || yyyy <= 0 {
		writeError(w, http.StatusBadRequest, "bad_year", "year must be four digits (YYYY)", "yyyy")
		return
	}
	if !okM || mm < 1 || mm > 12 {
		writeError(w, http.StatusBadRequest, "bad_month", "month must be two digits (01..12)", "mm")
		return
	}

	v := s.resolver.View()
	days, covFrom, covTo, allConf, ok := collectGregorianMonth(v, yyyy, mm)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "out_of_range",
			"no days of this month are in coverage", "")
		return
	}

	resp := gregorianMonthResponse{
		Schema:       schemaVersion,
		CoverageFrom: covFrom,
		CoverageTo:   covTo,
		Days:         days,
	}
	resp.Gregorian.Year = yyyy
	resp.Gregorian.Month = mm
	s.writePayload(w, r, payload{body: resp, allConfirmed: allConf})
}

func (s *Server) handleGregorianYear(w http.ResponseWriter, r *http.Request) {
	yyyy, ok := pathInt(r.PathValue("yyyy"), 4)
	if !ok || yyyy <= 0 {
		writeError(w, http.StatusBadRequest, "bad_year", "year must be four digits (YYYY)", "yyyy")
		return
	}

	v := s.resolver.View() // one snapshot for all twelve months
	var all []gregorianDay
	var covFrom, covTo string
	allConf := true
	anyDays := false
	for mm := 1; mm <= 12; mm++ {
		days, f, t, c, ok := collectGregorianMonth(v, yyyy, mm)
		if !ok {
			continue
		}
		if !anyDays {
			covFrom = f
			anyDays = true
		}
		covTo = t
		all = append(all, days...)
		if !c {
			allConf = false
		}
	}
	if !anyDays {
		writeError(w, http.StatusUnprocessableEntity, "out_of_range",
			"no days of this year are in coverage", "")
		return
	}

	resp := gregorianYearResponse{
		Schema:       schemaVersion,
		CoverageFrom: covFrom,
		CoverageTo:   covTo,
		Days:         all,
	}
	resp.Gregorian.Year = yyyy
	s.writePayload(w, r, payload{body: resp, allConfirmed: allConf})
}

func collectGregorianMonth(v *hijri.View, yyyy, mm int) (days []gregorianDay, covFrom, covTo string, allConf, ok bool) {
	from := date.Date{Year: yyyy, Month: mm, Day: 1}
	to := date.Date{Year: yyyy, Month: mm, Day: date.DaysInMonth(yyyy, mm)}
	allConf = true
	for d, res := range v.Days(from, to) {
		if !ok {
			covFrom = d.String()
			ok = true
		}
		covTo = d.String()
		days = append(days, gregorianDay{
			Gregorian:  d.String(),
			Hijri:      hijriPoint{Year: res.Hijri.Year, Month: res.Hijri.Month, Day: res.HijriDay},
			Confidence: res.Confidence,
		})
		if !v.Stable(res.Hijri) {
			allConf = false
		}
	}
	return
}

// ---- Overrides --------------------------------------------------------------

func (s *Server) handleOverrides(w http.ResponseWriter, r *http.Request) {
	writeJSONBytes(w, r, s.resolver.Raw(), cacheShort)
}

// ---- Helpers ----------------------------------------------------------------

func boundingAnchorsFrom(res hijri.Result) boundingAnchors {
	before := &anchorRef{
		Hijri:     hijriMonthRef{Year: res.Before.Hijri.Year, Month: res.Before.Hijri.Month},
		Gregorian: res.Before.Start.String(),
	}
	var after *anchorRef
	if res.After != nil {
		after = &anchorRef{
			Hijri:     hijriMonthRef{Year: res.After.Hijri.Year, Month: res.After.Hijri.Month},
			Gregorian: res.After.Start.String(),
		}
	}
	return boundingAnchors{Before: before, After: after}
}

func minConfidence(a, b overrides.Confidence) overrides.Confidence {
	if a < b {
		return a
	}
	return b
}
