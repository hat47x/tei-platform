package main

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"tei/internal/failure"
)

func TestBatchUnitHasNoDefault(t *testing.T) {
	if _, err := parseBatchUnit(""); err == nil {
		t.Fatal("an undeclared commit unit must be refused: no default decides how far a rejection reaches")
	}
	if _, err := parseBatchUnit("per-row"); err == nil {
		t.Fatal("an unknown commit unit must be refused")
	}
	for _, v := range []string{"whole", "per-customer", "per-order"} {
		if _, err := parseBatchUnit(v); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTargetSetHasExactlyOneSource(t *testing.T) {
	for name, tc := range map[string][2]string{
		"none":      {"", ""},
		"both":      {"1001", "pending"},
		"bad id":    {"1001,x", ""},
		"zero":      {"0", ""},
		"twice":     {"1001,1002,1001", ""},
		"bad query": {"", "all"},
	} {
		if _, err := parseTargetSelection(tc[0], tc[1]); err == nil {
			t.Errorf("%s: must be refused", name)
		}
	}
	sel, err := parseTargetSelection(" 1002, 1001 ", "")
	if err != nil || len(sel.Explicit) != 2 {
		t.Fatalf("%+v %v", sel, err)
	}
}

func TestBatchCLIRefusesInputBeforeTouchingTheDatabase(t *testing.T) {
	base := []string{"-mode", "confirm-batch", "-select", "pending", "-batch-unit", "whole", "-business-date", "2026-11-24",
		"-actor", "u1", "-tenant", "tenant-a", "-numbering-gaps", "not-allowed", "-numbering-reset", "yearly"}
	cases := map[string]struct {
		args []string
		code string
	}{
		"no unit":     {replace(base, "-batch-unit", ""), "batch-unit-undeclared"},
		"no target":   {replace(base, "-select", ""), "invalid-target-set"},
		"no date":     {replace(base, "-business-date", ""), "invalid-operation-context"},
		"no gaps":     {replace(base, "-numbering-gaps", ""), "numbering-declaration-incomplete"},
		"unknown arg": {append(append([]string{}, base...), "-wrap"), "invalid-arguments"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(context.Background(), tc.args, noEnv, &stdout, &stderr); got != ExitInputRefused {
				t.Fatalf("exit = %d; stderr %q", got, stderr.String())
			}
			var r BatchResult
			if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
				t.Fatalf("stdout must be the batch result: %v\n%s", err, stdout.String())
			}
			if r.Input.State != InputRefused || r.Input.Code != tc.code || len(r.Units) != 0 {
				t.Fatalf("result = %+v", r)
			}
		})
	}
	var stdout, stderr bytes.Buffer
	if got := run(context.Background(), base, noEnv, &stdout, &stderr); got != ExitTechnicalFailure {
		t.Fatalf("a valid batch without a database is a technical failure, exit %d", got)
	}
}

func confirmedOrder(id int64, number string) Result {
	o := orderResult(id)
	o.Execution = ExecutionAxis{State: ExecutionCompleted}
	o.Business.State, o.Business.OrderNumber = BusinessConfirmed, number
	return o
}

func rejectedOrder(id int64, reason string) Result {
	o := orderResult(id)
	o.Execution = ExecutionAxis{State: ExecutionCompleted}
	o.Business.State, o.Business.Reason = BusinessRejected, reason
	return o
}

func batchOf(units ...UnitResult) BatchResult {
	r := newBatchResult()
	r.Input = InputAxis{State: InputAccepted}
	r.CommitUnit = BatchUnitPerCustomer
	r.Units = units
	r.Summary = summarize(units)
	return r
}

// The exit code is the most severe state of any unit; partial success has no
// code of its own and is read from the summary.
func TestBatchExitCodeIsTheMostSevereUnit(t *testing.T) {
	ok := UnitResult{Key: "a", Execution: ExecutionAxis{State: ExecutionCompleted}, Orders: []Result{confirmedOrder(1, "SO-1")}}
	rejected := UnitResult{Key: "b", Execution: ExecutionAxis{State: ExecutionCompleted}, Orders: []Result{rejectedOrder(2, "order-not-pending")}}
	technical := technicalUnit(group{key: "c", targets: []target{{id: 3}}}, "confirm-failed", errString("boom"))
	stopped := notStartedUnit(group{key: "d", targets: []target{{id: 4}}}, "c")
	unknown := UnitResult{Key: "e", Execution: ExecutionAxis{State: ExecutionUnknown, Retry: failure.LookupFirst}, Orders: []Result{func() Result {
		o := orderResult(5)
		o.Execution = ExecutionAxis{State: ExecutionUnknown, Retry: failure.LookupFirst}
		o.Business.State = BusinessUndetermined
		return o
	}()}}
	for name, tc := range map[string]struct {
		r       BatchResult
		exit    int
		outcome string
	}{
		"all confirmed":       {batchOf(ok), ExitConfirmed, "all-confirmed"},
		"partial by business": {batchOf(ok, rejected), ExitBusinessRejected, "partial"},
		"partial, stopped":    {batchOf(ok, rejected, technical, stopped), ExitTechnicalFailure, "partial"},
		"unknown wins":        {batchOf(ok, unknown, stopped), ExitOutcomeUnknown, "undetermined"},
		"empty":               {batchOf(), ExitConfirmed, "empty"},
	} {
		if err := tc.r.Validate(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := tc.r.ExitCode(); got != tc.exit || tc.r.Summary.Outcome != tc.outcome {
			t.Errorf("%s: exit %d outcome %s, want %d %s", name, got, tc.r.Summary.Outcome, tc.exit, tc.outcome)
		}
	}
}

func TestInconsistentBatchResultsAreRefused(t *testing.T) {
	ok := UnitResult{Key: "a", Execution: ExecutionAxis{State: ExecutionCompleted}, Orders: []Result{confirmedOrder(1, "SO-1")}}

	lying := batchOf(ok)
	lying.Summary.Confirmed = 0
	mixed := batchOf(UnitResult{Key: "a", Execution: ExecutionAxis{State: ExecutionTechnicalFailure, Retry: failure.Retryable}, Orders: []Result{confirmedOrder(1, "SO-1")}})
	twice := batchOf(ok, UnitResult{Key: "b", Execution: ExecutionAxis{State: ExecutionCompleted}, Orders: []Result{confirmedOrder(1, "SO-2")}})
	missing := batchOf(ok)
	missing.TargetSet = &TargetSetView{Source: "explicit", OrderIDs: []int64{1, 2}}
	stoppedSilently := batchOf(UnitResult{Key: "a", Execution: ExecutionAxis{State: ExecutionNotStarted}, Orders: []Result{func() Result {
		o := orderResult(1)
		o.Execution = ExecutionAxis{State: ExecutionNotStarted}
		o.Business.State = BusinessNotAttempted
		return o
	}()}})

	for name, r := range map[string]BatchResult{
		"summary not aggregated":       lying,
		"order differs from its unit":  mixed,
		"order in two units":           twice,
		"target order without result":  missing,
		"not started without a reason": stoppedSilently,
	} {
		if err := r.Validate(); err == nil {
			t.Errorf("%s: must be refused", name)
		}
		var stdout, stderr bytes.Buffer
		if got := r.Emit(&stdout, &stderr); got != ExitOutcomeUnknown || stdout.Len() != 0 {
			t.Errorf("%s: an inconsistent batch must not reach stdout (exit %d)", name, got)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }
