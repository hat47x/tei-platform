package workspace_test

import (
	"os"
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// writeDeclaredElementsWorkspace writes a Workspace declaring one period, one
// calendar, one effect rule and one run plan, so the Source Index can be asked
// where each of them is.
func writeDeclaredElementsWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, content string) {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: declared_elements\nformatVersion: 1\nsources:\n  - semantic\n")
	write("semantic/s/x.tei", `namespace s

data Order {
    attribute orderedon type std.date
}

capability s.close {
    input order s.order
    outcome closed s.order
    effect update s.order
}

calendar s.fiscal {
    fiscal-year starts month 4
    week starts monday
}

period s.month {
    data s.order
    business-date s.order.orderedon
    calendar s.fiscal
    states open closing closed
    closed-rejects update
}

effect-rule s.audit {
    on capability s.close
    stage after-commit
    effect update s.order
    via capability s.close
}

run-plan monthly_close {
    operation s.close
    key s.order.orderedon
    resume checkpoint
    output s.order
    autonomy attended
}
`)
	return root
}

// TestDeclaredElementsHaveASourcePosition is the regression test for #1130. The
// loader parsed and validated these four declarations but recorded no source
// for them, so the Source Index placed none of them: inspect reported every one
// as `not-indexed` with no sources, and a reader had no way to reach the line
// that declares a period or a run plan.
func TestDeclaredElementsHaveASourcePosition(t *testing.T) {
	root := writeDeclaredElementsWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatalf("source index: %v", err)
	}
	for _, subject := range []sourceindex.Subject{
		{Kind: "semantic-period", ID: "s.month"},
		{Kind: "semantic-calendar", ID: "s.fiscal"},
		{Kind: "semantic-effect-rule", ID: "s.audit"},
		{Kind: "semantic-run-plan", ID: "s.monthly_close"},
	} {
		references := index.ReferencesFor(subject)
		if len(references) == 0 {
			t.Errorf("%s %s has no source reference", subject.Kind, subject.ID)
			continue
		}
		found := false
		for _, reference := range references {
			if reference.Role != sourceindex.RoleDefinition {
				continue
			}
			found = true
			if reference.ArtifactPath != "semantic/s/x.tei" {
				t.Errorf("%s is placed in %q", subject.ID, reference.ArtifactPath)
			}
			// A definition that points at line 1 column 1 for every subject is
			// the loader's legacy point location, not the declaration's own
			// anchor: the two are different claims.
			if reference.Range.Start.Line <= 1 {
				t.Errorf("%s points at line %d; the declaration's own anchor was not used",
					subject.ID, reference.Range.Start.Line)
			}
		}
		if !found {
			t.Errorf("%s has references but no definition role", subject.ID)
		}
	}
}

// TestDeclaredElementsAreCountedInTheCatalog keeps the coverage visible: the
// catalog counted zero periods and zero run plans while the Workspace declared
// them, so a reader could not tell "not declared" from "not read".
func TestDeclaredElementsAreCountedInTheCatalog(t *testing.T) {
	root := writeDeclaredElementsWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	// The World is what the counts are derived from; reading it here keeps the
	// test independent of the CLI projection.
	periods, runPlans, calendars, rules := 0, 0, 0, 0
	for _, namespace := range loaded.World.Semantics {
		periods += len(namespace.Periods)
		runPlans += len(namespace.RunPlans)
		calendars += len(namespace.Calendars)
		rules += len(namespace.EffectRules)
	}
	if periods != 1 || runPlans != 1 || calendars != 1 || rules != 1 {
		t.Fatalf("periods=%d runPlans=%d calendars=%d rules=%d; the fixture declares one of each",
			periods, runPlans, calendars, rules)
	}
}
