package util

import "testing"

func TestNormalizePhoneKZ(t *testing.T) {
	ok := map[string]string{
		"+77011234567":          "+77011234567",
		"+7 701 123 45 67":      "+77011234567",
		"8 (701) 123-45-67":     "+77011234567",
		"87011234567":           "+77011234567",
		"77011234567":           "+77011234567",
		"7011234567":            "+77011234567",
		"  +7 (727) 250.00.00 ": "+77272500000", // Almaty landline: also +7 7XX
	}
	for in, want := range ok {
		if got, valid := NormalizePhoneKZ(in); !valid || got != want {
			t.Errorf("%q → %q, %v; want %q", in, got, valid, want)
		}
	}

	bad := []string{
		"", "+", "123", "701123456", // too short
		"+770112345678",     // too long
		"+79161234567",      // Russia (+7 9XX)
		"89161234567",       // Russia written with 8
		"+87011234567",      // "+8" is not a country code here
		"+7 701 ABC 45 67",  // letters
		"7011234567 доб. 5", // extension: not a mobile number
		"6011234567",        // 10 digits that don't start with 7
	}
	for _, in := range bad {
		if got, valid := NormalizePhoneKZ(in); valid {
			t.Errorf("%q must be refused, got %q", in, got)
		}
	}
}

func TestFormatPhone(t *testing.T) {
	if got := FormatPhone("+77011234567"); got != "+7 701 123 45 67" {
		t.Errorf("got %q", got)
	}
	if got := FormatPhone("not a phone"); got != "not a phone" {
		t.Errorf("unknown values must stay as they are, got %q", got)
	}
}
