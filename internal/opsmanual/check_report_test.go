package opsmanual

import (
	"sort"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/semantic"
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

// The comparison scope contract (independent review 2026-12-10, P0-1): the
// coverage flags and the manual-to-design checks follow one contract — only a
// manual whose declared application exists in the Workspace can resolve its
// report steps, so only those steps set a coverage flag — and with no manual
// read the design-to-manual inventories are not run and stated instead.

func TestReportSeamApplicationlessManualDoesNotCoverMedia(t *testing.T) {
	reading, design := loadReportFixture(t)
	reading.Manuals[0].Application = ""
	report := Compare(reading, design)
	for _, declaration := range report.Reports {
		if declaration.IssueCovered || declaration.ReissueCovered || declaration.CorrectCovered {
			t.Fatalf("a manual without an application set a coverage flag: %+v", declaration)
		}
	}
	for _, check := range report.Checks {
		if check.Code == CheckReportWithoutTemplate || check.Code == CheckUnresolvedReport {
			t.Fatalf("a manual without an application produced a report reference check: %+v", check)
		}
	}
	if len(report.Reports) != 3 {
		t.Fatalf("reports = %+v", report.Reports)
	}
}

func TestReportSeamUnknownApplicationManualDoesNotCoverMedia(t *testing.T) {
	reading, design := loadReportFixture(t)
	reading.Manuals[0].Application = "no_such_application"
	report := Compare(reading, design)
	for _, declaration := range report.Reports {
		if declaration.IssueCovered || declaration.ReissueCovered || declaration.CorrectCovered {
			t.Fatalf("a manual with an unknown application set a coverage flag: %+v", declaration)
		}
	}
	unknownApplication := false
	for _, check := range report.Checks {
		if check.Code == CheckUnknownApplication {
			unknownApplication = true
		}
		if check.Code == CheckReportWithoutTemplate || check.Code == CheckUnresolvedReport {
			t.Fatalf("a manual with an unknown application produced a report reference check: %+v", check)
		}
	}
	if !unknownApplication {
		t.Fatalf("the unknown application was not reported: %+v", report.Checks)
	}
}

func TestReportSeamWithoutManualsRunsNoInventory(t *testing.T) {
	reading := Reading{}
	design, err := DesignFromWorkspace(reportWorkspace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	report := Compare(reading, design)
	for _, check := range report.Checks {
		if check.Code == CheckReportIssueProcedureGap || check.Code == CheckGovernanceDecisionGap {
			t.Fatalf("an inventory gap was reported although no manual was read: %+v", check)
		}
	}
	notEvaluated := map[string]bool{}
	for _, fact := range report.NotEvaluated {
		notEvaluated[fact.Code] = true
	}
	for _, want := range []string{"no-manual-read", "report-inventory-not-run", "governance-workspace-not-read"} {
		if !notEvaluated[want] {
			t.Fatalf("notEvaluated is missing %q: %+v", want, report.NotEvaluated)
		}
	}
}

func TestReportSeamWithoutManualsStatesGovernanceInventoryNotRun(t *testing.T) {
	reading := Reading{}
	design, err := DesignFromWorkspace(reportWorkspace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	governance, err := GovernanceFromWorkspace("../../examples/regulation-governance")
	if err != nil {
		t.Fatalf("GovernanceFromWorkspace: %v", err)
	}
	report := Compare(reading, design.WithGovernance(governance))
	for _, check := range report.Checks {
		if check.Code == CheckGovernanceDecisionGap || check.Code == CheckReportIssueProcedureGap {
			t.Fatalf("an inventory gap was reported although no manual was read: %+v", check)
		}
	}
	notEvaluated := map[string]bool{}
	for _, fact := range report.NotEvaluated {
		notEvaluated[fact.Code] = true
	}
	if !notEvaluated["governance-inventory-not-run"] {
		t.Fatalf("notEvaluated is missing governance-inventory-not-run: %+v", report.NotEvaluated)
	}
	if notEvaluated["governance-workspace-not-read"] {
		t.Fatalf("the governance Workspace was read, so it must not be stated as not read: %+v", report.NotEvaluated)
	}
}

// TestPatternByIDResolvesAcrossApplications fixes the resolution contract:
// report patterns resolve across every application of the compared Workspace,
// not within the manual's own application (the same workspace-wide contract as
// rule and decision references).
func TestPatternByIDResolvesAcrossApplications(t *testing.T) {
	design := Design{patterns: map[string][]application.Pattern{
		"app_a": {{ID: "app_a.thing", Kind: application.PatternRecord}},
		"app_b": {{ID: "app_b.media", Kind: application.PatternRecord, PrintTemplate: "tpl"}},
	}}
	found, ok := patternByID(design, "app_b.media")
	if !ok || found.PrintTemplate != "tpl" {
		t.Fatalf("a pattern of another application was not resolved: %+v ok=%v", found, ok)
	}
	if _, ok := patternByID(design, "app_a.thing"); !ok {
		t.Fatalf("a pattern without a template was not found")
	}
	if _, ok := patternByID(design, "app_b.missing"); ok {
		t.Fatalf("an undeclared pattern was found")
	}
}

// The AI context is a separate projection and must not promote an unchecked
// report reference to declared. The six IDs and targets are independently
// taken from the fixture, including the two negative reference cases.
func TestReportSeamUnestablishedScopeAgreesWithContext(t *testing.T) {
	for _, app := range []string{"", "no_such_application"} {
		t.Run("application="+app, func(t *testing.T) {
			reading, design := loadReportFixture(t)
			reading.Manuals[0].Application = app
			report := Compare(reading, design)
			context := BuildContext(reading, design)
			want := map[string]string{
				"issue-lines":    "order_entry.lines",
				"reissue-lines":  "order_entry.lines",
				"issue-record":   "order_entry.record",
				"correct-record": "order_entry.record",
				"issue-plain":    "order_entry.plain",
				"typo-report":    "order_entry.lines_v2",
			}
			seen := map[string]Check{}
			for _, check := range report.Checks {
				if check.Code != CheckReportComparisonUnestablished {
					continue
				}
				if target, ok := want[check.StepID]; !ok || target != check.Subject || check.ComparisonCoverage != semantic.CoverageUnestablished ||
					check.Direction != DirectionManualToDesign || check.ManualID != "order-report-operations" || check.Line <= 0 {
					t.Fatalf("unestablished check = %+v", check)
				}
				if _, duplicate := seen[check.StepID]; duplicate {
					t.Fatalf("duplicate check for %s", check.StepID)
				}
				seen[check.StepID] = check
			}
			if len(seen) != len(want) {
				t.Fatalf("unestablished checks = %+v, want all six report steps", seen)
			}
			if len(context.Manuals) != 1 {
				t.Fatalf("manuals = %+v", context.Manuals)
			}
			count := 0
			for _, procedure := range context.Manuals[0].Procedures {
				for _, step := range procedure.Steps {
					check, ok := seen[step.StepID]
					citation := step.Citation
					if !ok || citation.Subject != check.Subject || citation.Declared || citation.ComparisonCoverage != semantic.CoverageUnestablished ||
						citation.MediaTemplate != "" || citation.Pattern != "" || citation.DeclaredIn != "" || citation.Detail != check.Detail ||
						step.Line != check.Line || procedure.Title != check.Procedure {
						t.Fatalf("context and check disagree: %+v / %+v", step, check)
					}
					count++
				}
			}
			if count != len(want) {
				t.Fatalf("context steps = %d, want %d", count, len(want))
			}
			for _, media := range report.Reports {
				if media.IssueCovered || media.ReissueCovered || media.CorrectCovered {
					t.Fatalf("unestablished scope covered media: %+v", media)
				}
			}
		})
	}
}

// A known application still uses the Workspace-wide report lookup, including
// references to a different application's print-template.
func TestReportSeamComparableManualKeepsWorkspaceWideResolution(t *testing.T) {
	reading, design := loadReportFixture(t)
	design.applications["another_app"] = true
	reading.Manuals[0].Application = "another_app"
	report := Compare(reading, design)
	context := BuildContext(reading, design)
	for _, check := range report.Checks {
		if check.Code == CheckReportComparisonUnestablished {
			t.Fatalf("comparable manual was not compared: %+v", check)
		}
	}
	wantMedia := map[string]struct {
		issue, reissue, correct bool
	}{
		"order_entry.lines":      {true, true, false},
		"order_entry.record":     {true, false, true},
		"order_entry.record_gap": {false, false, false},
	}
	if len(report.Reports) != len(wantMedia) {
		t.Fatalf("reports = %+v, want three media", report.Reports)
	}
	for _, media := range report.Reports {
		want, ok := wantMedia[media.Pattern]
		if !ok || media.Application != "order_entry" || media.Template != "order-lines" ||
			media.IssueCovered != want.issue || media.ReissueCovered != want.reissue || media.CorrectCovered != want.correct {
			t.Fatalf("cross-application media = %+v, want %+v", media, want)
		}
		delete(wantMedia, media.Pattern)
	}
	if len(wantMedia) != 0 {
		t.Fatalf("missing cross-application media: %+v", wantMedia)
	}
	if len(context.Manuals) != 1 {
		t.Fatalf("manuals = %+v", context.Manuals)
	}
	count := 0
	for _, procedure := range context.Manuals[0].Procedures {
		for _, step := range procedure.Steps {
			count++
			switch step.StepID {
			case "issue-lines", "reissue-lines", "issue-record", "correct-record":
				if !step.Citation.Declared || step.Citation.MediaTemplate != "order-lines" || step.Citation.ComparisonCoverage != "" {
					t.Fatalf("declared cross-application reference = %+v", step.Citation)
				}
			case "issue-plain", "typo-report":
				if step.Citation.Declared || step.Citation.ComparisonCoverage != "" {
					t.Fatalf("negative lookup is not an unestablished scope: %+v", step.Citation)
				}
			default:
				t.Fatalf("unexpected step: %+v", step)
			}
		}
	}
	if count != 6 {
		t.Fatalf("context steps = %d, want six", count)
	}
}

// An unchecked manual must not erase or borrow coverage from a comparable
// manual that names the same report. The two manual IDs keep their citations
// separate even when the step IDs and targets are identical.
func TestReportSeamMixedManualScopesKeepTheirOwnEvidence(t *testing.T) {
	reading, design := loadReportFixture(t)
	unknown := reading.Manuals[0]
	unknown.ID = "unknown-report-operations"
	unknown.Application = "no_such_application"
	reading.Manuals = append(reading.Manuals, unknown)
	report := Compare(reading, design)
	context := BuildContext(reading, design)

	want := map[string]struct {
		issue, reissue, correct bool
	}{
		"order_entry.lines":      {true, true, false},
		"order_entry.record":     {true, false, true},
		"order_entry.record_gap": {false, false, false},
	}
	if len(report.Reports) != len(want) {
		t.Fatalf("reports = %+v", report.Reports)
	}
	for _, media := range report.Reports {
		expected, ok := want[media.Pattern]
		if !ok || media.IssueCovered != expected.issue || media.ReissueCovered != expected.reissue || media.CorrectCovered != expected.correct {
			t.Fatalf("mixed-scope media = %+v, want %+v", media, expected)
		}
		delete(want, media.Pattern)
	}

	count := 0
	for _, check := range report.Checks {
		if check.Code == CheckReportComparisonUnestablished {
			if check.ManualID != unknown.ID || check.ComparisonCoverage != semantic.CoverageUnestablished {
				t.Fatalf("mixed-scope check = %+v", check)
			}
			count++
		}
	}
	if count != 6 {
		t.Fatalf("unestablished checks = %d, want six", count)
	}

	seen := map[string]bool{}
	for _, manual := range context.Manuals {
		for _, procedure := range manual.Procedures {
			for _, step := range procedure.Steps {
				if step.StepID != "issue-lines" {
					continue
				}
				if seen[manual.ManualID] || step.Citation.Subject != "order_entry.lines" {
					t.Fatalf("unexpected citation: %s %+v", manual.ManualID, step)
				}
				seen[manual.ManualID] = true
				switch manual.ManualID {
				case "order-report-operations":
					if !step.Citation.Declared || step.Citation.MediaTemplate != "order-lines" || step.Citation.ComparisonCoverage != "" {
						t.Fatalf("comparable citation = %+v", step.Citation)
					}
				case "unknown-report-operations":
					if step.Citation.Declared || step.Citation.MediaTemplate != "" || step.Citation.ComparisonCoverage != semantic.CoverageUnestablished {
						t.Fatalf("unestablished citation = %+v", step.Citation)
					}
				default:
					t.Fatalf("unexpected manual = %s", manual.ManualID)
				}
			}
		}
	}
	if len(seen) != 2 || !seen["order-report-operations"] || !seen["unknown-report-operations"] {
		t.Fatalf("missing mixed-scope citations: %+v", seen)
	}
}
