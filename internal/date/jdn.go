package date

// ToJDN returns the Julian Day Number for d, using the proleptic Gregorian
// calendar. The result is a civil JDN (integer), matching the convention
// that the day runs midnight-to-midnight.
func (d Date) ToJDN() int {
	y, m := d.Year, d.Month
	a := (14 - m) / 12
	y += 4800 - a
	m += 12*a - 3
	return d.Day + (153*m+2)/5 + 365*y + y/4 - y/100 + y/400 - 32045
}

// FromJDN returns the Gregorian civil date corresponding to jdn, using the
// proleptic Gregorian calendar. The result is the inverse of ToJDN.
func FromJDN(jdn int) Date {
	l := jdn + 68569
	n := (4 * l) / 146097
	l = l - (146097*n+3)/4
	i := (4000 * (l + 1)) / 1461001
	l = l - (1461*i)/4 + 31
	j := (80 * l) / 2447
	day := l - (2447*j)/80
	l = j / 11
	month := j + 2 - 12*l
	year := 100*(n-49) + i + l
	return Date{Year: year, Month: month, Day: day}
}

// AddDays returns the date n days after d. A negative n returns an earlier
// date.
func (d Date) AddDays(n int) Date {
	return FromJDN(d.ToJDN() + n)
}
