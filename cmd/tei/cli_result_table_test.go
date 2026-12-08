package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"tei/internal/modelref"
)

func TestResultEnvelopeExitCode(t *testing.T) {
	for _, tc := range []struct {
		code string
		want int
	}{
		{"SUBJECT_NOT_FOUND", 1},
		{"SUBJECT_AMBIGUOUS", 1},
		{"SUBJECT_REQUIRED", 2},
		{"INVALID_DIRECTION", 2},
		{"INVALID_DEPTH", 2},
		{"INVALID_LIMIT", 2},
		{"UNKNOWN_CODE", 2},
	} {
		t.Run(tc.code, func(t *testing.T) {
			if got := envelopeExitCode(tc.code); got != tc.want {
				t.Fatalf("envelopeExitCode(%q) = %d, want %d", tc.code, got, tc.want)
			}

			var out bytes.Buffer
			cause := fmt.Errorf("walk: %w", &modelref.TraceError{Code: tc.code, Message: "typed walk failure"})
			exit, err := graphWalkFailure(&out, cause)
			var envelope cliResultEnvelope
			if err != nil || exit != tc.want {
				t.Fatalf("graph exit=%d, want %d, write error=%v", exit, tc.want, err)
			}
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.OK || envelope.Error == nil || envelope.Error.Code != tc.code {
				t.Fatalf("graph rewrote %q: %s", tc.code, out.String())
			}
		})
	}
	t.Run("untyped failure", func(t *testing.T) {
		var out bytes.Buffer
		code, err := graphWalkFailure(&out, errors.New("untyped walk failure"))
		if err != nil || code != 2 {
			t.Fatalf("graph exit=%d, want 2, write error=%v", code, err)
		}
		var envelope cliResultEnvelope
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		if envelope.OK || envelope.Error == nil || envelope.Error.Code != "WORKSPACE_LOAD_FAILED" {
			t.Fatalf("untyped failure = %s", out.String())
		}
	})
}
