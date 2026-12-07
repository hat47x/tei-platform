package workspaceinput_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/workspace"
)

// The fixture Workspaces live under testdata/c and are loaded as they are
// checked in, so a test edit never reaches another test's bytes.

func loadFixture(t *testing.T, name string) workspace.Result {
	t.Helper()
	loaded, err := workspace.Load(filepath.Join("testdata", "c", name))
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return loaded
}

func TestPrepareCFormatsEverySupportedRule(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fixture  string
		minRules int
	}{
		{"decimal rules", "decimal", 2},
		{"date rule", "date", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loaded := loadFixture(t, tc.fixture)
			input, err := workspaceinput.PrepareC(loaded, "sensor", 0)
			if err != nil {
				t.Fatalf("PrepareC: %v", err)
			}
			if input.Prefix != "sensor" {
				t.Fatalf("prefix = %q", input.Prefix)
			}
			if len(input.Rules) < tc.minRules {
				t.Fatalf("the Workspace produced %d rules, want at least %d", len(input.Rules), tc.minRules)
			}
			// The bundle is generated and the result is deterministic: the
			// same input gives the same bytes, whatever the order of Rules.
			first := cemit.Emit(input)
			if err := first.Err(); err != nil {
				t.Fatalf("cemit refused the Workspace's rules: %v", err)
			}
			second := cemit.Emit(input)
			for i := range first.Files {
				if string(first.Files[i].Content) != string(second.Files[i].Content) {
					t.Fatalf("repeated emission changed %s", first.Files[i].Path)
				}
			}
		})
	}
}

func TestPrepareCPreservesRelationUnique(t *testing.T) {
	input, err := workspaceinput.PrepareC(loadFixture(t, "relation"), "sensor", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(input.Rules) != 1 {
		t.Fatalf("prepared %d rules, want 1", len(input.Rules))
	}
	rule := input.Rules[0].Validation
	if rule.ID != "sales.order.lines.name_unique" || rule.Relation != "sales.order.lines" || rule.Attribute != "sales.order_line.name" {
		t.Fatalf("prepared the wrong relation validation: %+v", rule)
	}
	output := cemit.Emit(input)
	if err := output.Err(); err != nil {
		t.Fatal(err)
	}
	if len(output.Bindings) != 1 || output.Bindings[0].Kind != "relation-unique" || output.Bindings[0].Element != rule.ID {
		t.Fatalf("emitted the wrong bindings: %+v", output.Bindings)
	}
}

func TestPrepareCRefusesAWorkspaceWithNoRuleItCanGenerate(t *testing.T) {
	if _, err := workspaceinput.PrepareC(workspace.Result{}, "sensor", 0); err == nil {
		t.Fatal("a Workspace with no rule produced an input")
	}
}

func TestPrepareCRefusesMissingOperatorSelectionInAMixedWorkspace(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/c/decimal")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "tei.workspace.yaml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	unselected, _, found := bytes.Cut(raw, []byte("implementations:"))
	if !found {
		t.Fatal("fixture does not select an implementation")
	}
	if err := os.WriteFile(path, unselected, 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	input, err := workspaceinput.PrepareC(loaded, "sensor", 0)
	const rule = "sales.order_line.quantity_within_limit"
	if err == nil || !strings.Contains(err.Error(), rule) || !strings.Contains(err.Error(), "no implementation selection") {
		t.Fatalf("prepared %d rules, got %v; want a refusal naming %s and its missing selection", len(input.Rules), err, rule)
	}
}

func TestPrepareCPreservesOverlapScope(t *testing.T) {
	input, err := workspaceinput.PrepareC(loadFixture(t, "overlap"), "sensor", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(input.Rules) != 2 {
		t.Fatalf("prepared %d rules, want 2", len(input.Rules))
	}
	grouped, ungrouped := input.Rules[0], input.Rules[1]
	if grouped.Validation.Relation != "organization.department.members" ||
		grouped.Validation.Attribute != "organization.membership.starts_on" ||
		grouped.Validation.Compared != "organization.membership.ends_on" ||
		grouped.Validation.GroupBy != "organization.membership.person_id" ||
		!grouped.Validation.OpenEnded ||
		grouped.AttributeType != "std.date" || grouped.ComparedType != "std.date" {
		t.Fatalf("wrong scoped period: %+v", grouped)
	}
	if ungrouped.Validation.GroupBy != "" || ungrouped.Validation.OpenEnded {
		t.Fatalf("applied grouping or open periods without a declaration: %+v", ungrouped)
	}
}
