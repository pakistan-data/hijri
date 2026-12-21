package api

import "testing"

func TestLoadLocationRejectsHostZoneAliases(t *testing.T) {
	for _, name := range []string{"Local", "localtime", "posixrules", "Factory", "posix/Asia/Karachi", "right/Asia/Karachi"} {
		if _, err := loadLocation(name); err == nil {
			t.Errorf("loadLocation(%q) succeeded, want an error", name)
		}
	}
}

func TestPlausibleZoneNameRejectsEmptySegments(t *testing.T) {
	for _, name := range []string{"Asia//Karachi", "Asia///Karachi", "/Asia/Karachi", "Asia/Karachi/"} {
		if plausibleZoneName(name) {
			t.Errorf("plausibleZoneName(%q) = true, want false", name)
		}
	}
	for _, name := range []string{"Asia/Karachi", "Etc/GMT+5", "America/Argentina/Buenos_Aires", "UTC"} {
		if !plausibleZoneName(name) {
			t.Errorf("plausibleZoneName(%q) = false, want true", name)
		}
	}
}
