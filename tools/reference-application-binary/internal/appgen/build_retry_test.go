package appgen

import (
	"errors"
	"testing"
	"time"
)

// retryOutput is the retry rule itself, separated from the go command so it can
// be tested without a network or a Go toolchain. These cases pin the rule:
// success stops early, a bounded number of failures is retried, and the last
// failure's output is returned so a real error stays diagnosable.

func TestRetryOutputStopsAfterSuccess(t *testing.T) {
	calls := 0
	out, err := retryOutput(3, 0, func() ([]byte, error) {
		calls++
		return []byte("ok"), nil
	})
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if string(out) != "ok" {
		t.Fatalf("out = %q, want ok", out)
	}
}

func TestRetryOutputRetriesTransientFailures(t *testing.T) {
	calls := 0
	out, err := retryOutput(3, 0, func() ([]byte, error) {
		calls++
		if calls < 3 {
			return []byte("tls handshake timeout"), errors.New("temporary")
		}
		return []byte("resolved"), nil
	})
	if err != nil {
		t.Fatalf("err = %v, want nil after the third attempt", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
	if string(out) != "resolved" {
		t.Fatalf("out = %q, want resolved", out)
	}
}

func TestRetryOutputReturnsTheLastFailure(t *testing.T) {
	calls := 0
	out, err := retryOutput(3, 0, func() ([]byte, error) {
		calls++
		return []byte("no such module"), errors.New("genuine")
	})
	if err == nil {
		t.Fatal("a persistent failure was reported as success")
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
	if string(out) != "no such module" {
		t.Fatalf("out = %q, want the last attempt's output", out)
	}
}

func TestRetryOutputTreatsNonPositiveAttemptsAsOne(t *testing.T) {
	calls := 0
	retryOutput(0, time.Millisecond, func() ([]byte, error) {
		calls++
		return nil, errors.New("fail")
	})
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}
