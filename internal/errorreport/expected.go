package errorreport

import (
	"context"
	"errors"
	"net"
	"strings"
)

// ErrExpected is a sentinel error indicating an expected user or environment
// condition that must not be recorded as a bug report.
var ErrExpected = errors.New("expected error")

type expectedError struct {
	err error
}

func (e *expectedError) Error() string {
	return e.err.Error()
}

func (e *expectedError) Unwrap() error {
	return e.err
}

func (e *expectedError) Is(target error) bool {
	return target == ErrExpected
}

// MarkExpected wraps err so IsExpected returns true while preserving errors.Is
// and errors.As matching against the underlying error. If err is nil, it returns nil.
func MarkExpected(err error) error {
	if err == nil {
		return nil
	}
	return &expectedError{err: err}
}

type expectedChecker interface {
	error
	ExpectedError() bool
}

var expectedMessageSubstrings = []string{
	// User input and validation failures.
	"validation failed",
	"invalid input",
	"invalid argument",
	"unsupported format",
	"unsupported file",
	"file too large",
	"invalid file",
	// Authentication and wrong password failures.
	"wrong password",
	"incorrect password",
	"invalid password",
	"bad password",
	"password required",
	"password is incorrect",
	// Offline, DNS, and connection-refused conditions.
	"connection refused",
	"actively refused",
	"no such host",
	"network is unreachable",
	"host is unreachable",
	"no route to host",
	"connection reset by peer",
	"i/o timeout",
	"temporary failure in name resolution",
	"name or service not known",
	"offline",
}

// IsExpected reports whether err represents a normal user, cancellation,
// validation, credential, or offline-network condition that should not be
// filed as an unexpected bug report.
func IsExpected(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrExpected) {
		return true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	if checker, ok := errors.AsType[expectedChecker](err); ok && checker.ExpectedError() {
		return true
	}

	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return true
	}

	if opErr, ok := errors.AsType[*net.OpError](err); ok && opErr.Op == "dial" {
		return true
	}

	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return true
	}

	lower := strings.ToLower(err.Error())
	for _, needle := range expectedMessageSubstrings {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}
