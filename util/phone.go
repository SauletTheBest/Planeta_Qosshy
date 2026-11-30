package util

import "strings"

// NormalizePhoneKZ turns a Kazakhstan phone number the way people type it into one form,
// E.164 "+77011234567", so the same number is always stored (and searched) the same way:
//
//	"8 (701) 123-45-67", "+7 701 123 4567", "87011234567", "7011234567" → "+77011234567"
//
// Spaces, dashes, dots and brackets are decoration; anything else (letters) is refused.
// Kazakhstan numbers are +7 7XX…; +7 9XX… is Russia, so it is refused too.
func NormalizePhoneKZ(s string) (string, bool) {
	s = strings.TrimSpace(s)
	plus := strings.HasPrefix(s, "+")
	if plus {
		s = s[1:]
	}
	digits := make([]byte, 0, 11)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			digits = append(digits, c)
		case c == ' ' || c == '-' || c == '.' || c == '(' || c == ')':
		default:
			return "", false
		}
	}

	switch {
	case plus && len(digits) == 11 && digits[0] == '7': // +7 701 …
		digits = digits[1:]
	case !plus && len(digits) == 11 && (digits[0] == '8' || digits[0] == '7'): // 8 701 … or 7 701 …
		digits = digits[1:]
	case !plus && len(digits) == 10: // 701 …
	default:
		return "", false
	}
	if digits[0] != '7' {
		return "", false
	}
	return "+7" + string(digits), true
}

// FormatPhone shows a normalized number to people: "+77011234567" → "+7 701 123 45 67".
// Anything else is returned unchanged.
func FormatPhone(p string) string {
	if len(p) != 12 || !strings.HasPrefix(p, "+7") {
		return p
	}
	return "+7 " + p[2:5] + " " + p[5:8] + " " + p[8:10] + " " + p[10:12]
}
