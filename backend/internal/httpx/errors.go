// Package httpx holds the shared HTTP conventions: the error envelope
// {"error":{"code","message","details"}}, JSON binding + validation and pagination.
package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Error is an application error that maps to an HTTP response.
type Error struct {
	Status  int            `json:"-"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.cause }

// WithDetails returns a copy with details attached.
func (e *Error) WithDetails(d map[string]any) *Error {
	c := *e
	c.Details = d
	return &c
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func Wrap(err error, status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message, cause: err}
}

func BadRequest(message string) *Error { return New(http.StatusBadRequest, "bad_request", message) }
func Unauthorized(message string) *Error {
	return New(http.StatusUnauthorized, "unauthorized", message)
}
func Forbidden(message string) *Error { return New(http.StatusForbidden, "forbidden", message) }
func NotFound(what string) *Error {
	return New(http.StatusNotFound, "not_found", what+" not found")
}
func Conflict(code, message string) *Error { return New(http.StatusConflict, code, message) }
func Validation(details map[string]any) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validation_error",
		Message: "Some fields are invalid.", Details: details}
}

// Fail writes err as the standard error envelope and aborts the request.
// Unknown errors become 500 without leaking internals.
func Fail(c *gin.Context, err error) {
	var appErr *Error
	if !errors.As(err, &appErr) {
		slog.ErrorContext(c.Request.Context(), "unhandled error",
			"err", err, "path", c.FullPath(), "request_id", c.GetString(RequestIDKey))
		appErr = New(http.StatusInternalServerError, "internal_error", "Something went wrong. Please try again.")
	} else if appErr.Status >= 500 {
		slog.ErrorContext(c.Request.Context(), "server error", "err", appErr, "path", c.FullPath())
	}
	c.AbortWithStatusJSON(appErr.Status, gin.H{"error": appErr})
}

// RequestIDKey is the gin context key holding the request id.
const RequestIDKey = "request_id"
