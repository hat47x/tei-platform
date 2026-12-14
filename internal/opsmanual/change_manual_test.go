package opsmanual

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The two change handbooks are read as one asset directory: the first change
// adds a rule and the second rewrites it, so the pair names two different rules
// at the same position. Comparing them with the shipped reference Workspace
// alone would report both as unresolved, because the reference Workspace
// declares neither — the first rule appears only after the first change, and the
// second only after the second. The comparison therefore runs against the three
// Workspace states the handbooks describe, and the difference between them is
// what these tests fix.
const (
	changeManualRoot = "../../testdata/operations-manual/destination-order-change"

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

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestTheSecondChangeManualNamesTheRuleItsRewriteCreates(t *testing.T) {
	reading, err := Read(changeManualRoot, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(reading.Manuals) != 2 {
		t.Fatalf("manuals=%d, want the first-change and second-change manuals", len(reading.Manuals))
	}
	manual := manualByID(t, reading, "destination-order-change-second-change")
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
	beforeUnresolved := unresolvedRulesOf(beforeReport, manual.ID)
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
	afterUnresolved := unresolvedRulesOf(afterReport, manual.ID)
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

// manualByID returns the one manual with the given asset id.
func manualByID(t *testing.T, reading Reading, id string) Manual {
	t.Helper()
	for _, manual := range reading.Manuals {
		if manual.ID == id {
			return manual
		}
	}
	t.Fatalf("the reading has no manual %q: %+v", id, reading.Manuals)
	return Manual{}
}

// unresolvedRulesOf returns the manual-to-design unresolved-rule subjects for
// one manual, so two manuals read together do not blur into one list.
func unresolvedRulesOf(report Report, manualID string) []string {
	var out []string
	for _, check := range report.Checks {
		if check.Direction != DirectionManualToDesign || check.Code != CheckUnresolvedRule {
			continue
		}
		if check.ManualID == manualID {
			out = append(out, check.Subject)
		}
	}
	return out
}

// distinctProcedures returns the procedure titles a manual publishes, in the
// order the document states them.
func distinctProcedures(manual Manual) []string {
	out := make([]string, 0, len(manual.Procedures))
	for _, procedure := range manual.Procedures {
		out = append(out, procedure.Title)
	}
	return out
}

// guideNumberedProcedures returns the titles of the guide's numbered steps
// ("## 0. 表を作り、明細を入れる" -> "表を作り、明細を入れる"), in order. The manual is
// a reading of the guide, so its procedures must follow these. A guide that
// gains, drops or renames a step fails the comparison below instead of leaving
// the manual quietly stale.
func guideNumberedProcedures(t *testing.T, guidePath string) []string {
	t.Helper()
	data, err := os.ReadFile(guidePath)
	if err != nil {
		t.Fatalf("read %s: %v", guidePath, err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "## ") {
			continue
		}
		title := strings.TrimPrefix(line, "## ")
		dot := strings.Index(title, ". ")
		if dot < 0 {
			continue
		}
		// Only a numeric step number makes a numbered heading.
		number := title[:dot]
		if number == "" || strings.Trim(number, "0123456789") != "" {
			continue
		}
		out = append(out, title[dot+2:])
	}
	return out
}

func sortedStringsEqual(values, want []string) bool {
	if len(values) != len(want) {
		return false
	}
	sortedValues := append([]string(nil), values...)
	sortedWant := append([]string(nil), want...)
	sort.Strings(sortedValues)
	sort.Strings(sortedWant)
	for i := range sortedValues {
		if sortedValues[i] != sortedWant[i] {
			return false
		}
	}
	return true
}

// TestTheFirstChangeManualNamesTheRuleItsAdditionCreates fixes the first
// handbook as an operations manual, and fixes the pair with the second: the
// first change adds a rule, the second rewrites it, and the unresolved subject
// swaps between them according to the Workspace state. The expectations are
// derived from the shipped guide and the reference Workspace, not from the
// manual's prose.
func TestTheFirstChangeManualNamesTheRuleItsAdditionCreates(t *testing.T) {
	reading, err := Read(changeManualRoot, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	first := manualByID(t, reading, "destination-order-change-first-change")
	if first.Application != "order_entry" {
		t.Fatalf("application=%q, want order_entry so the checks run against that application", first.Application)
	}
	if len(first.Diagnostics) != 0 {
		t.Fatalf("the manual was not read cleanly: %+v", first.Diagnostics)
	}

	// The procedures follow the guide's numbered steps, in order. The
	// reference-form supplement is published between steps 5 and 6, so the
	// check is a subsequence: every numbered step appears, in order, and none
	// is missing.
	guideProcedures := guideNumberedProcedures(t, filepath.Join("..", "..", "docs", "first-change.md"))
	if len(guideProcedures) != 7 {
		t.Fatalf("docs/first-change.md has %d numbered steps but the manual reads seven: %v\n"+
			"when a guide step is added, removed or renamed, update testdata/operations-manual/destination-order-change/first-change.ops.md in the same change",
			len(guideProcedures), guideProcedures)
	}
	manualProcedures := distinctProcedures(first)
	searchFrom := 0
	for _, want := range guideProcedures {
		found := -1
		for i := searchFrom; i < len(manualProcedures); i++ {
			if manualProcedures[i] == want {
				found = i
				break
			}
		}
		if found < 0 {
			t.Fatalf("the manual has no procedure %q after position %d: %v\n"+
				"the manual is a reading of docs/first-change.md; add the section to testdata/operations-manual/destination-order-change/first-change.ops.md",
				want, searchFrom, manualProcedures)
		}
		searchFrom = found + 1
	}
	if !containsString(manualProcedures, "補足　参照フォームで認証と一意性を確かめる") {
		t.Fatalf("the manual does not carry the guide's reference-form supplement: %v", manualProcedures)
	}
	if len(first.Steps) != 21 {
		t.Fatalf("steps=%d, want the twenty-one the manual documents", len(first.Steps))
	}
	for _, step := range first.Steps {
		if step.ID == "" || step.Line <= 0 {
			t.Fatalf("step %+v has no id or source line", step)
		}
	}

	// The rules the guide reads before it edits anything are declared by the
	// reference Workspace, so the manual's reference to them is resolved in
	// every state. Only the rule the addition creates is a candidate.
	state0 := copyReferenceWorkspace(t)
	design := designOf(t, state0)
	for _, id := range []string{"sales.order_line.quantity_positive", "sales.order.lines.line_number_unique"} {
		if !design.validations[id] {
			t.Fatalf("%s is not declared by the reference Workspace, so the manual's start-state step is stale", id)
		}
	}
	if design.validations["sales.order_line.unit_price_positive"] {
		t.Fatal("the reference Workspace already declares the rule the first change adds")
	}

	// Three states, two manuals. The first change's rule is unresolved until the
	// first change runs, then resolves; the second change's rule is unresolved
	// until the second change runs. After the second change the first change's
	// rule is unresolved again, because it was replaced — the same fact read from
	// the rewritten side.
	const (
		firstRule  = "sales.order_line.unit_price_positive"
		secondRule = "sales.order_line.unit_price_non_negative"
	)
	states := []struct {
		name         string
		build        func(t *testing.T) string
		firstManual  []string
		secondManual []string
	}{
		{
			name:         "reference copy, no change",
			build:        func(t *testing.T) string { return copyReferenceWorkspace(t) },
			firstManual:  []string{firstRule},
			secondManual: []string{firstRule, secondRule},
		},
		{
			name: "first change applied",
			build: func(t *testing.T) string {
				root := copyReferenceWorkspace(t)
				applyFirstChange(t, root)
				return root
			},
			firstManual:  nil,
			secondManual: []string{secondRule},
		},
		{
			name: "both changes applied",
			build: func(t *testing.T) string {
				root := copyReferenceWorkspace(t)
				applyFirstChange(t, root)
				applySecondChange(t, root)
				return root
			},
			firstManual:  []string{firstRule},
			secondManual: []string{firstRule},
		},
	}
	for _, state := range states {
		report := Compare(reading, designOf(t, state.build(t)))
		if got := unresolvedRulesOf(report, first.ID); !sortedStringsEqual(got, state.firstManual) {
			t.Fatalf("%s: the first-change manual reports unresolved rules %v, want %v", state.name, got, state.firstManual)
		}
		if got := unresolvedRulesOf(report, "destination-order-change-second-change"); !sortedStringsEqual(got, state.secondManual) {
			t.Fatalf("%s: the second-change manual reports unresolved rules %v, want %v", state.name, got, state.secondManual)
		}
		// The generated web steps name screens, not TEI subjects: they are
		// discovery candidates in every state, never unresolved checks.
		for _, step := range first.Steps {
			if !strings.HasPrefix(step.Action.String(), "screen:") && !strings.HasPrefix(step.Action.String(), "ui:") {
				continue
			}
			count := 0
			for _, candidate := range report.Candidates {
				if candidate.ManualID == first.ID && candidate.StepID == step.ID {
					count++
					if candidate.Kind != CandidateUndesignedAction {
						t.Fatalf("%s: candidate for %s=%+v, want undesigned-action", state.name, step.ID, candidate)
					}
				}
			}
			if count != 1 {
				t.Fatalf("%s: step %s: %d candidates, want exactly one", state.name, step.ID, count)
			}
		}
	}
}
