package errorreport_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

type customExpectedError struct{}

func (customExpectedError) Error() string       { return "custom user validation problem" }
func (customExpectedError) ExpectedError() bool { return true }

type timeoutNetError struct{}

func (timeoutNetError) Error() string   { return "network timed out" }
func (timeoutNetError) Timeout() bool   { return true }
func (timeoutNetError) Temporary() bool { return true }

func TestIsExpected(t *testing.T) {
	t.Parallel()

	if errorreport.IsExpected(nil) {
		t.Fatal("IsExpected(nil) = true, want false")
	}
	if errorreport.MarkExpected(nil) != nil {
		t.Fatal("MarkExpected(nil) != nil")
	}

	baseErr := errors.New("custom sentinel")
	marked := errorreport.MarkExpected(baseErr)
	if !errorreport.IsExpected(marked) {
		t.Fatal("IsExpected(MarkExpected(err)) = false, want true")
	}
	if !errors.Is(marked, baseErr) {
		t.Fatal("MarkExpected broke errors.Is matching on underlying error")
	}
	if !errors.Is(marked, errorreport.ErrExpected) {
		t.Fatal("MarkExpected did not match ErrExpected")
	}

	expectedCases := []struct {
		name string
		err  error
	}{
		{"context canceled", fmt.Errorf("job aborted: %w", context.Canceled)},
		{"context deadline exceeded", fmt.Errorf("request: %w", context.DeadlineExceeded)},
		{"marked expected", errorreport.MarkExpected(errors.New("quota exceeded"))},
		{"custom interface", customExpectedError{}},
		{"validation failed", errors.New("validation failed: width must be positive")},
		{"invalid input", errors.New("invalid input: missing source file")},
		{"unsupported format", errors.New("unsupported format: .xyz")},
		{"wrong password", errors.New("cannot decrypt pdf: wrong password")},
		{"incorrect password", errors.New("incorrect password supplied")},
		{"dns error", &net.DNSError{Err: "no such host", Name: "example.invalid"}},
		{"dial op error", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("refused")}},
		{"net timeout", timeoutNetError{}},
		{
			"connection refused text",
			errors.New("connectex: no connection could be made because the target machine actively refused it"),
		},
		{"offline message", errors.New("device appears to be offline")},
	}

	for _, tc := range expectedCases {
		t.Run("expected/"+tc.name, func(t *testing.T) {
			t.Parallel()
			if !errorreport.IsExpected(tc.err) {
				t.Fatalf("IsExpected(%v) = false, want true", tc.err)
			}
		})
	}

	unexpectedCases := []struct {
		name string
		err  error
	}{
		{"nil pointer", errors.New("runtime error: invalid memory address or nil pointer dereference")},
		{"sql closed", errors.New("sql: database is closed")},
		{"ffmpeg crash", errors.New("ffmpeg exited with status 139 (SIGSEGV)")},
		{"internal invariant", errors.New("unexpected state transition in worker pool")},
	}

	for _, tc := range unexpectedCases {
		t.Run("unexpected/"+tc.name, func(t *testing.T) {
			t.Parallel()
			if errorreport.IsExpected(tc.err) {
				t.Fatalf("IsExpected(%v) = true, want false", tc.err)
			}
		})
	}
}
