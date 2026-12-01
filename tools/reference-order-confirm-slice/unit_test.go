package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/failure"
)

func noEnv(string) (string, bool) { return "", false }

func TestOperationContextRequiresBusinessDateAndNeverDefaultsIt(t *testing.T) {
	if _, err := FixOperationContext("", "u1", "cli", "tenant-a"); err == nil || !strings.Contains(err.Error(), "not taken from the clock") {
		t.Fatalf("missing business date must be refused, got %v", err)
	}
	if _, err := FixOperationContext("2026-02-30", "u1", "cli", "tenant-a"); err == nil {
		t.Fatal("an impossible calendar date must be refused")
	}
	if _, err := FixOperationContext("2026-11-24", "", "", ""); err == nil ||
		!strings.Contains(err.Error(), "actor") || !strings.Contains(err.Error(), "entry") || !strings.Contains(err.Error(), "tenant") {
		t.Fatalf("every missing part must be named, got %v", err)
	}
	op, err := FixOperationContext(" 2027-01-01 ", "u1", "cli", "tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	if got := op.View().BusinessDate; got != "2027-01-01" {
		t.Fatalf("business date = %s", got)
	}
}

func TestNumberingDeclarationHasNoDefaultForGapsOrReset(t *testing.T) {
	for _, tc := range []struct{ gaps, reset string }{{"", "yearly"}, {"not-allowed", ""}, {"", ""}} {
		if _, err := resolveOrderNumbering(tc.gaps, tc.reset); err == nil {
			t.Fatalf("gaps=%q reset=%q must be refused: no style set fills business meaning", tc.gaps, tc.reset)
		}
	}
	if _, err := resolveOrderNumbering("sometimes", "yearly"); err == nil {
		t.Fatal("an unknown gaps value must be refused")
	}
	c, err := resolveOrderNumbering("allowed", "monthly")
	if err != nil {
		t.Fatal(err)
	}
	if !c.GapsRequiresOwnTransaction() {
		t.Fatal("gaps: allowed must run the counter in its own commit unit")
	}
}

// The exit code and stderr are projections of the result. Each row is an
// independent expectation of what a shell caller sees.
func TestResultProjection(t *testing.T) {
	accepted := InputAxis{State: InputAccepted}
	cases := []struct {
		name       string
		result     Result
		exit       int
		stderrHas  string
		stderrNone bool
	}{
		{"confirmed", Result{Input: accepted, Execution: ExecutionAxis{State: ExecutionCompleted}, Business: BusinessAxis{State: BusinessConfirmed, OrderNumber: "SO-2026110001"}}, ExitConfirmed, "", true},
		{"input refused", inputRefused("invalid-order-id", "x"), ExitInputRefused, "input refused: invalid-order-id", false},
		{"rejected exhausted", Result{Input: accepted, Execution: ExecutionAxis{State: ExecutionCompleted}, Business: BusinessAxis{State: BusinessRejected, Reason: "sequence-exhausted"}}, ExitBusinessRejected, "business rejection: sequence-exhausted", false},
		{"rejected not pending", Result{Input: accepted, Execution: ExecutionAxis{State: ExecutionCompleted}, Business: BusinessAxis{State: BusinessRejected, Reason: "order-not-pending"}}, ExitBusinessRejected, "business rejection: order-not-pending", false},
		{"technical", Result{Input: accepted, Execution: ExecutionAxis{State: ExecutionTechnicalFailure, Retry: failure.Retryable, Message: "boom"}, Business: BusinessAxis{State: BusinessNotAttempted}}, ExitTechnicalFailure, "technical failure (retryable)", false},
		{"unknown", Result{Input: accepted, Execution: ExecutionAxis{State: ExecutionUnknown, Retry: failure.LookupFirst, Message: "conn reset"}, Business: BusinessAxis{State: BusinessUndetermined}}, ExitOutcomeUnknown, "look the order up", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.result.Schema = resultSchema
			var stdout, stderr bytes.Buffer
			if got := tc.result.Emit(&stdout, &stderr); got != tc.exit {
				t.Fatalf("exit = %d, want %d (stderr %q)", got, tc.exit, stderr.String())
			}
			var decoded Result
			if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
				t.Fatalf("stdout must be exactly one JSON document: %v\n%s", err, stdout.String())
			}
			if decoded.Business.Reason != tc.result.Business.Reason || decoded.Execution.State != tc.result.Execution.State {
				t.Fatalf("stdout lost an axis: %+v", decoded)
			}
			if tc.stderrNone && stderr.Len() != 0 {
				t.Fatalf("success must not write stderr, got %q", stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.stderrHas) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tc.stderrHas)
			}
			if strings.Contains(stdout.String(), tc.stderrHas) && tc.stderrHas != "" {
				t.Fatalf("the diagnostic line leaked into stdout")
			}
		})
	}
}

// Two different business reasons project to the same exit code: the exit code
// alone cannot tell them apart, only the stdout JSON can.
func TestExitCodeIsLossyAndJSONIsNot(t *testing.T) {
	a := Result{Input: InputAxis{State: InputAccepted}, Execution: ExecutionAxis{State: ExecutionCompleted}, Business: BusinessAxis{State: BusinessRejected, Reason: "sequence-exhausted"}}
	b := a
	b.Business.Reason = "order-not-pending"
	if a.ExitCode() != b.ExitCode() {
		t.Fatal("reasons are not part of the exit code contract")
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if bytes.Equal(ja, jb) {
		t.Fatal("the JSON must keep the reason")
	}
}

func TestImpossibleAxisCombinationsAreRefused(t *testing.T) {
	for name, r := range map[string]Result{
		"refused but executed":        {Input: InputAxis{State: InputRefused}, Execution: ExecutionAxis{State: ExecutionCompleted}, Business: BusinessAxis{State: BusinessConfirmed}},
		"completed without decision":  {Input: InputAxis{State: InputAccepted}, Execution: ExecutionAxis{State: ExecutionCompleted}, Business: BusinessAxis{State: BusinessNotAttempted}},
		"rejected without reason":     {Input: InputAxis{State: InputAccepted}, Execution: ExecutionAxis{State: ExecutionCompleted}, Business: BusinessAxis{State: BusinessRejected}},
		"technical with decision":     {Input: InputAxis{State: InputAccepted}, Execution: ExecutionAxis{State: ExecutionTechnicalFailure, Retry: failure.Retryable}, Business: BusinessAxis{State: BusinessConfirmed}},
		"unknown but blindly retried": {Input: InputAxis{State: InputAccepted}, Execution: ExecutionAxis{State: ExecutionUnknown, Retry: failure.Retryable}, Business: BusinessAxis{State: BusinessUndetermined}},
	} {
		if err := r.Validate(); err == nil {
			t.Errorf("%s: must be refused", name)
		}
		var stdout, stderr bytes.Buffer
		if got := r.Emit(&stdout, &stderr); got != ExitOutcomeUnknown || stdout.Len() != 0 {
			t.Errorf("%s: an inconsistent result must not reach stdout or exit 0 (exit %d)", name, got)
		}
	}
}

// Input problems are answered before any connection: with no DSN at all the
// CLI still says "input refused", not "technical failure".
func TestCLIRefusesInputBeforeTouchingTheDatabase(t *testing.T) {
	base := []string{"-mode", "confirm", "-order", "1001", "-business-date", "2026-11-24", "-actor", "u1", "-tenant", "tenant-a", "-numbering-gaps", "not-allowed", "-numbering-reset", "yearly"}
	cases := map[string]struct {
		args []string
		code string
	}{
		"bad order":      {replace(base, "-order", "x"), "invalid-order-id"},
		"no date":        {replace(base, "-business-date", ""), "invalid-operation-context"},
		"bad date":       {replace(base, "-business-date", "2026/11/24"), "invalid-operation-context"},
		"no gaps":        {replace(base, "-numbering-gaps", ""), "numbering-declaration-incomplete"},
		"no reset":       {replace(base, "-numbering-reset", ""), "numbering-declaration-incomplete"},
		"unknown flag":   {append(append([]string{}, base...), "-wrap"), "invalid-arguments"},
		"invalid schema": {append(append([]string{}, base...), "-schema", "x;drop"), "invalid-schema"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(context.Background(), tc.args, noEnv, &stdout, &stderr); got != ExitInputRefused {
				t.Fatalf("exit = %d, want %d; stderr %q", got, ExitInputRefused, stderr.String())
			}
			var r Result
			if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
				t.Fatalf("stdout must be the result JSON: %v\n%s", err, stdout.String())
			}
			if r.Input.State != InputRefused || r.Input.Code != tc.code || r.Execution.State != ExecutionNotStarted {
				t.Fatalf("result = %+v", r)
			}
		})
	}

	var stdout, stderr bytes.Buffer
	if got := run(context.Background(), base, noEnv, &stdout, &stderr); got != ExitTechnicalFailure {
		t.Fatalf("a valid request without a database is a technical failure, exit %d", got)
	}
}

func replace(args []string, flag, value string) []string {
	out := append([]string{}, args...)
	for i := range out {
		if out[i] == flag {
			out[i+1] = value
		}
	}
	return out
}
