package hijri

import "testing"

func TestHijriToJDN(t *testing.T) {
	cases := []struct {
		y, m, d int
		jdn     int
	}{
		{1, 1, 1, 1948440},    // 1 Muharram 1 AH (Type II epoch, civil JDN)
		{1443, 1, 1, 2459437}, // = 2021-08-10 (tabular)
		{1444, 1, 1, 2459791}, // = 2022-07-30 (tabular)
		{1445, 1, 1, 2460145}, // = 2023-07-19 (tabular)
		{1448, 6, 1, 2461357}, // = 2026-11-12 (tabular)
		{1450, 1, 1, 2461917}, // = 2028-05-25 (tabular)
	}
	for _, c := range cases {
		if got := HijriToJDN(c.y, c.m, c.d); got != c.jdn {
			t.Errorf("HijriToJDN(%d, %d, %d) = %d, want %d", c.y, c.m, c.d, got, c.jdn)
		}
		gy, gm, gd := JDNToHijri(c.jdn)
		if gy != c.y || gm != c.m || gd != c.d {
			t.Errorf("JDNToHijri(%d) = (%d, %d, %d), want (%d, %d, %d)",
				c.jdn, gy, gm, gd, c.y, c.m, c.d)
		}
	}
}

func FuzzHijriRoundTrip(f *testing.F) {
	f.Add(1948440) // 1-1-1
	f.Add(2461357) // 1448-6-1
	f.Add(2461917) // 1450-1-1
	f.Fuzz(func(t *testing.T, jdn int) {
		if jdn < 1948440 || jdn > 2488434 {
			t.Skip()
		}
		y, m, d := JDNToHijri(jdn)
		if got := HijriToJDN(y, m, d); got != jdn {
			t.Errorf("round-trip failed for JDN %d → (%d,%d,%d) → %d", jdn, y, m, d, got)
		}
	})
}
