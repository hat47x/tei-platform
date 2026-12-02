package operations

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

func TestReadWorkspaceRuleDependenciesReference(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	cases := []struct {
		id        core.CanonicalID
		attribute core.CanonicalID
		relation  core.CanonicalID
	}{
		{"sales.order_line.quantity_positive", "sales.order_line.quantity", ""},
		{"sales.order.lines.line_number_unique", "sales.order_line.line_number", "sales.order.lines"},
		{"sales.order_line.line_number_positive", "sales.order_line.line_number", ""},
	}
	for _, tc := range cases {
		t.Run(string(tc.id), func(t *testing.T) {
			got, err := ReadWorkspaceRuleDependencies(root, tc.id, InspectOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got.Direct.Reads.Rule != tc.id || got.Direct.Reads.Attribute != tc.attribute ||
				got.Direct.Reads.Relation != tc.relation {
				t.Fatalf("direct read demand = %+v", got.Direct.Reads)
			}
			if got.DependencyScope != "declared-direct-only" || got.TransitiveStatus != "unknown" {
				t.Fatalf("uninspected closure must remain unknown: %+v", got)
			}
			if got.Inspection.Effect != "read-only" ||
				got.Inspection.Subject != (sourceindex.Subject{Kind: "semantic-validation", ID: string(tc.id)}) ||
				got.Inspection.SnapshotFingerprint == "" || got.ModelRevision == "" {
				t.Fatalf("missing read-only identity or revision: %+v", got)
			}
			definition := got.Direct.Declaration
			if definition.Role != sourceindex.RoleDefinition ||
				definition.ArtifactPath != "semantic/sales/validation.tei" ||
				definition.Range.Start.Line < 1 {
				t.Fatalf("wrong authored definition: %+v", definition)
			}
			repeated, err := ReadWorkspaceRuleDependencies(root, tc.id, InspectOptions{
				ExpectedFingerprint: got.Inspection.SnapshotFingerprint,
			})
			if err != nil || repeated.ModelRevision != got.ModelRevision {
				t.Fatalf("same workspace read differs: %+v, %v", repeated, err)
			}
		})
	}
}

func TestReadWorkspaceRuleDependenciesRejectsMissingAndStale(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	cases := []struct {
		id   core.CanonicalID
		want string
	}{
		{"", InspectionInvalidSubject},
		{"sales.missing_rule", InspectionNotFound},
		{"sales.order_line.quantity_positive", InspectionStaleSnapshot},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			got, err := ReadWorkspaceRuleDependencies(root, tc.id, InspectOptions{
				ExpectedFingerprint: "sha256:stale",
			})
			var inspectionErr *InspectionError
			if !errors.As(err, &inspectionErr) || inspectionErr.Code != tc.want {
				t.Fatalf("error = %v, want %s", err, tc.want)
			}
			if got.DependencyScope != "" || got.Direct.Reads.Rule != "" {
				t.Fatalf("failed read emitted a usable projection: %+v", got)
			}
		})
	}
}

func TestReadWorkspaceRuleDependenciesRejectsActualSourceChange(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "..", "reference", "workspace"))); err != nil {
		t.Fatal(err)
	}
	ruleID := core.CanonicalID("sales.order.lines.line_number_unique")
	before, err := ReadWorkspaceRuleDependencies(root, ruleID, InspectOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// Move the authored declaration without changing its direct read demand.
	// A real earlier fingerprint, not an invented stale token, must fail.
	path := filepath.Join(root, "semantic", "sales", "validation.tei")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("\n"), source...), 0600); err != nil {
		t.Fatal(err)
	}
	stale, err := ReadWorkspaceRuleDependencies(root, ruleID, InspectOptions{
		ExpectedFingerprint: before.Inspection.SnapshotFingerprint,
	})
	var inspectionErr *InspectionError
	if !errors.As(err, &inspectionErr) || inspectionErr.Code != InspectionStaleSnapshot {
		t.Fatalf("actual Source change returned %v, want %s", err, InspectionStaleSnapshot)
	}
	if stale.Direct.Reads.Rule != "" || stale.Inspection.SnapshotFingerprint != "" {
		t.Fatalf("stale read emitted a usable projection: %+v", stale)
	}

	after, err := ReadWorkspaceRuleDependencies(root, ruleID, InspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Direct.Reads, after.Direct.Reads) ||
		before.Direct.Declaration.Range.Start.Line+1 != after.Direct.Declaration.Range.Start.Line {
		t.Fatalf("Source-only edit changed direct reads or lost the moved anchor: before=%+v after=%+v", before.Direct, after.Direct)
	}
	if before.ModelRevision == after.ModelRevision ||
		before.Inspection.SourceIndexFingerprint == after.Inspection.SourceIndexFingerprint ||
		before.Inspection.SnapshotFingerprint == after.Inspection.SnapshotFingerprint {
		t.Fatal("Source-only edit must change the Source revision and bound fingerprints")
	}
}

func TestValidateRuleDependencyProjectionRejectsInconsistentProviderResponse(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	ruleID := core.CanonicalID("sales.order.lines.line_number_unique")
	cases := []struct {
		name   string
		change func(*RuleDependencyInspection)
	}{
		{"other direct rule", func(v *RuleDependencyInspection) { v.Direct.Reads.Rule = "sales.order_line.quantity_positive" }},
		{"other attribute", func(v *RuleDependencyInspection) { v.Direct.Reads.Attribute = "sales.order_line.quantity" }},
		{"lost relation", func(v *RuleDependencyInspection) { v.Direct.Reads.Relation = "" }},
		{"other kind", func(v *RuleDependencyInspection) { v.Direct.Reads.Kind = semantic.ValidationPositive }},
		{"invented partial witness policy", func(v *RuleDependencyInspection) { v.Direct.Reads.RefutesOnSomeRows = true }},
		{"invented input", func(v *RuleDependencyInspection) {
			v.Direct.Reads.Inputs = []semantic.RuleInputRead{{Name: "value", Attribute: "sales.order_line.line_number"}}
		}},
		{"unsupported scope", func(v *RuleDependencyInspection) { v.DependencyScope = "transitive" }},
		{"claimed closure", func(v *RuleDependencyInspection) { v.TransitiveStatus = "complete" }},
		{"missing revision", func(v *RuleDependencyInspection) { v.ModelRevision = "" }},
		{"wrong snapshot", func(v *RuleDependencyInspection) { v.Inspection.SnapshotFingerprint = "sha256:other" }},
		{"unindexed", func(v *RuleDependencyInspection) { v.Inspection.SourceStatus = "not-indexed" }},
		{"other source subject", func(v *RuleDependencyInspection) { v.Inspection.Sources.Subject.ID = "sales.other" }},
		{"wrong role", func(v *RuleDependencyInspection) { v.Direct.Declaration.Role = sourceindex.RoleDerived }},
		{"wrong declaration", func(v *RuleDependencyInspection) { v.Direct.Declaration.Range.Start.Line++ }},
		{"missing definition", func(v *RuleDependencyInspection) { v.Inspection.Sources.References = nil }},
		{"duplicate definition", func(v *RuleDependencyInspection) {
			v.Inspection.Sources.References = append(v.Inspection.Sources.References, v.Direct.Declaration)
		}},
		{"missing artifact", func(v *RuleDependencyInspection) { v.Inspection.Sources.Artifacts = nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ReadWorkspaceRuleDependencies(root, ruleID, InspectOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateRuleDependencyProjection(ruleID, got); err != nil {
				t.Fatalf("valid reference projection rejected: %v", err)
			}
			tc.change(&got)
			if err := ValidateRuleDependencyProjection(ruleID, got); err == nil {
				t.Fatal("inconsistent projection accepted")
			}
		})
	}
}

// A Provider can make the declaration, reference and artifact agree on a
// false location. Agreement alone must not qualify an absolute or
// noncanonical path for the public read-only projection.
func TestValidateRuleDependencyProjectionRejectsNoncanonicalSourcePath(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	ruleID := core.CanonicalID("sales.order.lines.line_number_unique")
	for _, candidate := range []string{
		"/private/validation.tei",
		"C:/private/validation.tei",
		"../private/validation.tei",
		"semantic/../validation.tei",
		`semantic\sales\validation.tei`,
		" semantic/sales/validation.tei ",
	} {
		t.Run(candidate, func(t *testing.T) {
			value, err := ReadWorkspaceRuleDependencies(root, ruleID, InspectOptions{})
			if err != nil {
				t.Fatal(err)
			}
			original := value.Direct.Declaration.ArtifactPath
			value.Direct.Declaration.ArtifactPath = candidate
			for i := range value.Inspection.Sources.References {
				if value.Inspection.Sources.References[i].ArtifactPath == original {
					value.Inspection.Sources.References[i].ArtifactPath = candidate
				}
			}
			for i := range value.Inspection.Sources.Artifacts {
				if value.Inspection.Sources.Artifacts[i].Path == original {
					value.Inspection.Sources.Artifacts[i].Path = candidate
				}
			}
			if err := ValidateRuleDependencyProjection(ruleID, value); err == nil ||
				err.Error() != "rule dependency service returned a noncanonical Source path" {
				t.Fatalf("expected a masked path rejection, got %v", err)
			}
		})
	}
}

func TestValidateOperatorReadBindings(t *testing.T) {
	// Source order intentionally differs from the projected signature order.
	// The Rule declares a literal and an attribute with an absent policy.
	rule := semantic.Validation{
		ID: "sales.order_line.quantity_within_limit", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.quantity", Operator: "sales.within",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "high", Value: "sales.order_line.max_quantity", AbsentAs: "zero"},
			{Name: "low", Value: "0"},
		},
	}
	operator := semantic.Operator{
		ID: "sales.within",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "low", Type: semantic.OperatorInputNumber},
			{Name: "high", Type: semantic.OperatorInputNumber, AbsentAs: "zero"},
		},
	}
	cases := []struct {
		name   string
		change func(*semantic.RuleDirectReads)
	}{
		{"missing input", func(v *semantic.RuleDirectReads) { v.Inputs = v.Inputs[:2] }},
		{"wrong subject", func(v *semantic.RuleDirectReads) { v.Inputs[0].Attribute = "sales.order_line.max_quantity" }},
		{"duplicate input name", func(v *semantic.RuleDirectReads) { v.Inputs[2].Name = "low" }},
		{"unknown input name", func(v *semantic.RuleDirectReads) { v.Inputs[2].Name = "other" }},
		{"invalid type", func(v *semantic.RuleDirectReads) { v.Inputs[2].Type = "" }},
		{"changed literal", func(v *semantic.RuleDirectReads) { v.Inputs[1].Literal = "1" }},
		{"attribute and literal", func(v *semantic.RuleDirectReads) { v.Inputs[1].Attribute = "sales.order_line.quantity" }},
		{"changed attribute", func(v *semantic.RuleDirectReads) { v.Inputs[2].Attribute = "sales.order_line.quantity" }},
		{"attribute as literal", func(v *semantic.RuleDirectReads) {
			v.Inputs[2].Literal = string(v.Inputs[2].Attribute)
			v.Inputs[2].Attribute = ""
			v.Inputs[2].IsLiteral = true
		}},
		{"lost absent policy", func(v *semantic.RuleDirectReads) { v.Inputs[2].AbsentAs = "" }},
		{"wrong signature order", func(v *semantic.RuleDirectReads) { v.Inputs[1], v.Inputs[2] = v.Inputs[2], v.Inputs[1] }},
		{"invented row scope", func(v *semantic.RuleDirectReads) { v.Inputs[0].OfEachRow = true }},
		{"invented subject absent policy", func(v *semantic.RuleDirectReads) { v.Inputs[0].AbsentAs = "zero" }},
		{"invented partial witness", func(v *semantic.RuleDirectReads) { v.RefutesOnSomeRows = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reads := semantic.RuleDirectReads{
				Rule: rule.ID, Kind: rule.Kind, Attribute: rule.Attribute, Operator: rule.Operator,
				Inputs: []semantic.RuleInputRead{
					{Name: "value", Type: semantic.OperatorInputNumber, Attribute: "sales.order_line.quantity"},
					{Name: "low", Type: semantic.OperatorInputNumber, Literal: "0", IsLiteral: true},
					{Name: "high", Type: semantic.OperatorInputNumber, Attribute: "sales.order_line.max_quantity", AbsentAs: "zero"},
				},
			}
			if err := validateOperatorReadBindings(rule, reads, &operator); err != nil {
				t.Fatalf("valid named bindings rejected: %v", err)
			}
			tc.change(&reads)
			if err := validateOperatorReadBindings(rule, reads, &operator); err == nil {
				t.Fatal("inconsistent operator bindings accepted")
			}
		})
	}
}

func TestReadWorkspaceRuleDependenciesWithOperatorDeclaration(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":    "workspace: codegen_within\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\nimplementations:\n  - operator: sales.within\n    use: tei.number.within\n",
		"semantic/order.tei":    "namespace sales\n\ndata OrderLine {\n    attribute quantity type std.decimal\n    attribute maxQuantity type std.decimal\n}\n",
		"semantic/range.tei.md": "# Quantity range\n\n```tei\nnamespace sales\n\noperator sales.within:\n  takes value: number\n  takes low: number\n  takes high: number absent as zero\n\nrule sales.order_line.quantity_within_limit:\n  sales.order_line.quantity is sales.within high: sales.order_line.max_quantity or zero low: 0\n```\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ruleID := core.CanonicalID("sales.order_line.quantity_within_limit")
	got, err := ReadWorkspaceRuleDependencies(root, ruleID, InspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []semantic.RuleInputRead{
		{Name: "value", Type: semantic.OperatorInputNumber, Attribute: "sales.order_line.quantity"},
		{Name: "low", Type: semantic.OperatorInputNumber, Literal: "0", IsLiteral: true},
		{Name: "high", Type: semantic.OperatorInputNumber, Attribute: "sales.order_line.max_quantity", AbsentAs: "zero"},
	}
	if got.OperatorDeclaration == nil || got.OperatorDeclaration.ID != "sales.within" ||
		!reflect.DeepEqual(got.Direct.Reads.Inputs, want) {
		t.Fatalf("incorrect declared Operator or input projection: %+v", got)
	}
	if err := ValidateRuleDependencyProjection(ruleID, got); err != nil {
		t.Fatalf("valid projection rejected: %v", err)
	}
	withoutOperator := got
	withoutOperator.OperatorDeclaration = nil
	if err := ValidateRuleDependencyProjection(ruleID, withoutOperator); err == nil {
		t.Fatal("missing Operator declaration accepted")
	}
	wrongOperator := got
	other := *got.OperatorDeclaration
	other.ID = "sales.other"
	wrongOperator.OperatorDeclaration = &other
	if err := ValidateRuleDependencyProjection(ruleID, wrongOperator); err == nil {
		t.Fatal("wrong Operator declaration accepted")
	}
}
