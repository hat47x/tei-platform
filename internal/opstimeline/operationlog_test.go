package opstimeline_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/opstimeline"
	"tei/internal/semantic"
)

// writeOperationLog writes an operation log the way the reference writer does:
// one JSON array of command.OperationRecord values. The fixture is built by
// marshalling the same type the writer marshals, so the test cannot drift from
// the record shape.
func writeOperationLog(t *testing.T, dir, name string, records []command.OperationRecord) string {
	t.Helper()
	encoded, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustCanonical(t *testing.T, value string) core.CanonicalID {
	t.Helper()
	id, err := core.ParseCanonicalID(value)
	if err != nil {
		t.Fatalf("fixture id %q: %v", value, err)
	}
	return id
}

// The operation log is the one record that carries both a business operation's
// request and the effect the executor reported. Reading it gives a reader the
// application, the pattern, and the capability the operation went through.
func TestTheOperationLogIsReadAsItsOwnShape(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationLog(t, dir, "operations.json", []command.OperationRecord{{
		Request: command.Request{
			Application: mustCanonical(t, "order_entry"),
			Pattern:     mustCanonical(t, "order_entry.submit_order"),
			Capability:  mustCanonical(t, "sales.order.submit"),
		},
		Reported: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: mustCanonical(t, "sales.order")},
		Outcome:  &semantic.Outcome{Name: "confirmed", Payload: mustCanonical(t, "sales.order.submit.result")},
	}})
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, ok := timeline.Journal(opstimeline.SourceOperationLog)
	if !ok || journal.Status != opstimeline.StatusRead || journal.Records != 1 {
		t.Fatalf("journal=%+v ok=%v, want one read record", journal, ok)
	}
	for _, kind := range []opstimeline.CorrelationKind{
		opstimeline.CorrelationApplication,
		opstimeline.CorrelationPattern,
		opstimeline.CorrelationCapability,
	} {
		var value string
		switch kind {
		case opstimeline.CorrelationApplication:
			value = "order_entry"
		case opstimeline.CorrelationPattern:
			value = "order_entry.submit_order"
		case opstimeline.CorrelationCapability:
			value = "sales.order.submit"
		}
		if got := timeline.Find(kind, value); len(got) != 1 {
			t.Fatalf("%s=%q found %d events, want 1", kind, value, len(got))
		}
	}
}

// A record whose executor could not enumerate what it applied is unknown, not
// completed: "it did not say" is not "it applied nothing".
func TestAnOperationWithUnenumeratedAppliedIsUnknown(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationLog(t, dir, "operations.json", []command.OperationRecord{{
		Request: command.Request{
			Application: mustCanonical(t, "order_entry"),
			Pattern:     mustCanonical(t, "order_entry.submit_order"),
			Capability:  mustCanonical(t, "sales.order.submit"),
		},
		AppliedUnobserved: true,
	}})
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationApplication, "order_entry")
	if diagnosis.State != opstimeline.StateUnknown || diagnosis.Next != opstimeline.ActionLookupTheResult {
		t.Fatalf("diagnosis=%+v, want unknown/lookup-the-result", diagnosis)
	}
	if len(diagnosis.Findings) != 1 || diagnosis.Findings[0].Observed != "unobserved" {
		t.Fatalf("findings=%+v, want one unobserved finding", diagnosis.Findings)
	}
}

// A capability that declared an effect and got none back is unknown for the same
// reason: the boundary recorded the gap rather than treating "no reported effect"
// as "the effect was applied".
func TestAnOperationWithAMissingReportedEffectIsUnknown(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationLog(t, dir, "operations.json", []command.OperationRecord{{
		Request: command.Request{
			Application: mustCanonical(t, "order_entry"),
			Pattern:     mustCanonical(t, "order_entry.submit_order"),
			Capability:  mustCanonical(t, "sales.order.submit"),
		},
		Declared:              &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: mustCanonical(t, "sales.order")},
		ReportedEffectMissing: true,
	}})
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationCapability, "sales.order.submit")
	if diagnosis.State != opstimeline.StateUnknown {
		t.Fatalf("state=%q, want unknown", diagnosis.State)
	}
}

// An operation that reported a business outcome is completed for this read. The
// outcome name is in the finding, so a reader sees which business result it was.
func TestAnOperationWithAReportedOutcomeIsCompleted(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationLog(t, dir, "operations.json", []command.OperationRecord{{
		Request: command.Request{
			Application: mustCanonical(t, "order_entry"),
			Pattern:     mustCanonical(t, "order_entry.submit_order"),
			Capability:  mustCanonical(t, "sales.order.submit"),
		},
		Reported: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: mustCanonical(t, "sales.order")},
		Outcome:  &semantic.Outcome{Name: "confirmed", Payload: mustCanonical(t, "sales.order.submit.result")},
	}})
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationApplication, "order_entry")
	if diagnosis.State != opstimeline.StateCompleted || diagnosis.Next != opstimeline.ActionNone {
		t.Fatalf("diagnosis=%+v, want completed/none", diagnosis)
	}
	if len(diagnosis.Findings) != 1 || !containsText(diagnosis.Findings[0].Claim, "confirmed") {
		t.Fatalf("findings=%+v, want the outcome name in the finding", diagnosis.Findings)
	}
}

// A record that names only the request establishes that the operation was
// attempted, not that it finished and not which effect it had. Reporting it as
// completed would claim an outcome the record does not contain; reporting it as
// unknown would claim a possible effect the record does not describe.
func TestAnOperationRecordWithNoResultEstablishesNoState(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationLog(t, dir, "operations.json", []command.OperationRecord{{
		Request: command.Request{
			Application: mustCanonical(t, "order_entry"),
			Pattern:     mustCanonical(t, "order_entry.submit_order"),
			Capability:  mustCanonical(t, "sales.order.submit"),
		},
	}})
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationApplication, "order_entry")
	if diagnosis.State == opstimeline.StateCompleted {
		t.Fatalf("a request-only record was reported completed: %+v", diagnosis)
	}
	if diagnosis.State == opstimeline.StateUnknown {
		t.Fatalf("a request-only record was reported unknown: %+v", diagnosis)
	}
	// The record is still a finding, so a reader can see what was recorded.
	if len(diagnosis.Findings) != 1 {
		t.Fatalf("findings=%+v, want the record kept as a finding", diagnosis.Findings)
	}
	if !containsText(diagnosis.Findings[0].Claim, "establishes neither") {
		t.Fatalf("claim=%q does not say what the record fails to establish", diagnosis.Findings[0].Claim)
	}
}

// An operation whose executor applied operations the declaration does not
// describe is not completed, even when it returned a business outcome. The
// record itself names the change beyond the declared scope, and an operator has
// to know it before treating the operation as clean.
func TestAnOperationWithAppliedBeyondTheDeclarationIsNotCompleted(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationLog(t, dir, "operations.json", []command.OperationRecord{{
		Request: command.Request{
			Application: mustCanonical(t, "order_entry"),
			Pattern:     mustCanonical(t, "order_entry.submit_order"),
			Capability:  mustCanonical(t, "sales.order.submit"),
		},
		Outcome: &semantic.Outcome{Name: "confirmed", Payload: mustCanonical(t, "sales.order.submit.result")},
		Differences: []command.Difference{{
			Code:     command.DifferenceAdditionalScope,
			Declared: semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: mustCanonical(t, "sales.order")},
			Message:  "the executor also updated sales.audit",
		}},
	}})
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	diagnosis := timeline.Diagnose(opstimeline.CorrelationApplication, "order_entry")
	if diagnosis.State == opstimeline.StateCompleted {
		t.Fatalf("an operation with applied-beyond-declaration was reported completed: %+v", diagnosis)
	}
	if diagnosis.Next != opstimeline.ActionLookupTheResult {
		t.Fatalf("next=%q, want lookup-the-result: the extra change must be looked at", diagnosis.Next)
	}
	if len(diagnosis.Findings) != 1 {
		t.Fatalf("findings=%+v, want the operation finding", diagnosis.Findings)
	}
	claim := diagnosis.Findings[0].Claim
	for _, want := range []string{"does not describe", "additional-scope", "sales.audit"} {
		if !containsText(claim, want) {
			t.Fatalf("claim=%q does not name %q", claim, want)
		}
	}
}

// An empty array is a written log with no records, which is different from a
// missing file.
func TestAnEmptyOperationLogIsRead(t *testing.T) {
	dir := t.TempDir()
	path := writeOperationLog(t, dir, "operations.json", nil)
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, _ := timeline.Journal(opstimeline.SourceOperationLog)
	if journal.Status != opstimeline.StatusRead || journal.Records != 0 || journal.Detail != "" {
		t.Fatalf("journal=%+v, want a read journal with no records", journal)
	}
}

// A file that is not the array the writer produces is damaged, not silently
// treated as empty.
func TestAMalformedOperationLogIsDamaged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "operations.json")
	if err := os.WriteFile(path, []byte(`{"request":{"application":"x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	timeline, err := opstimeline.Read(opstimeline.Paths{OperationLog: path})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	journal, _ := timeline.Journal(opstimeline.SourceOperationLog)
	if journal.Detail == "" {
		t.Fatal("a malformed operation log was not reported")
	}
	if journal.Records != 0 {
		t.Fatalf("records=%d, want none from a malformed file", journal.Records)
	}
}

func containsText(haystack, needle string) bool {
	for index := 0; index+len(needle) <= len(haystack); index++ {
		if haystack[index:index+len(needle)] == needle {
			return true
		}
	}
	return false
}
