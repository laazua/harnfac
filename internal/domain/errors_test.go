package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestErrorCodes(t *testing.T) {
	tests := []struct {
		code      Code
		exit      int
		retryable bool
	}{
		{CodeInvalidInput, 2, false},
		{CodeContractViolation, 3, false},
		{CodeValidationFailed, 4, false},
		{CodeLLMFailure, 5, true},
		{CodeIOFailure, 6, true},
		{CodeApprovalRequired, 7, false},
		{Code("unknown"), 1, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.code), func(t *testing.T) {
			if got := tt.code.ExitCode(); got != tt.exit {
				t.Fatalf("ExitCode() = %d, want %d", got, tt.exit)
			}
			if got := tt.code.Retryable(); got != tt.retryable {
				t.Fatalf("Retryable() = %v, want %v", got, tt.retryable)
			}
		})
	}
}

func TestErrorFormattingAndWrapping(t *testing.T) {
	base := errors.New("disk full")
	err := WrapError(CodeIOFailure, "write package", base)
	if !errors.Is(err, base) {
		t.Fatal("wrapped error does not unwrap to base")
	}
	if got := CodeOf(err); got != CodeIOFailure {
		t.Fatalf("CodeOf() = %q, want %q", got, CodeIOFailure)
	}
	if got := err.Error(); !strings.Contains(got, "io_failure: write package: disk full") {
		t.Fatalf("unexpected error string: %q", got)
	}
	if got := err.Unwrap(); got != base {
		t.Fatalf("Unwrap() = %v, want %v", got, base)
	}
}

func TestErrorDetailsAreImmutable(t *testing.T) {
	original := NewError(CodeInvalidInput, "bad input")
	withDetail := original.WithDetail("field", "goal")
	if original.Details != nil {
		t.Fatal("WithDetail mutated the original error")
	}
	if withDetail.Details["field"] != "goal" {
		t.Fatalf("detail not set: %#v", withDetail.Details)
	}
	if got := CodeOf(withDetail); got != CodeInvalidInput {
		t.Fatalf("CodeOf() = %q, want %q", got, CodeInvalidInput)
	}
}

func TestNilError(t *testing.T) {
	var err *Error
	if got := err.Error(); got != "" {
		t.Fatalf("nil Error() = %q, want empty", got)
	}
	if got := err.Unwrap(); got != nil {
		t.Fatalf("nil Unwrap() = %v, want nil", got)
	}
	if got := err.WithDetail("k", "v"); got != nil {
		t.Fatalf("nil WithDetail() = %v, want nil", got)
	}
}

func TestErrorf(t *testing.T) {
	err := Errorf(CodeValidationFailed, "score %d", 42)
	if got := CodeOf(err); got != CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q", got, CodeValidationFailed)
	}
	if got := err.Error(); got != "validation_failed: score 42" {
		t.Fatalf("unexpected error string: %q", got)
	}
}

func TestCodeOfForeignError(t *testing.T) {
	if got := CodeOf(errors.New("plain")); got != "" {
		t.Fatalf("CodeOf() = %q, want empty", got)
	}
	if got := CodeOf(nil); got != "" {
		t.Fatalf("CodeOf(nil) = %q, want empty", got)
	}
}
