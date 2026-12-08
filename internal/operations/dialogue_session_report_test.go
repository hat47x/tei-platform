package operations

import (
	"strings"
	"testing"
)

// TestDialogueSessionReportsTheDeclaredOutcome fixes the last turn a voice
// channel speaks: after the existing route ran the operation and answered with
// a declared outcome, the session supplies the contract's words for it. A
// channel that said something the contract does not declare would be
// reporting a completion nobody agreed to.
func TestDialogueSessionReportsTheDeclaredOutcome(t *testing.T) {
	session, err := StartDialogueSession(contractWorld(), "app", "app.create.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	report, err := session.Report("created")
	if err != nil {
		t.Fatalf("report the declared outcome: %v", err)
	}
	if report.Outcome != "created" {
		t.Fatalf("outcome=%q", report.Outcome)
	}
	if !dialogueContains(report.Message, "created") {
		t.Fatalf("message %q does not carry the outcome name", report.Message)
	}
	// The confirmation is the same words the contract publishes before the run.
	if !strings.HasSuffix(report.Confirmation, "よろしいですか") {
		t.Fatalf("confirmation %q is not the contract's question", report.Confirmation)
	}
}

// TestDialogueSessionRefusesAnUndeclaredOutcome fixes the honesty rule: an
// outcome the contract does not declare is refused with the declared
// vocabulary, not reported as a success.
func TestDialogueSessionRefusesAnUndeclaredOutcome(t *testing.T) {
	session, err := StartDialogueSession(contractWorld(), "app", "app.create.sales.customer", "natural-language")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	_, err = session.Report("vanished")
	if err == nil {
		t.Fatal("an undeclared outcome was reported")
	}
	if !dialogueContains(err.Error(), "created") || !dialogueContains(err.Error(), "duplicate") {
		t.Fatalf("the refusal does not name the declared vocabulary: %v", err)
	}
}
