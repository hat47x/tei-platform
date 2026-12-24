package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeRenameWorkspace writes the two-file fixture into a temp directory and
// returns the root. The manifest declares `semantic` as its only source root,
// so the loader reads the same two files the plan will touch.
func writeRenameWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":            "workspace: rename-fixture\nformatVersion: 1\nsources:\n  - semantic\n",
		"semantic/sales/order.tei":      "namespace sales\n\ndata Order {\n    attribute orderId type std.identifier\n    attribute quantity type std.integer\n}\n",
		"semantic/sales/validation.tei": "namespace sales\n\nvalidation sales.order.quantity_positive positive {\n    attribute sales.order.quantity\n}\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// runRenamePlan invokes the command body the way main.go does and returns its
// output and exit code.
func runRenamePlan(t *testing.T, root, kind, id, to string, apply bool) (string, int) {
	t.Helper()
	var out strings.Builder
	code, _ := runRenamePlanCommand(renamePlanInputs{
		Workspace:   root,
		SubjectKind: kind,
		SubjectID:   id,
		To:          to,
		Apply:       apply,
	}, &out)
	return out.String(), code
}

// readRenameFile reads one fixture file back.
func readRenameFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestRenamePlanAnswersThePlanWithoutWriting checks the default: the command
// answers where the identifier is written and touches nothing. Planning and
// applying are two decisions, and a caller that only wanted to read the plan
// must not have its Source rewritten.
func TestRenamePlanAnswersThePlanWithoutWriting(t *testing.T) {
	root := writeRenameWorkspace(t)

	out, code := runRenamePlan(t, root, "semantic-attribute", "sales.order.quantity", "amount", false)
	if code != 0 {
		t.Fatalf("rename-plan: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "\"applied\": false") {
		t.Fatalf("the answer does not say the plan stayed unapplied: %s", out)
	}
	if !strings.Contains(out, "\"to\": \"amount\"") {
		t.Fatalf("the answer does not carry the proposed spelling: %s", out)
	}
	declaration := readRenameFile(t, root, "semantic/sales/order.tei")
	if strings.Contains(declaration, "amount") {
		t.Fatalf("the plan wrote something: %s", declaration)
	}
}

// TestRenamePlanApplyWritesAndKeepsTheRuleName checks -apply: a matching plan
// writes every occurrence — the declaration in its own file and the use in
// the rule — and the rule's own name, which merely contains the identifier as
// a prefix, is untouched.
func TestRenamePlanApplyWritesAndKeepsTheRuleName(t *testing.T) {
	root := writeRenameWorkspace(t)

	out, code := runRenamePlan(t, root, "semantic-attribute", "sales.order.quantity", "amount", true)
	if code != 0 {
		t.Fatalf("rename-plan -apply: code=%d out=%s", code, out)
	}
	if !strings.Contains(out, "\"applied\": true") {
		t.Fatalf("the answer does not say the plan was applied: %s", out)
	}
	declaration := readRenameFile(t, root, "semantic/sales/order.tei")
	if !strings.Contains(declaration, "attribute amount type std.integer") {
		t.Fatalf("the declaration was not renamed: %s", declaration)
	}
	usage := readRenameFile(t, root, "semantic/sales/validation.tei")
	// The use keeps its qualifier; a bare `attribute amount` would not parse.
	if !strings.Contains(usage, "attribute sales.order.amount\n") {
		t.Fatalf("the use was not renamed with its qualifier kept: %s", usage)
	}
	if !strings.Contains(usage, "quantity_positive") {
		t.Fatalf("the rule's own name was touched: %s", usage)
	}
}

// The refusal must name a flag that exists, or following it fails again.
func TestRenamePlanWithoutANewNameNamesTheRealFlag(t *testing.T) {
	r := ciTei(t, "rename-plan", "-workspace", writeRenameWorkspace(t), "-subject-kind", "semantic-attribute", "-subject-id", "sales.order.quantity")
	if r.code == 0 || !strings.Contains(r.out, "rename-plan requires -new-name") {
		t.Fatalf("code=%d output=%s", r.code, r.out)
	}
}
