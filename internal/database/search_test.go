package database

import "testing"

func TestNameKey(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"":                "",
		"Holiday.PNG":     "holiday.png",
		"Été à la plage":  "ete a la plage",
		"E\u0301te\u0301": "ete", // the same letters, written with separate accents
		"ＦＩＬＥ １":          "file 1",
		"Straße":          "strasse",
		"ΟΔΟΣ":            "οδοσ",
		"ガンダム":            "ガンダム", // these marks make other letters, so they stay
		"100%_done":       "100%_done",
	} {
		if got := nameKey(name); got != want {
			t.Errorf("nameKey(%q) = %q; want %q", name, got, want)
		}
	}
}
