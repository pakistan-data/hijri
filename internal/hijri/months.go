package hijri

// MonthNameVariants returns common Latin-script spellings of a Hijri month
// (1-12) as used by Pakistani and Arab media. The watcher matches them
// case-insensitively, with spaces and hyphens interchangeable (and, because
// the separators are optional, with no separator at all). Matching is cheap,
// so this list can be generous; do not turn it into search queries (see
// MonthQueryNames).
func MonthNameVariants(month int) []string {
	switch month {
	case 1:
		return []string{"Muharram", "Muharram ul Haram", "Moharram"}
	case 2:
		return []string{"Safar", "Safar ul Muzaffar"}
	case 3:
		return []string{"Rabi ul Awwal", "Rabi ul Awal", "Rabi al-Awwal", "Rabi al-Awal"}
	case 4:
		return []string{"Rabi ul Sani", "Rabi us Sani", "Rabi al-Thani", "Rabi ul Akhir", "Rabi ul Thani", "Rabi al-Akhir"}
	case 5:
		return []string{"Jamadi ul Awwal", "Jamadi ul Awal", "Jumada al-Awwal", "Jumada ul Awwal", "Jumada al-Ula", "Jumada al-Awal",
			"Jumadi ul Awwal", "Jumadi ul Awal", "Jumadi al-Awwal", "Jumadi al-Awal", "Jumada ul Ula", "Jamadi ul Ula"}
	case 6:
		return []string{"Jamadi ul Sani", "Jamadi us Sani", "Jamadi ul Thani", "Jamadi al Thani", "Jumada al-Thani", "Jumada al-Akhirah", "Jamadi ul Akhir",
			"Jumada al-Akhir", "Jumada ul Akhir", "Jumada al-Thaniyah", "Jumada al-Thaniya",
			"Jumada al-Akhira", "Jumada ul Thani", "Jumadi ul Sani", "Jumadi us Sani", "Jumadi ul Thani", "Jumadi al-Thani", "Jamadu Sani",
			"Jumada ul Sani", "Jumada us Sani"}
	case 7:
		return []string{"Rajab", "Rajab al-Murajjab", "Rajab ul Murajjab"}
	case 8:
		return []string{"Shaban", "Shaaban", "Shabaan", "Shabban"}
	case 9:
		return []string{"Ramadan", "Ramazan", "Ramzan", "Ramadhan"}
	case 10:
		return []string{"Shawwal", "Shawal", "Eid ul Fitr", "Eid al-Fitr"}
	case 11:
		return []string{"Dhul Qadah", "Zilqad", "Ziqad", "Ziqaad", "Zilqaad", "Zeeqad", "Zil Qad", "Zil Qadah", "Zi Qad", "Dhu al-Qadah",
			"Zil Qada", "Zul Qad", "Zul Qadah", "Zul Qada", "Dhul Qada", "Dhu al-Qada"}
	case 12:
		return []string{"Dhul Hijjah", "Dhul Hajj", "Zil Hajj", "Zilhaj", "Zul Hijjah", "Zil Hijjah", "Dhu al-Hijjah", "Eid ul Adha", "Eid al-Adha", "Eid ul Azha", "Eid al-Azha", "Zil Haj",
			"Zil Hijja", "Zul Hijja", "Zul Hajj", "Dhul Hijja", "Dhu al-Hijja"}
	default:
		return nil
	}
}

// MonthQueryNames returns the few spellings the watcher sends to Google News,
// one request each. Every name must also be matched by MonthNameVariants
// (TestMonthQueryNamesAreMatchable). The Ruet-e-Hilal committee query runs
// regardless, so an unusual spelling is still found there; keep this list
// short, because Google may answer 429 to a long burst from a CI runner.
func MonthQueryNames(month int) []string {
	switch month {
	case 1:
		return []string{"Muharram"}
	case 2:
		return []string{"Safar"}
	case 3:
		return []string{"Rabi ul Awwal", "Rabi ul Awal"}
	case 4:
		return []string{"Rabi ul Sani", "Rabi ul Thani"}
	case 5:
		return []string{"Jamadi ul Awwal", "Jumada al-Awwal"}
	case 6:
		return []string{"Jamadi ul Sani", "Jamadi ul Thani", "Jumada al-Thani"}
	case 7:
		return []string{"Rajab"}
	case 8:
		return []string{"Shaban"}
	case 9:
		return []string{"Ramazan", "Ramzan", "Ramadan"}
	case 10:
		return []string{"Shawwal", "Eid ul Fitr"}
	case 11:
		return []string{"Zilqad", "Ziqad", "Dhul Qadah"}
	case 12:
		return []string{"Zil Hajj", "Dhul Hijjah", "Eid ul Adha"}
	default:
		return nil
	}
}
