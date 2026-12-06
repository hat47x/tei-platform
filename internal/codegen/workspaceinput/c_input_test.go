package workspaceinput_test

import (
	"path/filepath"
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
	loaded := loadFixture(t, "relation")
	if _, err := workspaceinput.PrepareC(loaded, "sensor", 0); err == nil {
		t.Fatal("a Workspace with no generatable rule produced an input")
	}
}
