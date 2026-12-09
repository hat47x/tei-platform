package workspace_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/syntax"
)

// repoRootForEffectRules resolves the repository root the same way
// loader_test.go's repoRoot does.
func repoRootForEffectRules(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// The shipped example carries the only authored effect rules and run plan, so
// the kinds #7833 introduced are exercised here rather than in the reference
// Workspace. The expectation counts the anchors BY KIND and asserts the exact
// identities, written from the example's own declarations. A count floor alone
// would have passed before #7833, because the other usage kinds (attribute
// types, capability types, relation targets) already produce anchors in this
// tree.
func TestSemanticAnchorsCoverEffectRuleAndRunPlanReferences(t *testing.T) {
	semanticRoot := filepath.Join(repoRootForEffectRules(t),
		"examples", "first-integration", "semantic")
	entries, err := os.ReadDir(semanticRoot)
	if err != nil {
		t.Fatalf("read the example's semantic sources: %v", err)
	}

	// Per-kind counts of the identities the example names.
	capabilities := map[string]int{}
	datas := map[string]int{}
	planRefs := map[string]int{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(semanticRoot, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		for _, file := range files {
			if filepath.Ext(file.Name()) != ".tei" {
				continue
			}
			path := filepath.Join(semanticRoot, entry.Name(), file.Name())
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			anchored, err := syntax.ParseSemanticFileAnchored(string(raw))
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			for _, anchor := range anchored.Anchors {
				start, end := anchor.Anchor.Start.Offset, anchor.Anchor.End.Offset
				if start >= end || end > len(raw) {
					t.Errorf("%s %s: range [%d,%d) is not a non-empty span inside %s",
						anchor.Kind, anchor.ID, start, end, path)
				}
				// The ID is the identity the token NAMES. For a type reference
				// it is the attribute the type belongs to, so the range holds
				// the type's spelling rather than the ID. What the parity
				// check needs is only that the range is a real, non-empty span.
				switch anchor.Kind {
				case "semantic-effect-rule-capability":
					capabilities[anchor.ID]++
				case "semantic-effect-rule-data":
					datas[anchor.ID]++
				case "semantic-run-plan-reference":
					planRefs[anchor.ID]++
				}
			}
		}
	}

	// The two effect rules share one trigger capability, so the total is four
	// capability anchors and two Data anchors.
	wantCapabilities := map[string]int{
		"warehouse.pick.confirm":    2,
		"warehouse.stock.consume":   1,
		"warehouse.movement.record": 1,
	}
	for id, count := range wantCapabilities {
		if capabilities[id] != count {
			t.Errorf("effect-rule capability %s anchored %d times, want %d", id, capabilities[id], count)
		}
	}
	if len(capabilities) != len(wantCapabilities) {
		t.Errorf("effect-rule capabilities = %+v, want %+v", capabilities, wantCapabilities)
	}
	if datas["warehouse.stock"] != 2 {
		t.Errorf("effect-rule data warehouse.stock anchored %d times, want 2; got %+v",
			datas["warehouse.stock"], datas)
	}

	// The example declares no run plan, so the count is zero here. The
	// expectation pins that the KIND is produced by the anchor pass through the
	// synthetic test in internal/syntax, and that the walk does not fabricate a
	// run-plan reference in a tree that has none.
	if len(planRefs) != 0 {
		t.Errorf("the example declares no run plan, but %d run-plan references were anchored: %+v",
			len(planRefs), planRefs)
	}
}
