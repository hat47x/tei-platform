package main

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/sourceindex"
)

type namedRuleInputLinkWire struct {
	Role      string
	From      sourceindex.Subject
	To        sourceindex.Subject
	Resolved  bool
	InputName string
}

type namedRuleInputLocationWire struct {
	SnapshotFingerprint string
	Validation          operations.CatalogValidation
	Incoming            []namedRuleInputLinkWire
	Outgoing            []namedRuleInputLinkWire
	Attention           operations.ModelAttention
	Coverage            operations.ModelLocationCoverage
}

func readNamedRuleInputModelCLI[T any](t *testing.T, args ...string) T {
	t.Helper()
	out, err := exec.Command(sharedCLIBinary(t), args...).CombinedOutput()
	var envelope struct {
		OK     bool
		Result T
	}
	if err != nil || json.Unmarshal(out, &envelope) != nil || !envelope.OK {
		t.Fatalf("model %q: %v: %s", args, err, out)
	}
	return envelope.Result
}

func locateNamedRuleInputCLI(t *testing.T, root, kind, id, fp string) namedRuleInputLocationWire {
	t.Helper()
	args := []string{"model", "locate", "-workspace", root, "-subject-kind", kind, "-subject-id", id}
	if fp != "" {
		args = append(args, "-expected-fingerprint", fp)
	}
	return readNamedRuleInputModelCLI[namedRuleInputLocationWire](t, args...)
}

// The expected dependencies are transcribed from the public rule source, not
// from the location or an index. Both directions must report the same name.
func TestModelLocateNamedRuleInputPublicGovernance(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "regulation-governance")
	for _, row := range []struct{ rule, attr, name string }{
		{"governance.exception.evaluated_before_revocation", "governance.exception.revoked_on", "cutoff"},
		{"governance.exception.requester_differs_from_approver", "governance.exception.approved_by", "other"},
	} {
		t.Run(row.name, func(t *testing.T) {
			want := namedRuleInputLinkWire{"validation-input-attribute", sourceindex.Subject{Kind: "semantic-validation", ID: row.rule},
				sourceindex.Subject{Kind: "semantic-attribute", ID: row.attr}, true, row.name}
			loc := locateNamedRuleInputCLI(t, root, want.To.Kind, want.To.ID, "")
			rule := locateNamedRuleInputCLI(t, root, want.From.Kind, want.From.ID, loc.SnapshotFingerprint)
			if !slices.Contains(loc.Incoming, want) || !slices.Contains(rule.Outgoing, want) {
				t.Fatalf("missing %v on one or both sides: incoming=%+v outgoing=%+v", want, loc.Incoming, rule.Outgoing)
			}
			if !slices.Contains(loc.Coverage.Derived, want.Role) || !loc.Validation.OK || loc.Attention.NeedsAttention {
				t.Fatalf("valid rule input lacks coverage or gained an error: %+v", loc)
			}
		})
	}
	other := locateNamedRuleInputCLI(t, root, "semantic-attribute", "governance.approval.revoked_on", "")
	if len(other.Incoming) != 0 {
		t.Fatalf("same-spelled attribute of another Data inherited links: %+v", other.Incoming)
	}
}

func TestModelLocateNamedRuleInputAliasesAndUnresolved(t *testing.T) {
	const id = "sales.order.quantity"
	const ruleID = "sales.order.check"
	const operator = "operator sales.inside:\n  takes value: number\n  takes left: number\n  takes right: number\n  takes note: text\n"
	for _, tc := range []struct {
		name, signature, right      string
		leftResolved, rightResolved bool
		unresolved                  int
	}{
		{"same attribute in three roles", operator, id, true, true, 0},
		{"target not declared", operator, "sales.order.unknown", true, false, 1},
		{"operator not declared", "", id, false, false, 2},
		{"operator input not declared", strings.Replace(operator, "takes right", "takes upper", 1), id, false, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeRenameWorkspace(t)
			addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"), "languages:\n  - tei.authoring/v1\n")
			writeWorkspaceFile(t, root, "semantic/sales/limits.tei.md", "\x60\x60\x60tei\nnamespace sales\nrule "+ruleID+":\n  "+
				id+" is sales.inside right: "+tc.right+" left: "+id+" note: \""+id+"\"\n\x60\x60\x60\n")
			if tc.signature != "" {
				writeWorkspaceFile(t, root, "semantic/sales/zz-operators.tei.md", "\x60\x60\x60tei\nnamespace sales\n"+tc.signature+"\x60\x60\x60\n")
			}
			const role = "validation-input-attribute"
			rule := locateNamedRuleInputCLI(t, root, "semantic-validation", ruleID, "")
			from := sourceindex.Subject{Kind: "semantic-validation", ID: ruleID}
			attr := sourceindex.Subject{Kind: "semantic-attribute", ID: id}
			want := []namedRuleInputLinkWire{
				{"validation-attribute", from, attr, true, ""},
				{role, from, attr, tc.leftResolved, "left"},
				{role, from, sourceindex.Subject{Kind: attr.Kind, ID: tc.right}, tc.rightResolved, "right"},
			}
			if !slices.Equal(rule.Outgoing, want) {
				t.Fatalf("outgoing=%+v want %+v: no implicit subject copy, quoted value, or merged alias", rule.Outgoing, want)
			}
			pos := locateNamedRuleInputCLI(t, root, attr.Kind, attr.ID, rule.SnapshotFingerprint)
			for _, link := range want {
				if slices.Contains(pos.Incoming, link) != (link.To == attr) {
					t.Fatalf("incoming=%+v did not preserve the matching typed edges", pos.Incoming)
				}
			}
			overview := readNamedRuleInputModelCLI[operations.ModelOverview](t, "model", "overview", "-workspace", root,
				"-expected-fingerprint", rule.SnapshotFingerprint)
			unresolved := func(a operations.ModelAttention) int {
				for _, r := range a.UnresolvedReferencesByRole {
					if r.Kind == role {
						return r.Count
					}
				}
				return 0
			}
			if unresolved(rule.Attention) != tc.unresolved || unresolved(overview.Totals) != tc.unresolved {
				t.Fatalf("rule/overview should both retain %d unresolved input links: %+v / %+v", tc.unresolved, rule.Attention, overview.Totals)
			}
			if tc.unresolved > 0 && (!rule.Attention.NeedsAttention || !overview.Totals.NeedsAttention) {
				t.Fatalf("unresolved input links are not called out for correction")
			}
		})
	}
}
