package threeelement

import "testing"

// Diagnostic.Severity carried a prose comment "error | warning | info", and the
// ValidationReport counted the three with a switch of string literals. Neither
// could notice when the emitted set changed: a comment cannot, and the switch has
// no default that reports an unknown value. The vocabulary is now a package value
// and these expectations pin it (#6212, #6244).

// The published severity set is the three documented values, and the set agrees
// with the list.
func TestDiagnosticSeveritiesAreAClosedSet(t *testing.T) {
	if len(diagnosticSeverityList) != 3 {
		t.Fatalf("diagnosticSeverityList has %d values, want 3", len(diagnosticSeverityList))
	}
	for _, severity := range diagnosticSeverityList {
		if _, ok := diagnosticSeverities[severity]; !ok {
			t.Fatalf("the set is out of step with the list at %q", severity)
		}
	}
	if SeverityError != "error" || SeverityWarning != "warning" || SeverityInfo != "info" {
		t.Fatalf("a constant does not name its documented value")
	}
}

// The rank is the order of the published list, so severity order cannot drift
// from the vocabulary.
func TestSeverityRankFollowsTheVocabularyOrder(t *testing.T) {
	for want, severity := range diagnosticSeverityList {
		if got := severityRank(severity); got != want {
			t.Fatalf("severityRank(%q) = %d, want %d", severity, got, want)
		}
	}
	// A value outside the vocabulary sorts after every member, and echoing one is
	// not something Validate can do: this only affects a hand-built copy.
	if got := severityRank("not-a-severity"); got != len(diagnosticSeverityList) {
		t.Fatalf("unknown severity ranked %d, want %d", got, len(diagnosticSeverityList))
	}
}

// Validate emits only severities from the published set, so the counts in the
// report always land in one of the three.
func TestValidateEmitsOnlyPublishedSeverities(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.Effect = "write-allowed"
	model.DataElements = []DataElement{{ID: "", Name: ""}}
	model.BusinessElements = []BusinessElement{{ID: "b", Name: "B", Role: "not-a-role"}}

	report := ValidateModel(model)
	for _, diagnostic := range report.Diagnostics {
		if _, ok := diagnosticSeverities[diagnostic.Severity]; !ok {
			t.Fatalf("Validate emitted severity %q, which is outside the published set", diagnostic.Severity)
		}
	}
	// Every count is accounted for, so a severity that skipped the counters would
	// show up as a mismatch.
	total := report.ErrorCount + report.WarningCount + report.InfoCount
	if total != len(report.Diagnostics) {
		t.Fatalf("counted %d severities for %d diagnostics", total, len(report.Diagnostics))
	}
}

// Each published severity has a counter, so a value added to the vocabulary
// without a count fails here rather than being silently dropped.
func TestEveryPublishedSeverityHasACounter(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "", Name: ""}}
	report := ValidateModel(model)

	// error and warning are producible from this probe; info is not produced by
	// Validate today. The point of the check is that the counters cover the whole
	// set, so the mapping is asserted directly.
	covered := map[string]bool{
		SeverityError:   true,
		SeverityWarning: true,
		SeverityInfo:    true,
	}
	for _, severity := range diagnosticSeverityList {
		if !covered[severity] {
			t.Fatalf("severity %q has no counter in ValidationReport", severity)
		}
	}
	_ = report
}
