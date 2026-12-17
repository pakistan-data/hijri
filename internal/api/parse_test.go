package api

import "testing"

func FuzzParseYMD(f *testing.F) {
	f.Add("2026-11-12")
	f.Add("1-1-1")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		y, m, d, err := parseYMD(s)
		if err != nil {
			return
		}
		if y < 0 || y > 9999 || m < 0 || m > 99 || d < 0 || d > 99 {
			t.Fatalf("out-of-bounds result for %q: %d-%d-%d", s, y, m, d)
		}
	})
}
