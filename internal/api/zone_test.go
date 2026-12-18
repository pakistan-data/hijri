package api

import "testing"

func TestLoadLocationRejectsHostZoneAliases(t *testing.T) {
	for _, name := range []string{"Local", "localtime", "posixrules", "Factory", "posix/Asia/Karachi", "right/Asia/Karachi"} {
		if _, err := loadLocation(name); err == nil {
			t.Errorf("loadLocation(%q) succeeded, want an error", name)
		}
	}
}
