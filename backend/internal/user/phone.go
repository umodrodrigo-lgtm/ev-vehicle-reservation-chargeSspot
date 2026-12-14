package user

import (
	"errors"
	"regexp"
	"strings"
)

var (
	nonDigits = regexp.MustCompile(`[\s\-().]`)
	e164      = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
)

var ErrInvalidPhone = errors.New("invalid phone number")

// NormalizePhone converts common Sri Lankan and international formats to E.164.
//
//	"077 123 4567"  -> "+94771234567"
//	"0094771234567" -> "+94771234567"
//	"+94 77-123-4567" -> "+94771234567"
func NormalizePhone(in string) (string, error) {
	s := nonDigits.ReplaceAllString(strings.TrimSpace(in), "")
	switch {
	case s == "":
		return "", ErrInvalidPhone
	case strings.HasPrefix(s, "+"):
	case strings.HasPrefix(s, "00"):
		s = "+" + s[2:]
	case strings.HasPrefix(s, "0") && len(s) == 10: // local Sri Lankan number
		s = "+94" + s[1:]
	case strings.HasPrefix(s, "94") && len(s) == 11:
		s = "+" + s
	default:
		return "", ErrInvalidPhone
	}
	if !e164.MatchString(s) {
		return "", ErrInvalidPhone
	}
	return s, nil
}
