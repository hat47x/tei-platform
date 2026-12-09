package opsmanual

import (
	"sort"
	"strings"
	"testing"
)

// The report media seam. The manual issues, reissues and corrects reports; the
// compared Workspace (testdata/template-fill) declares print templates on
// patterns. The two directions are separate: a manual step may name a pattern
// with no declared media, and a declared medium may have no issuance procedure.

const (
	reportManualRoot = "../../testdata/operations-manual/report-issuance"
	reportWorkspace  = "../../testdata/template-fill"
)

func loadReportFixture(t *testing.T) (Reading, Design) {
	t.Helper()
	reading, err := Read(reportManualRoot, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	design, err := DesignFromWorkspace(reportWorkspace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	return reading, design
}

func TestReportSeamSeparatesMissingMediaFromMissingProcedure(t *testing.T) {
	reading, design := loadReportFixture(t)
	report := Compare(reading, design)

	type key struct{ direction, code, subject string }
	want := []key{
		{"design-to-manual", CheckManualGap, "order_entry.list.sales.order"},
		{"design-to-manual", CheckManualGap, "order_entry.read.sales.order"},
		{"design-to-manual", CheckReportIssueProcedureGap, "order_entry.record_gap"},
		{"manual-to-design", CheckReportWithoutTemplate, "order_entry.plain"},
		{"manual-to-design", CheckUnresolvedReport, "order_entry.lines_v2"},
	}
	got := make([]key, 0, len(report.Checks))
	for _, check := range report.Checks {
		got = append(got, key{string(check.Direction), check.Code, check.Subject})
	}
	sort.Slice(got, func(i, j int) bool {
		if got[i].direction != got[j].direction {
			return got[i].direction < got[j].direction
		}
		if got[i].code != got[j].code {
			return got[i].code < got[j].code
		}
		return got[i].subject < got[j].subject
	})
	if len(got) != len(want) {
		t.Fatalf("checks = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("checks[%d] = %+v, want %+v (all %+v)", i, got[i], want[i], got)
		}
	}
}

func TestReportSeamStatesWhichProceduresCoverEachMedium(t *testing.T) {
	reading, design := loadReportFixture(t)
	report := Compare(reading, design)

	want := map[string]struct {
		template                string
		issue, reissue, correct bool
	}{
		"order_entry.lines":      {"order-lines", true, true, false},
		"order_entry.record":     {"order-lines", true, false, true},
		"order_entry.record_gap": {"order-lines", false, false, false},
	}
	if len(report.Reports) != len(want) {
		t.Fatalf("reports = %+v", report.Reports)
	}
	for _, declaration := range report.Reports {
		expected, known := want[declaration.Pattern]
		if !known {
			t.Fatalf("unexpected report declaration: %+v", declaration)
		}
		if declaration.Template != expected.template || declaration.Application != "order_entry" {
			t.Fatalf("report declaration = %+v", declaration)
		}
		if declaration.IssueCovered != expected.issue || declaration.ReissueCovered != expected.reissue || declaration.CorrectCovered != expected.correct {
			t.Fatalf("coverage = %+v, want %+v", declaration, expected)
		}
	}
}

func TestReportSeamCitationStatesTheMedia(t *testing.T) {
	reading, design := loadReportFixture(t)
	_ = Compare(reading, design)
	context := BuildContext(reading, design)

	if len(context.Manuals) != 1 {
		t.Fatalf("manuals = %d", len(context.Manuals))
	}
	steps := map[string]StepContext{}
	for _, procedure := range context.Manuals[0].Procedures {
		for _, step := range procedure.Steps {
			steps[step.StepID] = step
		}
	}
	issue := steps["issue-lines"]
	if !issue.Citation.Declared || issue.Citation.MediaTemplate != "order-lines" ||
		issue.Citation.Kind != "report-issue" || issue.Citation.Pattern != "order_entry.lines" {
		t.Fatalf("issue-lines citation = %+v", issue.Citation)
	}
	plain := steps["issue-plain"]
	if plain.Citation.Declared || !strings.Contains(plain.Citation.Detail, "print-template") {
		t.Fatalf("issue-plain citation = %+v", plain.Citation)
	}
}

// TestReportSeamStatesNoMediaWhenTheWorkspaceDeclaresNone fixes the
// "not declared" versus "not read" difference: a Workspace with no print
// template is stated, and no media gap is invented.
func TestReportSeamStatesNoMediaWhenTheWorkspaceDeclaresNone(t *testing.T) {
	reading, _ := Read(reportManualRoot, DefaultOptions())
	referenceDesign, err := DesignFromWorkspace("../../reference/workspace")
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	report := Compare(reading, referenceDesign)

	for _, check := range report.Checks {
		if check.Code == CheckReportIssueProcedureGap || check.Code == CheckReportWithoutTemplate {
			t.Fatalf("a report media check was reported although the Workspace declares no print-template: %+v", check)
		}
	}
	notDeclared := false
	for _, fact := range report.NotEvaluated {
		if fact.Code == "report-media-not-declared" {
			notDeclared = true
		}
	}
	if !notDeclared {
		t.Fatalf("report.NotEvaluated = %+v", report.NotEvaluated)
	}
	if len(report.Reports) != 0 {
		t.Fatalf("reports = %+v", report.Reports)
	}
}
