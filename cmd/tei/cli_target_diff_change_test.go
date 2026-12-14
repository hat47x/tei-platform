package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The generation diff explains a changed rule, not only added and removed
// members: the same Attribute keeps the same generated file path, and the
// file's bytes must be reported as changed. The plan reports it without writing
// the changed member, so a caller can review the regeneration before
// publishing it.
func TestTargetPlanReportsAChangedMemberAfterTheRuleChanges(t *testing.T) {
	workspaceRoot := exampleWorkspace(t, "")
	outDir := filepath.Join(t.TempDir(), "app")

	generate := func(rule string) (int, targetEnvelope) {
		return runTarget(t,
			"-workspace", workspaceRoot,
			"-out", outDir,
			"-rule", rule,
			"-no-checkout")
	}
	if code, envelope := generate("stock.item.quantity_positive"); code != 0 || !envelope.OK {
		t.Fatalf("the first generation failed: code=%d error=%+v", code, envelope.Error)
	}

	// The generated member is named by the Attribute and its bytes name the
	// Rule ID. Read the published bytes before the edit so the test can prove
	// the plan left them alone.
	member := filepath.Join(outDir, "quantity_is_positive.go")
	before, err := os.ReadFile(member)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), "stock.item.quantity_positive") {
		t.Fatalf("the generated member does not name the original rule:\n%s", before)
	}

	// Rename the Rule, keeping the same Attribute and predicate. The generated
	// file path stays the same (it comes from the Attribute); the file's bytes
	// change because they name the Rule.
	rulesPath := filepath.Join(workspaceRoot, "semantic", "stock", "c-rules.tei.md")
	rules, err := os.ReadFile(rulesPath)
	if err != nil {
		t.Fatal(err)
	}
	const oldRule = "rule stock.item.quantity_positive:"
	const newRule = "rule stock.item.quantity_nonnegative_check:"
	if strings.Count(string(rules), oldRule) != 1 {
		t.Fatalf("the fixture has no unique original rule:\n%s", rules)
	}
	edited := strings.Replace(string(rules), oldRule, newRule, 1)
	if err := os.WriteFile(rulesPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	code, planned := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "stock.item.quantity_nonnegative_check",
		"-plan", "-no-checkout")
	if code != 0 || !planned.OK {
		t.Fatalf("the plan failed: code=%d error=%+v", code, planned.Error)
	}
	if planned.Result.Plan == nil || !planned.Result.Plan.Previous {
		t.Fatalf("the plan does not report the published generation: %+v", planned.Result.Plan)
	}
	changed := planned.Result.Diff.Changed
	want := []string{"app.go", "quantity_is_positive.go"}
	if len(changed) != len(want) {
		t.Fatalf("changed=%v, want exactly %v", changed, want)
	}
	for i := range want {
		if changed[i] != want[i] {
			t.Fatalf("changed=%v, want exactly %v", changed, want)
		}
	}
	if len(planned.Result.Diff.Added) != 0 || len(planned.Result.Diff.Removed) != 0 {
		t.Fatalf("the rename added or removed a member: diff=%+v", planned.Result.Diff)
	}
	after, err := os.ReadFile(member)
	if err != nil || string(after) != string(before) {
		t.Fatalf("the plan changed the published member: err=%v\nbefore:\n%s\nafter:\n%s", err, before, after)
	}

	// The same generation publishes the change, and the member now names the
	// edited rule.
	if code, envelope := generate("stock.item.quantity_nonnegative_check"); code != 0 || !envelope.OK {
		t.Fatalf("the second generation failed: code=%d error=%+v", code, envelope.Error)
	}
	afterPublish, err := os.ReadFile(member)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(afterPublish), "stock.item.quantity_nonnegative_check") {
		t.Fatalf("the published member still names the old rule:\n%s", afterPublish)
	}
}
