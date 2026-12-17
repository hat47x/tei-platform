package execution_test

import (
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

func evidenceWorld() ir.World {
	return ir.World{Semantics: []semantic.Namespace{{
		ID:           "sales",
		Capabilities: []semantic.Capability{{ID: "sales.quote"}},
	}}}
}

func evidencePlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:         "sales.evidence",
		Operations: []core.CanonicalID{"sales.quote"},
		Autonomy:   "attended",
		Resume:     "checkpoint",
	}
}

// TestThePreflightStatesTheEvidenceARunWouldLeave fixes the answer a person
// reads before running: which records exist, which do not, and under which
// receipt key an attempt would be recorded.
func TestThePreflightStatesTheEvidenceARunWouldLeave(t *testing.T) {
	world := evidenceWorld()
	journal := runlog.File{Path: t.TempDir() + "/run.jsonl"}
	store := command.NewLifecycle()

	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:           evidencePlan(),
		World:          world,
		Journal:        journal,
		LifecycleStore: store,
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := out.Evidence
	if !evidence.Journal || !evidence.Lifecycle {
		t.Fatalf("evidence=%+v, want both stores recorded as supplied", evidence)
	}
	if evidence.ReceiptAttempt != out.Attempt || evidence.ReceiptAttempt < 1 {
		t.Fatalf("receipt attempt=%d, want the attempt the answer decided (%d)", evidence.ReceiptAttempt, out.Attempt)
	}
	if !strings.HasSuffix(evidence.ReceiptKeyFormat, "#attempt") {
		t.Fatalf("receipt key format=%q, want the shape with the attempt named", evidence.ReceiptKeyFormat)
	}
	if !strings.Contains(evidence.ReceiptKeyFormat, "|") {
		t.Fatalf("receipt key format=%q, want the run key, operation and attempt parts", evidence.ReceiptKeyFormat)
	}
	if len(evidence.Notes) != 0 {
		t.Fatalf("a fully recorded run carries notes: %+v", evidence.Notes)
	}
}

// TestThePreflightNamesWhatIsNotRecorded fixes the other side: an answer whose
// run would leave no journal or no lifecycle says so, instead of leaving the
// fields empty and letting a reader assume a record exists.
func TestThePreflightNamesWhatIsNotRecorded(t *testing.T) {
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:  evidencePlan(),
		World: evidenceWorld(),
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := out.Evidence
	if evidence.Journal || evidence.Lifecycle {
		t.Fatalf("evidence=%+v, want nothing recorded as supplied", evidence)
	}
	if evidence.ReceiptKeyFormat != "" || evidence.ReceiptAttempt != 0 {
		t.Fatalf("a run without a lifecycle named a receipt: %+v", evidence)
	}
	if len(evidence.Notes) != 2 {
		t.Fatalf("notes=%+v, want one for the missing journal and one for the missing lifecycle", evidence.Notes)
	}
	joined := strings.Join(evidence.Notes, " ")
	if !strings.Contains(joined, "journal") || !strings.Contains(joined, "lifecycle") {
		t.Fatalf("the notes do not name both missing records: %q", joined)
	}
}

// TestAJournalWithoutALifecycleIsHalfRecorded fixes the mixed case: the run
// leaves an attempt record but no per-attempt receipt, and the answer says
// exactly that.
func TestAJournalWithoutALifecycleIsHalfRecorded(t *testing.T) {
	journal := runlog.File{Path: t.TempDir() + "/run.jsonl"}
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:    evidencePlan(),
		World:   evidenceWorld(),
		Journal: journal,
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := out.Evidence
	if !evidence.Journal || evidence.Lifecycle {
		t.Fatalf("evidence=%+v, want journal only", evidence)
	}
	if evidence.ReceiptKeyFormat != "" {
		t.Fatalf("a run without a lifecycle named a receipt key: %q", evidence.ReceiptKeyFormat)
	}
	if len(evidence.Notes) != 1 || !strings.Contains(evidence.Notes[0], "receipt") {
		t.Fatalf("notes=%+v, want the missing receipt named", evidence.Notes)
	}
}
