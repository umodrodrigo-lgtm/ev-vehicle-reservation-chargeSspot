package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

var validate = newValidator()

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Report JSON field names in error details.
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name := strings.SplitN(f.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return f.Name
		}
		return name
	})
	_ = v.RegisterValidation("password", func(fl validator.FieldLevel) bool {
		return PasswordProblem(fl.Field().String()) == ""
	})
	_ = v.RegisterValidation("e164", func(fl validator.FieldLevel) bool {
		return e164.MatchString(fl.Field().String())
	})
	return v
}

// Validator exposes the shared validator (for services validating non-JSON input).
func Validator() *validator.Validate { return validate }

// PasswordProblem returns a human message if pw breaks the password policy, else "".
// Policy: 8–72 bytes (bcrypt limit), at least one letter and one digit.
func PasswordProblem(pw string) string {
	if len(pw) < 8 {
		return "Use at least 8 characters."
	}
	if len(pw) > 72 {
		return "Use at most 72 characters."
	}
	var letter, digit bool
	for _, r := range pw {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if !letter || !digit {
		return "Include at least one letter and one number."
	}
	return ""
}

// BindJSON decodes the request body into dst and validates `validate` struct tags.
// Errors come back as *Error with per-field details, keyed by JSON field name.
func BindJSON(c *gin.Context, dst any) error {
	dec := json.NewDecoder(c.Request.Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return BadRequest("Request body is required.")
		}
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return Validation(map[string]any{typeErr.Field: "Has the wrong type."})
		}
		return BadRequest("Request body is not valid JSON.")
	}
	return Validate(dst)
}

// Validate runs struct validation and converts failures into a validation *Error.
func Validate(dst any) error {
	err := validate.Struct(dst)
	if err == nil {
		return nil
	}
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return err
	}
	details := make(map[string]any, len(verrs))
	for _, fe := range verrs {
		field := fe.Namespace()
		if i := strings.IndexByte(field, '.'); i >= 0 {
			field = field[i+1:]
		}
		details[field] = message(fe)
	}
	return Validation(details)
}

func message(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required", "required_without":
		return "This field is required."
	case "email":
		return "Enter a valid email address."
	case "e164":
		return "Enter a valid phone number, e.g. +94771234567."
	case "password":
		if p := PasswordProblem(fe.Value().(string)); p != "" {
			return p
		}
		return "Password does not meet the policy."
	case "min":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("Use at least %s characters.", fe.Param())
		}
		return "Must be at least " + fe.Param() + "."
	case "max":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("Use at most %s characters.", fe.Param())
		}
		return "Must be at most " + fe.Param() + "."
	case "oneof":
		return "Must be one of: " + strings.ReplaceAll(fe.Param(), " ", ", ") + "."
	case "uuid", "uuid4":
		return "Must be a valid id."
	case "gte":
		return "Must be at least " + fe.Param() + "."
	case "lte":
		return "Must be at most " + fe.Param() + "."
	default:
		return "Is invalid (" + fe.Tag() + ")."
	}
}

// Page is the pagination input for list endpoints: ?page=1&page_size=20.
type Page struct {
	Page     int
	PageSize int
}

func (p Page) Limit() int64  { return int64(p.PageSize) }
func (p Page) Offset() int64 { return int64((p.Page - 1) * p.PageSize) }

// ParsePage reads page/page_size query params with sane bounds (default 20, max 100).
func ParsePage(c *gin.Context) Page { return ParsePageMax(c, 100) }

// ParsePageMax is ParsePage with a different largest page size (e.g. the station map).
func ParsePageMax(c *gin.Context, maxSize int) Page {
	p := Page{Page: 1, PageSize: 20}
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		p.Page = v
	}
	if v, err := strconv.Atoi(c.Query("page_size")); err == nil && v > 0 {
		p.PageSize = min(v, maxSize)
	}
	return p
}

// List is the standard paginated response body.
type List[T any] struct {
	Data       []T   `json:"data"`
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalItems int64 `json:"total_items"`
	TotalPages int64 `json:"total_pages"`
}

func NewList[T any](data []T, p Page, total int64) List[T] {
	if data == nil {
		data = []T{}
	}
	pages := (total + int64(p.PageSize) - 1) / int64(p.PageSize)
	return List[T]{Data: data, Page: p.Page, PageSize: p.PageSize, TotalItems: total, TotalPages: pages}
}

// ParamUUID parses a path parameter as a UUID; a malformed id fails the request with 404.
func ParamUUID(c *gin.Context, name, what string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		Fail(c, NotFound(what))
		return uuid.Nil, false
	}
	return id, true
}
