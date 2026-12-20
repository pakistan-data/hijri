// Package date provides a timezone-free civil date type.
//
// A Date is a Gregorian civil date (year, month, day), with no time-of-day
// and no timezone. It is intentionally not time.Time, which models an
// instant and silently carries timezone semantics.
package date

import (
	"fmt"
	"strconv"
)

// Date is a Gregorian calendar date. The zero value is not a valid date;
// use IsZero or Valid to check.
type Date struct {
	Year  int
	Month int
	Day   int
}

// IsZero reports whether d is the zero value.
func (d Date) IsZero() bool {
	return d.Year == 0 && d.Month == 0 && d.Day == 0
}

// Valid reports whether d is a real Gregorian date.
func (d Date) Valid() bool {
	if d.Year < 1 || d.Month < 1 || d.Month > 12 {
		return false
	}
	if d.Day < 1 || d.Day > DaysInMonth(d.Year, d.Month) {
		return false
	}
	return true
}

// Less reports whether d is earlier than other.
func (d Date) Less(other Date) bool {
	if d.Year != other.Year {
		return d.Year < other.Year
	}
	if d.Month != other.Month {
		return d.Month < other.Month
	}
	return d.Day < other.Day
}

// Equal reports whether d and other denote the same civil date.
func (d Date) Equal(other Date) bool {
	return d == other
}

// String formats d as YYYY-MM-DD.
func (d Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Parse parses a date in strict YYYY-MM-DD format.
func Parse(s string) (Date, error) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' ||
		!allDigits(s[0:4]) || !allDigits(s[5:7]) || !allDigits(s[8:10]) {
		return Date{}, fmt.Errorf("invalid date format: %q", s)
	}
	y, errY := strconv.Atoi(s[0:4])
	m, errM := strconv.Atoi(s[5:7])
	d, errD := strconv.Atoi(s[8:10])
	if errY != nil || errM != nil || errD != nil {
		return Date{}, fmt.Errorf("invalid date: %q", s)
	}
	res := Date{Year: y, Month: m, Day: d}
	if !res.Valid() {
		return Date{}, fmt.Errorf("invalid date: %q", s)
	}
	return res, nil
}

// MarshalText implements encoding.TextMarshaler for JSON serialization.
func (d Date) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler for JSON deserialization.
func (d *Date) UnmarshalText(b []byte) error {
	parsed, err := Parse(string(b))
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// DaysInMonth returns the number of days in the given Gregorian month.
func DaysInMonth(year, month int) int {
	switch month {
	case 4, 6, 9, 11:
		return 30
	case 2:
		if isLeapYear(year) {
			return 29
		}
		return 28
	default:
		return 31
	}
}

func isLeapYear(y int) bool {
	return y%4 == 0 && (y%100 != 0 || y%400 == 0)
}
