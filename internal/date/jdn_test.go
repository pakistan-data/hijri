package date

import "testing"

func TestGregorianToJDN(t *testing.T) {
	cases := []struct {
		d   Date
		jdn int
	}{
		{Date{1, 1, 1}, 1721426},      // proleptic Gregorian
		{Date{1582, 10, 15}, 2299161}, // first Gregorian day
		{Date{1900, 1, 1}, 2415021},
		{Date{2000, 1, 1}, 2451545}, // J2000.0 epoch
		{Date{2024, 2, 29}, 2460370},
		{Date{2026, 11, 12}, 2461357},
		{Date{2100, 12, 31}, 2488434}, // not a leap year at the century
	}
	for _, c := range cases {
		if got := c.d.ToJDN(); got != c.jdn {
			t.Errorf("%s.ToJDN() = %d, want %d", c.d, got, c.jdn)
		}
		if got := FromJDN(c.jdn); !got.Equal(c.d) {
			t.Errorf("FromJDN(%d) = %s, want %s", c.jdn, got, c.d)
		}
	}
}

func TestAddDays(t *testing.T) {
	cases := []struct {
		start Date
		delta int
		want  Date
	}{
		{Date{2026, 11, 12}, 1, Date{2026, 11, 13}},
		{Date{2026, 11, 12}, -1, Date{2026, 11, 11}},
		{Date{2024, 2, 28}, 1, Date{2024, 2, 29}},
		{Date{2024, 2, 29}, 1, Date{2024, 3, 1}},
		{Date{2025, 12, 31}, 1, Date{2026, 1, 1}},
		{Date{2026, 1, 1}, -1, Date{2025, 12, 31}},
	}
	for _, c := range cases {
		if got := c.start.AddDays(c.delta); !got.Equal(c.want) {
			t.Errorf("%s.AddDays(%d) = %s, want %s", c.start, c.delta, got, c.want)
		}
	}
}

func TestValid(t *testing.T) {
	cases := []struct {
		d    Date
		want bool
	}{
		{Date{2024, 2, 29}, true},
		{Date{2023, 2, 29}, false},
		{Date{2000, 2, 29}, true},  // 400-rule leap
		{Date{2100, 2, 29}, false}, // 100-rule, not 400
		{Date{2026, 13, 1}, false},
		{Date{2026, 4, 31}, false},
		{Date{2026, 4, 30}, true},
		{Date{0, 1, 1}, false},
		{Date{}, false},
	}
	for _, c := range cases {
		if got := c.d.Valid(); got != c.want {
			t.Errorf("%s.Valid() = %v, want %v", c.d, got, c.want)
		}
	}
}

func FuzzGregorianRoundTrip(f *testing.F) {
	f.Add(1721426)
	f.Add(2451545)
	f.Add(2488434)
	f.Fuzz(func(t *testing.T, jdn int) {
		if jdn < 1721426 || jdn > 2488434 {
			t.Skip()
		}
		d := FromJDN(jdn)
		if got := d.ToJDN(); got != jdn {
			t.Errorf("round-trip failed for JDN %d: got %d", jdn, got)
		}
	})
}
