package opsmanual

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The second change rewrites a rule the first change added. A manual that
// describes that procedure names two rules: the one it starts from and the one
// it creates. Comparing it with the shipped reference Workspace alone would
// report both as unresolved, because the reference Workspace declares neither —
// the first rule appears only after the first change, and the second only after
// the second. The comparison therefore runs against the two Workspace states the
// handbooks describe, and the difference between them is what this test fixes.
const (
	secondChangeManualRoot = "../../testdata/operations-manual/destination-order-change"

	firstChangeRuleDoc  = "../../testdata/destination-order-change/edit/unit-price.tei.md"
	secondChangeRuleDoc = "../../testdata/destination-order-change/edit/rewrite-unit-price.tei.md"

	firstChangeRegistration  = "    uses validation sales.order_line.unit_price_positive"
	secondChangeRegistration = "    uses validation sales.order_line.unit_price_non_negative"
	quantityRegistration     = "    uses validation sales.order_line.quantity_positive"
)

// copyReferenceWorkspace copies the shipped reference Workspace into a test
// directory, so a change can be applied without touching the checkout.
func copyReferenceWorkspace(t *testing.T) string {
	t.Helper()
	source := filepath.Join("..", "..", "reference", "workspace")
	target := t.TempDir()
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copy the reference Workspace: %v", err)
	}
	return target
}

func writeFileFrom(t *testing.T, source, destination string) {
	t.Helper()
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read %s: %v", source, err)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		t.Fatalf("create %s: %v", filepath.Dir(destination), err)
	}
	if err := os.WriteFile(destination, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", destination, err)
	}
}

func editApplication(t *testing.T, root, from, to string) {
	t.Helper()
	path := filepath.Join(root, "applications", "order-entry", "application.tei")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the application: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, from) {
		t.Fatalf("the application does not hold the line the change edits:\n%s", text)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, from, to, 1)), 0o644); err != nil {
		t.Fatalf("write the application: %v", err)
	}
}

// applyFirstChange performs the first handbook's three-file edit on a copy: the
// authoring language is already declared by the reference Workspace, so the
// change is the rule document and the application registration.
func applyFirstChange(t *testing.T, root string) {
	t.Helper()
	writeFileFrom(t, firstChangeRuleDoc, filepath.Join(root, "semantic", "sales", "unit-price.tei.md"))
	editApplication(t, root, quantityRegistration, quantityRegistration+"\n"+firstChangeRegistration)
}

// applySecondChange performs the second handbook's three-file rewrite on a copy
// that already carries the first change.
func applySecondChange(t *testing.T, root string) {
	t.Helper()
	writeFileFrom(t, secondChangeRuleDoc, filepath.Join(root, "semantic", "sales", "unit-price.tei.md"))
	editApplication(t, root, firstChangeRegistration, secondChangeRegistration)
	manifestPath := filepath.Join(root, "tei.workspace.yaml")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read the manifest: %v", err)
	}
	if strings.Contains(string(manifest), "operator: sales.non_negative") {
		t.Fatal("the reference manifest already selects the operator the second change adds")
	}
	updated := string(manifest) + "  - operator: sales.non_negative\n    use: tei.number.non-negative\n"
	if err := os.WriteFile(manifestPath, []byte(updated), 0o644); err != nil {
		t.Fatalf("write the manifest: %v", err)
	}
}

func designOf(t *testing.T, workspaceRoot string) Design {
	t.Helper()
	design, err := DesignFromWorkspace(workspaceRoot)
	if err != nil {
		t.Fatalf("DesignFromWorkspace(%s): %v", workspaceRoot, err)
	}
	return design
}

// unresolvedRules returns the manual-to-design unresolved-rule subjects.
func unresolvedRules(report Report) []string {
	var out []string
	for _, check := range report.Checks {
		if check.Direction == DirectionManualToDesign && check.Code == CheckUnresolvedRule {
			out = append(out, check.Subject)
		}
	}
	return out
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestTheSecondChangeManualNamesTheRuleItsRewriteCreates(t *testing.T) {
	reading, err := Read(secondChangeManualRoot, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(reading.Manuals) != 1 {
		t.Fatalf("manuals=%d, want the one second-change manual", len(reading.Manuals))
	}
	manual := reading.Manuals[0]
	if manual.ID != "destination-order-change-second-change" {
		t.Fatalf("manual id=%q", manual.ID)
	}
	if manual.Application != "order_entry" {
		t.Fatalf("application=%q, want order_entry so the checks run against that application", manual.Application)
	}
	if len(manual.Diagnostics) != 0 {
		t.Fatalf("the manual was not read cleanly: %+v", manual.Diagnostics)
	}
	if len(manual.Steps) != 16 {
		t.Fatalf("steps=%d, want the sixteen the manual documents", len(manual.Steps))
	}
	// The published guide's generated screen is the main procedure; the
	// reference form is only a supplement. Check identity, order and heading
	// independently, not just the number of rows.
	const mainProcedure = "Webの画面で同じ答えを見る"
	const supplement = "補足　書き換え後の参照フォームを試す"
	wantWebSteps := []struct {
		id, action, procedure string
	}{
		{"build-generated-web", "manual:build-generated-web", mainProcedure},
		{"verify-generated-binary", "manual:verify-generated-binary", mainProcedure},
		{"start-generated-web", "manual:start-generated-web", mainProcedure},
		{"check-generated-1001", "screen:generated-order-reader", mainProcedure},
		{"check-generated-1002", "screen:generated-order-reader", mainProcedure},
		{"check-generated-1003", "screen:generated-order-reader", mainProcedure},
		{"open-form", "screen:custom-submit", supplement},
		{"submit-row", "ui:selected-row", supplement},
	}
	webSteps := manual.Steps[8:]
	for i, want := range wantWebSteps {
		step := webSteps[i]
		if step.ID != want.id || step.Action.String() != want.action || step.Procedure != want.procedure || step.Line <= 0 {
			t.Fatalf("web step %d=%+v, want %s %s in %s with source line", i, step, want.id, want.action, want.procedure)
		}
	}

	// State 1: the first change is applied, the second is not. The rule the
	// second change rewrites exists; the rule it creates does not.
	beforeRoot := copyReferenceWorkspace(t)
	applyFirstChange(t, beforeRoot)
	beforeReport := Compare(reading, designOf(t, beforeRoot))
	beforeUnresolved := unresolvedRules(beforeReport)
	if containsString(beforeUnresolved, "sales.order_line.unit_price_positive") {
		t.Fatalf("the first change's rule is reported unresolved in the state the first change produces: %v", beforeUnresolved)
	}
	if !containsString(beforeUnresolved, "sales.order_line.unit_price_non_negative") {
		t.Fatalf("the rewrite's own rule is not reported as a candidate before the rewrite: %v", beforeUnresolved)
	}
	if got := len(beforeUnresolved); got != 1 {
		t.Fatalf("unresolved rules before the rewrite=%v, want exactly the one the rewrite creates", beforeUnresolved)
	}

	// State 2: both changes are applied. The rewritten rule resolves, and the
	// rule it replaced is gone — the manual's start-state rule is now the
	// unresolved one, which is the same fact read from the other side.
	afterRoot := copyReferenceWorkspace(t)
	applyFirstChange(t, afterRoot)
	applySecondChange(t, afterRoot)
	afterReport := Compare(reading, designOf(t, afterRoot))
	afterUnresolved := unresolvedRules(afterReport)
	if containsString(afterUnresolved, "sales.order_line.unit_price_non_negative") {
		t.Fatalf("the rewritten rule is still unresolved after the rewrite: %v", afterUnresolved)
	}
	if !containsString(afterUnresolved, "sales.order_line.unit_price_positive") {
		t.Fatalf("the replaced rule is not reported unresolved after the rewrite: %v", afterUnresolved)
	}
	if got := len(afterUnresolved); got != 1 {
		t.Fatalf("unresolved rules after the rewrite=%v, want exactly the replaced rule", afterUnresolved)
	}

	// A manual/screen action is not a resolved TEI subject. Both Workspace
	// states must expose the six main steps as discovery candidates, with their
	// source positions, rather than unresolved-subject checks.
	for _, report := range []Report{beforeReport, afterReport} {
		for _, step := range webSteps[:6] {
			count := 0
			for _, candidate := range report.Candidates {
				if candidate.ManualID == manual.ID && candidate.StepID == step.ID {
					count++
					if candidate.Kind != CandidateUndesignedAction || candidate.Subject != step.Action.String() || candidate.Procedure != step.Procedure || candidate.Line != step.Line {
						t.Fatalf("candidate for %s=%+v, want undesigned-action with source", step.ID, candidate)
					}
				}
			}
			if count != 1 {
				t.Fatalf("step %s: %d candidates, want exactly one", step.ID, count)
			}
			for _, check := range report.Checks {
				if check.ManualID == manual.ID && check.StepID == step.ID && strings.HasPrefix(check.Code, "unresolved-") {
					t.Fatalf("step %s unexpectedly resolved as a TEI subject: %+v", step.ID, check)
				}
			}
		}
	}

	// An unresolved rule is a candidate, not a defect: the report states the
	// boundary, so a reader cannot take the manual as a second source of meaning.
	limits := strings.Join(beforeReport.AuthorityLimits, "\n")
	for _, want := range []string{"acceptance", "read-only"} {
		if !strings.Contains(limits, want) {
			t.Fatalf("the report's authority limits do not name %q:\n%s", want, limits)
		}
	}
}
