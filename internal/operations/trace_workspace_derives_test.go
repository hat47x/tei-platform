package operations

import (
	"path/filepath"
	"testing"

	"tei/internal/modelref"
	"tei/internal/subject"
)

// The decision tables are not part of ir.World, so the Derived Index cannot
// carry what they declare with `derives`; trace adds it (#2482).
func TestTraceShowsWhatADecisionTableDerives(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "regulation-governance")
	for _, probe := range []struct {
		kind, id string
		want     int
	}{
		{"semantic-operator", "governance.exception_coverage", 12},
		{"semantic-operator", "governance.regulation_applies", 0},
		{"semantic-validation", "governance.exception.approved_on_is_stated", 1},
		{"semantic-validation", "governance.exception.valid_to_is_stated", 0},
		{"semantic-validation", "governance.exception.valid_from_not_after_valid_to", 0},
		{"semantic-validation", "governance.regulation.effective_from_not_after_effective_to", 0},
	} {
		key := modelref.Key{Scope: "semantic", Subject: subject.Subject{Kind: probe.kind, ID: probe.id}}
		out, err := TraceWorkspace(root, key, modelref.TraceOptions{Direction: "both", Mode: "full"})
		if err != nil {
			t.Fatalf("%s %s: %v", probe.kind, probe.id, err)
		}
		got := 0
		for _, row := range out.Trace.Rows {
			if row.Edge.Relation == "derives-from" && row.Status == "resolved" {
				got++
			}
		}
		if got != probe.want {
			t.Errorf("%s %s: %d derives-from edges, want %d", probe.kind, probe.id, got, probe.want)
		}
	}
}
