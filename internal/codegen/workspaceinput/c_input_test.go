package workspaceinput_test

import (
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

func TestPrepareCRefusesAWorkspaceWithNoRuleItCanGenerate(t *testing.T) {
	// The unimplemented fixture declares a within rule but selects no
	// implementation for its operator, so no rule in it can be lowered.
	loaded := loadFixture(t, "unimplemented")
	if _, err := workspaceinput.PrepareC(loaded, "sensor", 0); err == nil {
		t.Fatal("a Workspace with no generatable rule produced an input")
	}
}

// TestPrepareCCarriesTheDeclaredLimitsIntoTheBundle reads the relation
// rules' memory limits from the fixture manifests: a caller that sized its
// target's memory writes the limit into the Workspace, and the bundle the
// generator produces must hold that limit.
func TestPrepareCCarriesTheDeclaredLimitsIntoTheBundle(t *testing.T) {
	loaded := loadFixture(t, "unique")
	input, err := workspaceinput.PrepareC(loaded, "order", 0)
	if err != nil {
		t.Fatalf("PrepareC: %v", err)
	}
	out := cemit.Emit(input)
	if err := out.Err(); err != nil {
		t.Fatalf("cemit: %v", err)
	}
	header := string(out.File("order_rules.h"))
	if !strings.Contains(header, "#define TEI_UNIQUE_MAX_KEYS 8") {
		t.Fatalf("the bundle does not carry the Workspace's key limit:\n%s", header)
	}
}

// TestPrepareCCarriesTheDeclaredRowLimitIntoTheBundle does the same for the
// no-overlap rule's row limit.
func TestPrepareCCarriesTheDeclaredRowLimitIntoTheBundle(t *testing.T) {
	loaded := loadFixture(t, "overlap")
	input, err := workspaceinput.PrepareC(loaded, "members", 0)
	if err != nil {
		t.Fatalf("PrepareC: %v", err)
	}
	out := cemit.Emit(input)
	if err := out.Err(); err != nil {
		t.Fatalf("cemit: %v", err)
	}
	header := string(out.File("members_rules.h"))
	if !strings.Contains(header, "#define TEI_OVERLAP_MAX_ROWS 16") {
		t.Fatalf("the bundle does not carry the Workspace's row limit:\n%s", header)
	}
}

// TestPrepareCWithoutDeclaredLimitsKeepsTheDefaults leaves the limits at
// zero when the Workspace declares none, so the standard parts' defaults
// stand.
func TestPrepareCWithoutDeclaredLimitsKeepsTheDefaults(t *testing.T) {
	loaded := loadFixture(t, "decimal")
	input, err := workspaceinput.PrepareC(loaded, "sensor", 0)
	if err != nil {
		t.Fatalf("PrepareC: %v", err)
	}
	if input.MaxKeys != 0 || input.MaxRows != 0 {
		t.Fatalf("a Workspace with no declared limits produced %d/%d", input.MaxKeys, input.MaxRows)
	}
}

func TestPrepareCPreservesOverlapScope(t *testing.T) {
	input, err := workspaceinput.PrepareC(loadFixture(t, "overlap-scope"), "sensor", 0)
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
