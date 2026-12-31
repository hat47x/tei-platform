package main

import (
	"errors"
	"fmt"
	"testing"

	"tei/internal/driver"
)

// A lookup with no row, or too many, is an answer about the subject (exit 1);
// any other failed read gave no answer (exit 2, #6961).
func TestViewReadFailureCodeAndExit(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
		exit int
	}{
		{errors.New("PostgreSQL connection failed"), "VIEW_EXECUTION_FAILED", 2},
		{fmt.Errorf("cardinality: %w", driver.ContractQueryCardinalityError{Rows: 0}), "SUBJECT_NOT_FOUND", 1},
		{fmt.Errorf("cardinality: %w", driver.ContractQueryCardinalityError{Rows: 2}), "SUBJECT_AMBIGUOUS", 1},
	} {
		code := viewReadFailureCode(c.err)
		if code != c.code || envelopeExitCode(code) != c.exit {
			t.Errorf("%v: code=%s exit=%d, want %s %d", c.err, code, envelopeExitCode(code), c.code, c.exit)
		}
	}
}
