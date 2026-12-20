package date

import "testing"

func TestParseRejectsSigns(t *testing.T) {
	for _, s := range []string{"2026-+1-+5", "-001-01-01", "0000-01-01", "2026-1 -05", "2026-11-1x"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) must fail", s)
		}
	}
}

func FuzzParseCanonical(f *testing.F) {
	f.Add("2026-11-12")
	f.Fuzz(func(t *testing.T, s string) {
		d, err := Parse(s)
		if err != nil {
			return
		}
		if d.String() != s {
			t.Fatalf("Parse(%q).String() = %q, want the same string", s, d.String())
		}
	})
}
