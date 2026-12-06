package wacli

import "testing"

// The same number paired again comes with another device number and,
// sometimes, without the server: it is still the same number.
func TestPhoneOf(t *testing.T) {
	for in, want := range map[string]string{
		"5511912345678:7@s.whatsapp.net": "5511912345678",
		"5511912345678@s.whatsapp.net":   "5511912345678",
		"5511912345678":                  "5511912345678",
		"+5511912345678":                 "5511912345678",
		"123456789@lid":                  "123456789",
		"":                               "",
		"not a number":                   "",
	} {
		if got := phoneOf(in); got != want {
			t.Errorf("phoneOf(%q) = %q, want %q", in, got, want)
		}
	}
}
