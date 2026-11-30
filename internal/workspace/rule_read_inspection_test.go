package workspace_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func readInspectionFixture() (ir.World, sourceindex.Index, core.CanonicalID) {
	ruleID := core.CanonicalID("sales.check_quantity")
	world := ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Operators: []semantic.Operator{{
			ID: "sales.within", Input: semantic.OperatorInputNumber,
			Inputs: []semantic.OperatorInputDeclaration{
				{Name: "value", Type: semantic.OperatorInputNumber},
				{Name: "low", Type: semantic.OperatorInputNumber},
				{Name: "high", Type: semantic.OperatorInputNumber},
			},
		}},
		Validations: []semantic.Validation{{
			ID: ruleID, Kind: semantic.ValidationOperator,
			Attribute: "sales.line.quantity", Operator: "sales.within",
			Inputs: []semantic.ValidationInputAssignment{
				{Name: "high", Value: "sales.line.unit_price"},
				{Name: "low", Value: "0"},
			},
		}},
	}}}
	sourcePath := "semantic/order-rules.tei.md"
	index := sourceindex.Index{
		Artifacts: []sourceindex.Artifact{{
			Path: sourcePath, Fingerprint: sourceindex.Fingerprint([]byte("fixture")),
		}},
		References: []sourceindex.Reference{{
			Subject:      sourceindex.Subject{Kind: "semantic-validation", ID: string(ruleID)},
			ArtifactPath: sourcePath,
			Range: sourceindex.Range{
				Start: sourceindex.Position{Offset: 120, Line: 8, Column: 4},
				End:   sourceindex.Position{Offset: 140, Line: 8, Column: 24},
			},
			Role: sourceindex.RoleDefinition,
		}},
	}
	return world, index, ruleID
}

func TestInspectRuleDirectReadsUsesTheExistingRuleDefinitionLocation(t *testing.T) {
	world, index, ruleID := readInspectionFixture()
	got, err := workspace.InspectRuleDirectReads(world, index, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reads.Rule != ruleID || got.Reads.Attribute != "sales.line.quantity" ||
		len(got.Reads.Inputs) != 3 || !got.Reads.Inputs[1].IsLiteral ||
		got.Reads.Inputs[2].Attribute != "sales.line.unit_price" {
		t.Fatalf("rule read demand differs from declared meaning: %+v", got.Reads)
	}
	if got.Declaration.ArtifactPath != "semantic/order-rules.tei.md" ||
		got.Declaration.Range.Start.Line != 8 || got.Declaration.Range.Start.Column != 4 ||
		got.Declaration.Role != sourceindex.RoleDefinition {
		t.Fatalf("rule source location was lost: %+v", got.Declaration)
	}
}

func TestInspectRuleDirectReadsRefusesMissingOrAmbiguousSource(t *testing.T) {
	cases := []struct {
		name   string
		change func(*ir.World, *sourceindex.Index, *core.CanonicalID)
		want   string
	}{
		{"missing rule", func(_ *ir.World, _ *sourceindex.Index, id *core.CanonicalID) {
			*id = "sales.missing"
		}, "not declared"},
		{"duplicate rule", func(world *ir.World, _ *sourceindex.Index, _ *core.CanonicalID) {
			world.Semantics[0].Validations = append(world.Semantics[0].Validations, world.Semantics[0].Validations[0])
		}, "multiple semantic declarations"},
		{"no matching source", func(_ *ir.World, idx *sourceindex.Index, _ *core.CanonicalID) {
			idx.References = nil
		}, "no Source Index definition"},
		{"only derived source", func(_ *ir.World, idx *sourceindex.Index, _ *core.CanonicalID) {
			idx.References[0].Role = sourceindex.RoleDerived
		}, "no Source Index definition"},
		{"duplicate definition", func(_ *ir.World, idx *sourceindex.Index, _ *core.CanonicalID) {
			idx.References = append(idx.References, idx.References[0])
		}, "more than one Source Index definition"},
		{"unindexed artifact", func(_ *ir.World, idx *sourceindex.Index, _ *core.CanonicalID) {
			idx.Artifacts = nil
		}, "unindexed artifact"},
		{"duplicate artifact", func(_ *ir.World, idx *sourceindex.Index, _ *core.CanonicalID) {
			idx.Artifacts = append(idx.Artifacts, idx.Artifacts[0])
		}, "duplicate artifacts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world, index, id := readInspectionFixture()
			tc.change(&world, &index, &id)
			_, err := workspace.InspectRuleDirectReads(world, index, id)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err %v, want %q", err, tc.want)
			}
		})
	}
}

func TestInspectRuleDirectReadsInReferenceWorkspace(t *testing.T) {
	// This checks a real Workspace.Load and a Source Index built from its
	// managed files. It does not evaluate the rule or require a database.
	root := filepath.Join("..", "..", "reference", "workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	ruleID := core.CanonicalID("sales.order_line.quantity_positive")
	got, err := workspace.InspectRuleDirectReads(loaded.World, index, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reads.Rule != ruleID || got.Reads.Kind != semantic.ValidationPositive ||
		got.Reads.Attribute != "sales.order_line.quantity" || len(got.Reads.Inputs) != 0 {
		t.Fatalf("existing business Rule's direct read changed: %+v", got.Reads)
	}
	refs := index.ReferencesFor(sourceindex.Subject{
		Kind: "semantic-validation", ID: string(ruleID),
	})
	if len(refs) != 1 || !reflect.DeepEqual(got.Declaration, refs[0]) {
		t.Fatalf("inspected rule uses an invented Source Index location: got=%+v refs=%+v",
			got.Declaration, refs)
	}
	if got.Declaration.Range.Start.Line < 1 || got.Declaration.ArtifactPath == "" {
		t.Fatalf("rule declaration has no actual Source location: %+v", got.Declaration)
	}
}
