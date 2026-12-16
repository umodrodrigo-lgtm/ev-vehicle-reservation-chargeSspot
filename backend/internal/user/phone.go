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

var sriLankanMobile = regexp.MustCompile(`^\+947[0-9]{8}$`)

// IsSriLankanMobile reports whether an E.164 number is a Sri Lankan mobile (+947XXXXXXXX),
// the only numbers the verification call can reach.
func IsSriLankanMobile(e164 string) bool { return sriLankanMobile.MatchString(e164) }

// NormalizeMobile is NormalizePhone restricted to Sri Lankan mobiles.
func NormalizeMobile(in string) (string, error) {
	p, err := NormalizePhone(in)
	if err != nil || !IsSriLankanMobile(p) {
		return "", ErrInvalidPhone
	}
	return p, nil
}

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
