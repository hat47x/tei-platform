package viewintent

import (
	"reflect"
	"testing"
)

// #6091: contrast a declared row-local edit with a collection-dependent edit.
// These are supplied reference contracts, not inferred Rule dependencies.
func TestOccurrenceReadQualification(t *testing.T) {
	anchor := Ref{Scope: "W", Kind: "graph", ID: "G"}
	selected := Ref{Scope: "W", Kind: "edge-record", ID: "E-2"}
	base := ReadEvidence{MeaningRevision: "m1", ContextID: "edges", ContextInstanceID: "read1",
		ContextEpoch: "epoch1", Anchor: anchor, Rows: []Row{
			{OccurrenceID: "row-b", Grain: "entity", Entity: selected, FieldRef: "edge.weight"},
		}}
	change := Change{MeaningRevision: "m1", ActionRevision: "a1", ContextID: "edges",
		ContextInstanceID: "read1", ContextEpoch: "epoch1", Anchor: anchor,
		OccurrenceIDs: []string{"row-b"}, Operation: "update-field", FieldRef: "edge.weight", Value: "20"}
	action := Action{MeaningRevision: "m1", Revision: "a1", ContextID: "edges",
		Operation: "update-field", SubjectKind: "edge-record", TargetScope: "W",
		FieldRef: "edge.weight", CapabilityID: "edge.update-weight"}
	want := &Intent{CapabilityID: "edge.update-weight", Operation: "update-field", Target: selected,
		FieldRef: "edge.weight", Value: "20", ContextID: "edges", ContextInstanceID: "read1", ActionRev: "a1"}
	for _, tc := range []struct {
		name, coverage string
		complete       bool
		status, reason string
	}{
		{"row-local-partial", "partial", false, "candidate", ""},
		{"collection-partial", "partial", true, "unresolved", "collection-not-proven-complete"},
		{"collection-complete", "complete", true, "candidate", ""},
		{"row-local-unestablished", "unestablished", false, "unresolved", "result-not-qualified"},
		{"row-local-unknown", "unknown", false, "unresolved", "result-not-qualified"},
		{"row-local-unfetched", "unfetched", false, "unresolved", "result-not-qualified"},
		{"row-local-empty-status", "", false, "unresolved", "result-not-qualified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, a := base, action
			r.Completeness, a.RequiresCompleteRead = tc.coverage, tc.complete
			d := Interpret(r, change, a)
			if d.Status != tc.status || d.Reason != tc.reason {
				t.Fatalf("decision=%+v, want %s/%s", d, tc.status, tc.reason)
			}
			if tc.status == "candidate" {
				if !reflect.DeepEqual(d.Intent, want) {
					t.Fatalf("intent=%+v, want %+v", d.Intent, want)
				}
			} else if d.Intent != nil {
				t.Fatalf("unqualified read produced intent %+v", d.Intent)
			}
		})
	}
	t.Run("selected-row-missing-from-partial-read", func(t *testing.T) {
		r := base
		r.Completeness, r.Rows = "partial", nil
		d := Interpret(r, change, action)
		if d.Status != "unresolved" || d.Reason != "selected-occurrence-not-in-read-result" || d.Intent != nil {
			t.Fatalf("missing row decision=%+v", d)
		}
	})
}
