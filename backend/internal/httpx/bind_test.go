package httpx

import (
	"errors"
	"testing"
)

func TestPasswordProblem(t *testing.T) {
	for pw, ok := range map[string]bool{
		"short1":                 false,
		"abcdefgh":               false, // no digit
		"12345678":               false, // no letter
		"Demo@12345":             true,
		"longpassword9":          true,
		string(make([]byte, 73)): false,
	} {
		if got := PasswordProblem(pw) == ""; got != ok {
			t.Errorf("PasswordProblem(%q) ok=%v, want %v", pw, got, ok)
		}
	}
}

func TestValidateReturnsFieldDetails(t *testing.T) {
	in := struct {
		Email    string `json:"email" validate:"required,email"`
		Password string `json:"password" validate:"required,password"`
	}{Email: "not-an-email", Password: "weak"}

	err := Validate(&in)
	var e *Error
	if !errors.As(err, &e) || e.Code != "validation_error" {
		t.Fatalf("want validation_error, got %v", err)
	}
	if e.Details["email"] == nil || e.Details["password"] == nil {
		t.Fatalf("want details for email and password keyed by json name, got %v", e.Details)
	}
}
