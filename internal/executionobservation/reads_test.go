package executionobservation_test

import (
	"path/filepath"
	"testing"

	"tei/internal/executionobservation"
	"tei/internal/runlog"
)

// TestObserveCarriesTheValuesEachStepRead checks the D0 "variables" half: the
// observation reports the value each declared input had when the step read it.
//
// Unread is reported as unread, which is a different statement from a value
// that was read as empty. The design keeps the two apart, so a reader of the
// answer can tell an input the step never touched from an input it read as
// "".
func TestObserveCarriesTheValuesEachStepRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{
			RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-11"},
			Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
			Steps: []string{"sales.order.create"},
			StepResults: []runlog.StepResult{
				{
					Operation: "sales.order.create",
					Outcome:   "resolved",
					// Three inputs, three different states: one read with a
					// value, one read as empty, one not read at all.
					Reads: []runlog.ReadValue{
						{Name: "orderId", Type: "std.identifier", Value: "A-100"},
						{Name: "note", Type: "std.text", Value: ""},
						{Name: "coupon", Type: "std.code", Unread: true},
					},
				},
			},
		},
	})

	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	run := observation.Runs[0]
	if len(run.StepResults) != 1 {
		t.Fatalf("the observation carries %d answers, want 1", len(run.StepResults))
	}
	reads := run.StepResults[0].Reads
	if len(reads) != 3 {
		t.Fatalf("the step read %d inputs, want 3", len(reads))
	}
	// A read with a value is carried with the value and the declared type.
	if reads[0].Name != "orderId" || reads[0].Value != "A-100" || reads[0].Unread {
		t.Fatalf("the first read is wrong: %+v", reads[0])
	}
	if reads[0].Type != "std.identifier" {
		t.Fatalf("the first read does not carry the declared type: %+v", reads[0])
	}
	// A read as empty is a value that was read, so Unread must stay false.
	if reads[1].Name != "note" || reads[1].Value != "" || reads[1].Unread {
		t.Fatalf("the empty read is wrong: %+v", reads[1])
	}
	// Not read at all is a different statement, and the value must stay empty.
	if reads[2].Name != "coupon" || !reads[2].Unread || reads[2].Value != "" {
		t.Fatalf("the unread input is wrong: %+v", reads[2])
	}
}

// TestObserveCarriesAnEmptyReadsList checks a step that recorded no reads: the
// answer carries no reads, which is "not recorded", and a reader that needs
// the plan's declared inputs to tell it from "read nothing" can still do so.
func TestObserveCarriesAnEmptyReadsList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runs.jsonl")
	key := runlog.RunKey("sales.monthly_close", []string{"2026-11"})
	writeJournal(t, path, []runlog.Record{
		{
			RunKey: key, PlanID: "sales.monthly_close", Key: []string{"2026-11"},
			Attempt: 1, FenceEpoch: 1, Status: runlog.Running,
			Steps: []string{"sales.order.create"},
			StepResults: []runlog.StepResult{
				{Operation: "sales.order.create", Outcome: "resolved"},
			},
		},
	})

	observation, err := executionobservation.Observe(path)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	reads := observation.Runs[0].StepResults[0].Reads
	if len(reads) != 0 {
		t.Fatalf("a step that recorded no reads answered with %d reads", len(reads))
	}
}
