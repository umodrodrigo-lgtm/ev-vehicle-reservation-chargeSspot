package user

import "testing"

func TestNormalizePhone(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"0771234567", "+94771234567", true},
		{"077 123 4567", "+94771234567", true},
		{"+94 77-123-4567", "+94771234567", true},
		{"0094771234567", "+94771234567", true},
		{"94771234567", "+94771234567", true},
		{"+447911123456", "+447911123456", true},
		{"", "", false},
		{"12345", "", false},
		{"+0123456789", "", false},
		{"abc", "", false},
	}
	for _, tc := range cases {
		got, err := NormalizePhone(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestNormalizeMobile(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"0771234567", "+94771234567", true},
		{"+94 70 123 4567", "+94701234567", true},
		{"0112345678", "", false},    // Sri Lankan landline
		{"+447911123456", "", false}, // not Sri Lankan
		{"+9477123456", "", false},   // too short
		{"", "", false},
	}
	for _, tc := range cases {
		got, err := NormalizeMobile(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("NormalizeMobile(%q) = %q, %v; want %q ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}
