package opsmanual

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/operations"
)

// TestCompareLeavesStepsOfAnUnknownApplicationUnchecked fixes the direction
// semantics: a manual that names an application the Workspace does not declare
// is reported once, and its steps are not also reported as unresolved subjects
// of an application that does not exist.
func TestCompareLeavesStepsOfAnUnknownApplicationUnchecked(t *testing.T) {
	const content = `---
manual: desk-operations
application: unknown_app
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| receive | operation:order_entry.create.sales.order | ok | - |\n" +
		"```\n"
	root := writeManual(t, "unknown.ops.md", content)
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	design, err := DesignFromWorkspace(referenceSpace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	report := Compare(reading, design)

	got := checkKeys(report.Checks)
	foundUnknown := false
	for _, key := range got {
		if key == "manual-to-design|unknown-application|unknown_app" {
			foundUnknown = true
		}
		if strings.Contains(key, "unresolved-") {
			t.Fatalf("a step of an unknown application was reported as unresolved: %v", got)
		}
	}
	if !foundUnknown {
		t.Fatalf("checks = %v, want the unknown-application report", got)
	}
	if !contains(report.NotGenerated, "desk-operations", "receive", "manual-application-not-comparable") {
		t.Fatalf("notGenerated = %+v", report.NotGenerated)
	}
}

// TestCompareStatesScenarioStepIDCollisions fixes the concatenation boundary:
// `manual-step` is not injective while both ids may carry hyphens, so a
// collision is stated per step instead of letting the scenario reader fail on a
// duplicate id or letting a later step overwrite an earlier one.
func TestCompareStatesScenarioStepIDCollisions(t *testing.T) {
	const first = `---
manual: a-b
application: order_entry
---
## 受付
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| c | operation:order_entry.read.sales.order | ok | - |\n" +
		"```\n"
	const second = `---
manual: a
application: order_entry
---
## 照会
` + "```tei-ops-step\n" +
		"| step id | action | expect | note |\n" +
		"| --- | --- | --- | --- |\n" +
		"| b-c | operation:order_entry.read.sales.order | ok | - |\n" +
		"```\n"
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "one.ops.md"), []byte(first), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "two.ops.md"), []byte(second), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	reading, err := Read(root, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	design, err := DesignFromWorkspace(referenceSpace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	report := Compare(reading, design)

	if len(report.GeneratedScenarios) != 0 {
		t.Fatalf("generated scenarios = %+v", report.GeneratedScenarios)
	}
	var reasons []string
	for _, entry := range report.NotGenerated {
		reasons = append(reasons, entry.Reason)
	}
	sort.Strings(reasons)
	if len(reasons) != 2 || reasons[0] != "scenario-step-id-collision" || reasons[1] != "scenario-step-id-collision" {
		t.Fatalf("notGenerated reasons = %v", reasons)
	}
}

// TestCompareReportsGapsOnlyForApplicationsTheManualsClaim fixes the scope of
// the design-to-manual direction: an application no manual of this root mentions
// is not a gap of this manual set.
func TestCompareReportsGapsOnlyForApplicationsTheManualsClaim(t *testing.T) {
	reading := Reading{
		SchemaVersion: ReadingSchemaVersion,
		Revision:      "sha256:fixture",
		Manuals: []Manual{{
			ID: "desk-operations", Application: "covered_app", Path: "desk.ops.md",
			Steps: []Step{{
				ID: "read-order", Procedure: "照会", Expect: "ok",
				Action: Action{Kind: ActionOperation, Target: "covered_app.list.data"},
			}},
		}},
	}
	design := Design{
		applications: map[string]bool{"covered_app": true, "uncovered_app": true},
		surfaces: map[string]operations.OperationSurface{
			"covered_app": {Application: "covered_app", Operations: []operations.Operation{
				{ID: "covered_app.list.data", Kind: "list", Target: "data"},
			}},
			"uncovered_app": {Application: "uncovered_app", Operations: []operations.Operation{
				{ID: "uncovered_app.read.data", Kind: "read", Target: "data"},
			}},
		},
		patterns:    map[string][]application.Pattern{},
		validations: map[string]bool{},
		queries:     map[string]bool{},
		outcomes:    map[string][]string{},
	}
	report := Compare(reading, design)
	if len(report.Checks) != 0 {
		t.Fatalf("checks = %v, want none: the only manual covers covered_app and no operation is missing", report.Checks)
	}
}

// testDesignForProse is the synthetic design the prose check test resolves
// against: one application, one derived operation, no patterns or rules.
func testDesignForProse() Design {
	return Design{
		applications: map[string]bool{"covered_app": true},
		surfaces: map[string]operations.OperationSurface{
			"covered_app": {Application: "covered_app", Operations: []operations.Operation{
				{ID: "covered_app.list.data", Kind: "list", Target: "data"},
			}},
		},
		patterns:    map[string][]application.Pattern{},
		validations: map[string]bool{"sales.order_line.quantity_positive": true},
		queries:     map[string]bool{"covered_app.recent": true},
		outcomes:    map[string][]string{},
	}
}
