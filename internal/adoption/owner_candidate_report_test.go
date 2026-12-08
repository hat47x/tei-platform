package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
)

// TestTheModelTableHandoffNamesThePlanOwnCandidateReport fixes the first
// surface the model-table step names: the plan's own candidate-model report,
// which reads the same snapshot this plan was computed from and puts each
// table's coverage state beside what TEI would declare. A caller following the
// handoff gets the candidate and the plan's answer in one invocation instead of
// two files joined by hand.
func TestTheModelTableHandoffNamesThePlanOwnCandidateReport(t *testing.T) {
	plan := adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id"))
	row := plan.Tables[0]
	if row.NextStep != adoption.StepModelTable {
		t.Fatalf("nextStep=%q, want model-table", row.NextStep)
	}

	var report *adoption.OwnerHandoff
	for i := range row.Owner {
		if row.Owner[i].Command != "tei adoption-plan -aspect model-candidate" {
			continue
		}
		report = &row.Owner[i]
	}
	if report == nil {
		t.Fatalf("the model-table step does not name the plan's own candidate report: %+v", row.Owner)
	}
	// The report is named with the aspect that holds the candidate, and the
	// snapshot it reads is the one this plan was computed from.
	if !strings.Contains(report.Carries, "-aspect model-candidate") {
		t.Fatalf("the handoff does not name the aspect that holds the candidate: %+v", report)
	}
	if !strings.Contains(report.Carries, "same snapshot") {
		t.Fatalf("the handoff does not say the report reads the same snapshot: %+v", report)
	}
	if !report.Followable {
		t.Fatalf("the report handoff is not followable: %+v", report)
	}
	if !handoffNamesObservedFromCaller(report) {
		t.Fatalf("the handoff does not name where -observed comes from: %+v", report.Arguments)
	}
	if report.DoesNotCarry == "" {
		t.Fatalf("the handoff does not say what it leaves out: %+v", report)
	}
}

// TestTheModelTableHandoffKeepsTheRenderedSourceAsASecondSurface fixes the
// second surface: the same projection rendered as Workspace source text, for a
// caller who wants to read it in the language a Source is written in. It is
// named for what it is — a rendering — and says that rendering is not
// authoring.
func TestTheModelTableHandoffKeepsTheRenderedSourceAsASecondSurface(t *testing.T) {
	plan := adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id"))
	row := plan.Tables[0]

	var rendered *adoption.OwnerHandoff
	for i := range row.Owner {
		if row.Owner[i].Command != "tei db-introspect" {
			continue
		}
		if strings.Contains(row.Owner[i].Carries, "-semantic-source") {
			rendered = &row.Owner[i]
		}
	}
	if rendered == nil {
		t.Fatalf("the model-table step names no surface that renders the source: %+v", row.Owner)
	}
	if !strings.Contains(rendered.DoesNotCarry, "rendering is not authoring") {
		t.Fatalf("the rendered-source handoff does not separate rendering from authoring: %+v", rendered)
	}
	if !handoffNamesObservedFromCaller(rendered) {
		t.Fatalf("the rendered-source handoff does not name where -observed comes from: %+v", rendered.Arguments)
	}
}

// handoffNamesObservedFromCaller reports whether one of the handoff's
// arguments is -observed with a stated source for its value.
func handoffNamesObservedFromCaller(handoff *adoption.OwnerHandoff) bool {
	for _, argument := range handoff.Arguments {
		if argument.Flag == "-observed" && argument.ValueFrom != "" {
			return true
		}
	}
	return false
}
