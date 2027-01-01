package execution_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/security/orgaccess"
	"tei/internal/semantic"
)

// The organization dataset a decision was read from is a snapshot. The run
// record carries the plan and source revisions the attempt ran under, and it
// carries no organization dataset identity, so a reader of the record cannot
// tell which organization state authorized the step.
//
// This is the limitation, observed rather than asserted. Making the gate read
// the decision at disposition time (which the runner already does, per step and
// in order) narrows when the answer is taken; it does not bind the dataset into
// the attempt. Removing the window needs an owner-accepted mechanism (#1174 /
// #2386): a re-read immediately before the effect, a pinned dataset version, or
// a resolver inside one transaction. None of those is invented here.
//
// What this test does NOT claim: that the window is closed, that the record
// proves which organization state applied, or that a caller reusing a decision
// read earlier is checked. It claims the opposite, so a reader cannot mistake
// the record for that proof.
func TestAnOrgAccessGatedStepLeavesNoOrganizationSnapshotInTheRecord(t *testing.T) {
	plan := semantic.RunPlan{
		ID:         "org.case.approve",
		Operations: []core.CanonicalID{core.MustCanonicalID("org.approval.decide")},
		Autonomy:   "unattended",
	}
	journal := &orgCaseJournal{}
	step := func(_ context.Context, op core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(op), Status: "resolved"}
	}
	decisions := func(core.CanonicalID) orgaccess.Decision {
		// The decision is read from some organization dataset. Which one, and
		// at which version, is not part of the answer the gate passes on.
		return orgaccess.Decision{Outcome: orgaccess.DecisionEligible, Reason: orgaccess.ReasonRole}
	}
	_, _, err := execution.RunPlan(context.Background(), plan, []string{"CASE-F1"}, journal, step,
		execution.CombinePreconditions(execution.OrgAccessPreconditions(decisions)))
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	record, found, err := journal.Last(runlog.RunKey("org.case.approve", []string{"CASE-F1"}))
	if err != nil || !found {
		t.Fatalf("read the record the attempt left: found=%v err=%v", found, err)
	}
	if record.Status != runlog.Completed {
		t.Fatalf("the eligible step should complete: %+v", record)
	}
	// The steps list names the operations that finished. It carries no actor,
	// no candidate set and no dataset identity.
	if len(record.Steps) != len(plan.Operations) {
		t.Fatalf("steps=%v, want the plan's operations", record.Steps)
	}

	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	// A reader cannot recover the actor, the candidate set, the decision reason
	// or the organization dataset from the record. Stating that as a checked
	// fact is the point: the record proves the step ran, not which organization
	// state authorized it.
	for _, forbidden := range []string{
		"person", "org_unit", "membership", "role_assignment", "occupancy",
		"candidate", orgaccess.ReasonRole, "eligible", "on_behalf_of",
	} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("the record carries %q, which would let a reader mistake it for organization evidence: %s", forbidden, raw)
		}
	}
}
