package operations

import (
	"errors"
	"path/filepath"
	"testing"

	"tei/internal/core"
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
