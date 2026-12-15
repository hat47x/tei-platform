package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// Check the original line, column and bytes, not just a count of dependencies.
// Two uses of one attribute in different roles must keep both locations.
func checkMarkdownOperandSites(t *testing.T, root, path, id string, want ...[2]int) {
	t.Helper()
	raw, _, err := buildSourceIndexInspection(root, "semantic-attribute", id)
	if err != nil {
		t.Fatal(err)
	}
	doc := readRenameFile(t, root, path)
	for _, ref := range raw.(sourceIndexSubjectValue).References {
		if ref.ArtifactPath != path {
			continue
		}
		r := ref.Range
		if len(want) == 0 || ref.Role != sourceindex.RoleUsage ||
			r.Start.Line != want[0][0] || r.Start.Column != want[0][1] ||
			r.Validate([]byte(doc)) != nil || doc[r.Start.Offset:r.End.Offset] != id {
			t.Fatalf("%s: wrong Markdown operand: %+v; remaining sites %v", id, ref, want)
		}
		want = want[1:]
	}
	if len(want) != 0 {
		t.Fatalf("%s: missing Markdown operand at %s:%v", id, path, want)
	}
}

func TestSourceIndexMarkdownRuleOperands(t *testing.T) {
	example := func(name string) string { return filepath.Join("..", "..", "examples", name) }
	const dispatch = "semantic/dispatch/hold-reason-rules.tei.md"
	checkMarkdownOperandSites(t, example("dispatch-reasons"), dispatch, "dispatch.shipment.hold_reason", [2]int{18, 3})
	checkMarkdownOperandSites(t, example("dispatch-reasons"), dispatch, "dispatch.shipment.held_on", [2]int{18, 48})
	checkMarkdownOperandSites(t, example("stock-ledger"), "semantic/stock/movement-date-rules.tei.md", "stock.movement.counted_on", [2]int{12, 40})
	const period = "semantic/rentals/overlap-rules.tei.md"
	checkMarkdownOperandSites(t, example("rental-fleet"), period, "rentals.booking.ends_on", [2]int{17, 34})
	checkMarkdownOperandSites(t, example("rental-fleet"), period, "rentals.booking.vehicle", [2]int{19, 12})
	// A comparison and a named input, both followed by "if present".
	checkMarkdownOperandSites(t, example("regulation-governance"), "semantic/governance/governance-rules.tei.md",
		"governance.exception.revoked_on", [2]int{44, 49}, [2]int{47, 80})
}

func TestSourceIndexMarkdownNamedOperandRequiresItsContract(t *testing.T) {
	root := writeRenameWorkspace(t)
	addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"), "languages:\n  - tei.authoring/v1\n")
	const order = "semantic/sales/order.tei"
	writeWorkspaceFile(t, root, order, strings.Replace(readRenameFile(t, root, order), "}", "    attribute limit type std.integer\n}", 1))
	const path = "semantic/sales/limits.tei.md"
	const id = "sales.order.quantity"
	const doc = "数量 sales.order.quantity\n```text\nhigh: sales.order.quantity\n```\n" +
		"```tei\nnamespace sales\nrule sales.order.check:\n" +
		"  sales.order.limit is sales.inside high: sales.order.quantity low: sales.order.limit offset: -0.5 label: \"sales.order.quantity\" day: 2026-12-11 flag: true\n```\n"
	writeWorkspaceFile(t, root, path, strings.ReplaceAll(doc, "\n", "\r\n"))
	// The spelling alone cannot establish a read. The operator is in a
	// later document and its signature orders low before high.
	checkMarkdownOperandSites(t, root, path, id)
	writeWorkspaceFile(t, root, "semantic/sales/zz-operators.tei.md",
		"```tei\nnamespace sales\noperator sales.inside:\n  takes value: number\n"+
			"  takes low: number\n  takes high: number\n  takes offset: number\n  takes label: text\n  takes day: date\n  takes flag: truth\n```\n")
	checkMarkdownOperandSites(t, root, path, id, [2]int{8, 43})

	// Reassigning low in the exposed World cannot make its original
	// token point to the attribute actually written for high.
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	for _, ns := range loaded.World.Semantics {
		for _, rule := range ns.Validations {
			for i, input := range rule.Inputs {
				if input.Name == "low" {
					rule.Inputs[i].Value = id
					changed = true
				}
			}
		}
	}
	uses := loaded.MarkdownRuleSubjectUsages(sourceindex.Subject{Kind: "semantic-attribute", ID: id})
	if !changed || len(uses) != 1 || uses[0].Range.Start.Column != 43 {
		t.Fatalf("in-memory assignment invented a source usage: %+v", uses)
	}

	// If both assignments really name this attribute, keep both tokens
	// in source order, not in operator signature order.
	both := strings.Replace(doc, "low: sales.order.limit", "low: "+id, 1)
	writeWorkspaceFile(t, root, path, strings.ReplaceAll(both, "\n", "\r\n"))
	checkMarkdownOperandSites(t, root, path, id, [2]int{8, 43}, [2]int{8, 69})
}

func TestSourceIndexMarkdownTriggerDoesNotGrantRenameCoverage(t *testing.T) {
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "examples", "dispatch-reasons"), root)
	const path = "semantic/dispatch/hold-reason-rules.tei.md"
	const native = "semantic/dispatch/shipment.tei"
	const id = "dispatch.shipment.held_on"
	// No incidental prose, table or other unmatched token can cause refusal.
	writeWorkspaceFile(t, root, native, strings.Replace(readRenameFile(t, root, native), "// heldOn ", "// The hold date ", 1))
	const doc = "```tei\nnamespace dispatch\nrule dispatch.shipment.hold_reason_required:\n" +
		"  dispatch.shipment.hold_reason is required if dispatch.shipment.held_on\n```\n"
	writeWorkspaceFile(t, root, path, doc)
	before := map[string]string{}
	for _, file := range []string{"tei.workspace.yaml", native, path} {
		before[file] = readRenameFile(t, root, file)
	}
	checkMarkdownOperandSites(t, root, path, id, [2]int{4, 48})
	out, code := runRenamePlan(t, root, "semantic-attribute", id, "delayed_on", false)
	var result struct {
		Result struct{ Plan sourceedit.RenamePlan }
	}
	if code != 0 || json.Unmarshal([]byte(out), &result) != nil {
		t.Fatalf("rename-plan: %d %s", code, out)
	}
	p := result.Result.Plan
	offset := strings.Index(doc, id)
	if p.Complete || len(p.Occurrences) != 1 || len(p.Uncovered) != 1 ||
		p.Uncovered[0].ArtifactPath != path || p.Uncovered[0].Start != offset || p.Uncovered[0].End != offset+len(id) {
		t.Fatalf("trigger must remain uncovered: %+v", p)
	}
	out, code = runRenamePlan(t, root, "semantic-attribute", id, "delayed_on", true)
	if code != 1 || !strings.Contains(out, "RENAME_APPLY_REFUSED") {
		t.Fatalf("rename-plan -apply: %d %s", code, out)
	}
	for file, body := range before {
		if readRenameFile(t, root, file) != body {
			t.Fatalf("changed %s", file)
		}
	}
}
