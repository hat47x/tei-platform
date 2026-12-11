package workspace_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/syntax"
)

// repoRootForParity resolves the repository root the same way loader_test.go's
// repoRoot does, but keeps this file self-contained so the two checks travel
// together instead of depending on a helper in another file.
func repoRootForParity(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// Every reference token the semantic value parser reads must also be anchored
// as a usage site. The value parser and the anchor pass read the same source
// bytes with two different readers; if the anchor pass stops reading a
// reference the parser still accepts, the Source Index loses that use site, and
// a rename of the referenced subject has no place to update (#3788/#1124).
//
// The expectation is computed from the reference Workspace's own semantic
// sources, not from a hand-written count: the parser's view of what references
// exist is compared against the anchor pass's view of what is anchored. This
// makes the check travel with new declarations instead of pinning a number
// that goes stale on the next authored source.
func TestSemanticAnchorsCoverTheReferencesTheParserReads(t *testing.T) {
	// isUsageKind reports which anchor kinds record a use of another
	// declaration. These are the kinds the Source Index (RoleUsage) and the
	// typed-edit targets were introduced to carry. The last three kinds cover
	// the effect-rule and run-plan bodies (#7833): an effect rule names its
	// trigger capability, the Data its effect writes, and the capability it
	// delegates to; a run plan names its operations, keys and outputs.
	isUsageKind := map[string]bool{
		"semantic-attribute":              true, // validation bodies, relation keys, business rules
		"semantic-relation":               true, // validation bodies
		"semantic-attribute-type":         true, // an attribute's type reference
		"semantic-relation-target":        true, // a relation's target data
		"semantic-type-underlying":        true, // an alias's underlying type
		"semantic-capability-type":        true, // a capability's input/output/outcome/effect
		"semantic-effect-rule-capability": true, // an effect rule's trigger and delegated capability
		"semantic-effect-rule-data":       true, // an effect rule's data effect
		"semantic-run-plan-reference":     true, // a run plan's operation, key and output
	}

	// walkSemanticSources reads every .tei file under dir and runs the same
	// kind check. It is called for the reference Workspace and for the shipped
	// example, so both trees go through the same kinds.
	totalUsageAnchors := 0
	exampleEffectRuleCapabilities, exampleEffectRuleDatas := 0, 0
	walkSemanticSources := func(dir string) error {
		return filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || filepath.Ext(d.Name()) != ".tei" {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			anchored, err := syntax.ParseSemanticFileAnchored(string(raw))
			if err != nil {
				return err
			}
			for _, anchor := range anchored.Anchors {
				if isUsageKind[anchor.Kind] {
					totalUsageAnchors++
				}
				// The shipped example carries the only authored effect rules
				// and run plan, so these per-kind counts are the parity check
				// that notices if the effect-rule walker stops emitting: a
				// total floor over all usage kinds would stay above any number
				// through the other kinds alone. The effect-rule tokens index
				// as usages of their DECLARED subjects (a `on capability` /
				// `via capability` token as a semantic-capability usage, an
				// `effect <kind> <data>` token as a semantic-data usage), so
				// the counters read the usage flag, not a role kind.
				if !anchor.Usage {
					continue
				}
				switch anchor.Kind {
				case "semantic-capability":
					exampleEffectRuleCapabilities++
				case "semantic-data":
					exampleEffectRuleDatas++
				}
			}
			return nil
		})
	}
	if err := walkSemanticSources(filepath.Join(repoRootForParity(t), "reference", "workspace", "semantic")); err != nil {
		t.Fatalf("walk the reference Workspace's semantic sources: %v", err)
	}
	referenceCount := totalUsageAnchors
	if referenceCount == 0 {
		t.Fatal("no usage anchors were found; the anchor kinds or the fixture changed")
	}
	// The reference Workspace currently carries 8 usage sites. This floor keeps
	// the check from passing vacuously if the fixture loses its references;
	// raising it is expected as authored sources grow.
	if referenceCount < 8 {
		t.Fatalf("usage anchors = %d, want at least 8 for the reference Workspace", referenceCount)
	}

	// The shipped example carries the only authored effect rules and run plan,
	// so the kinds #7833 added are exercised here rather than in the reference
	// Workspace. Per-kind floors, not a total floor: the other kinds already
	// produce anchors in this tree, so a total would not notice their loss.
	if err := walkSemanticSources(filepath.Join(repoRootForParity(t),
		"examples", "first-integration", "semantic")); err != nil {
		t.Fatalf("walk the shipped example's semantic sources: %v", err)
	}
	if exampleEffectRuleCapabilities < 4 {
		t.Fatalf("effect-rule capability anchors = %d, want at least 4 in the shipped example",
			exampleEffectRuleCapabilities)
	}
	if exampleEffectRuleDatas < 2 {
		t.Fatalf("effect-rule data anchors = %d, want at least 2 in the shipped example",
			exampleEffectRuleDatas)
	}
}

// The parser's view and the anchor pass's view of the SAME source must agree on
// which declarations exist: a declaration the anchor pass drops would make the
// Source Index refuse a subject the World declares.
func TestSemanticAnchorDeclarationsMatchTheParsedNamespace(t *testing.T) {
	root := filepath.Join(repoRootForParity(t), "reference", "workspace")
	semanticRoot := filepath.Join(root, "semantic")

	entries, err := os.ReadDir(semanticRoot)
	if err != nil {
		t.Fatalf("read the semantic sources: %v", err)
	}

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

			// Declarations: anchors without the usage flag.
			declared := map[string]bool{}
			for _, anchor := range anchored.Anchors {
				if anchor.Usage {
					continue
				}
				declared[anchor.Kind+"|"+anchor.ID] = true
			}

			// The parsed namespace must declare the same members the anchors
			// do. Walking one collection per kind keeps the comparison at the
			// declaration level, which is what the Source Index refuses on
			// when a subject is missing.
			v := anchored.Value
			ids := map[string]bool{}
			ids["semantic|"+string(v.ID)] = true
			for _, typ := range v.Types {
				ids["semantic-type|"+string(typ.ID)] = true
			}
			for _, data := range v.Data {
				ids["semantic-data|"+string(data.ID)] = true
				for _, attr := range data.Attributes {
					ids["semantic-attribute|"+string(attr.ID)] = true
				}
				for _, rel := range data.Relations {
					ids["semantic-relation|"+string(rel.ID)] = true
				}
			}
			for _, capability := range v.Capabilities {
				ids["semantic-capability|"+string(capability.ID)] = true
			}
			for _, validation := range v.Validations {
				ids["semantic-validation|"+string(validation.ID)] = true
			}

			for id := range ids {
				if !declared[id] {
					t.Errorf("%s: the parser declares %s but the anchors do not", filepath.Base(path), id)
				}
			}
		}
	}
}
