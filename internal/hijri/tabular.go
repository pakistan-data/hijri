// Package hijri implements conversion between the Gregorian calendar and
// the tabular (Kuwaiti, type II) Islamic calendar.
//
// The tabular calendar is a deterministic approximation. It is the fallback
// used when a month start has not been confirmed by sighting; confirmed
// starts are stored as overrides and take precedence.
package hijri

// HijriToJDN returns the Julian Day Number for the Hijri date (y, m, d)
// using the tabular (Kuwaiti, type II) algorithm. The day runs
// midnight-to-midnight.
func HijriToJDN(y, m, d int) int {
	return (11*y+3)/30 + 354*y + 30*m - (m-1)/2 + d + 1948440 - 385
}

// JDNToHijri returns the Hijri date (y, m, d) for the given Julian Day
// Number using the tabular algorithm. The result is the inverse of
// HijriToJDN.
func JDNToHijri(jdn int) (y, m, d int) {
	l := jdn - 1948440 + 10632
	n := (l - 1) / 10631
	l = l - 10631*n + 354
	j := ((10985-l)/5316)*((50*l)/17719) + (l/5670)*((43*l)/15238)
	l = l - ((30-j)/15)*((17719*j)/50) - (j/16)*((15238*j)/43) + 29
	m = (24 * l) / 709
	d = l - (709*m)/24
	y = 30*n + j - 30
	return
}
