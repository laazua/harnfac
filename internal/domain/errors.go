package domain

import (
	"errors"
	"fmt"
)

// Code is a stable error category shared by the CLI and all modules.
type Code string

const (
	CodeInvalidInput      Code = "invalid_input"
	CodeContractViolation Code = "contract_violation"
	CodeValidationFailed  Code = "validation_failed"
	CodeLLMFailure        Code = "llm_failure"
	CodeIOFailure         Code = "io_failure"
	CodeApprovalRequired  Code = "approval_required"
)

// ExitCode maps an error category to the documented CLI exit code.
func (c Code) ExitCode() int {
	switch c {
	case CodeInvalidInput:
		return 2
	case CodeContractViolation:
		return 3
	case CodeValidationFailed:
		return 4
	case CodeLLMFailure:
		return 5
	case CodeIOFailure:
		return 6
	case CodeApprovalRequired:
		return 7
	default:
		return 1
	}
}

// Retryable reports whether the category is safe to retry.
func (c Code) Retryable() bool {
	return c == CodeLLMFailure || c == CodeIOFailure
}

// Error is the domain error type. It keeps a stable code and a user-readable
// message while preserving the underlying cause for errors.Is/As.
type Error struct {
	Code    Code
	Message string
	Details map[string]string
	Err     error
}

// NewError creates a domain error with a stable code.
func NewError(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Errorf creates a formatted domain error with a stable code.
func Errorf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// WrapError adds a stable code and message around an existing error.
func WrapError(code Code, message string, err error) *Error {
	return &Error{Code: code, Message: message, Err: err}
}

// Error implements error.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
}

// Unwrap supports errors.Is and errors.As.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// WithDetail returns a copy with one detail key added. It never mutates the
// receiver, so errors can be safely shared.
func (e *Error) WithDetail(key, value string) *Error {
	if e == nil {
		return nil
	}
	details := make(map[string]string, len(e.Details)+1)
	for k, v := range e.Details {
		details[k] = v
	}
	details[key] = value
	return &Error{Code: e.Code, Message: e.Message, Details: details, Err: e.Err}
}

// CodeOf returns the stable code of err, or an empty code for foreign errors.
func CodeOf(err error) Code {
	var domainErr *Error
	if errors.As(err, &domainErr) {
		return domainErr.Code
	}
	return ""
}
