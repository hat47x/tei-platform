package viewintent

import (
	"reflect"
	"testing"
)

// #6091: synthetic input bindings for the existing interpreter, not actual
// Table or Graph renderer output. An edge record is an entity only when the
// model declares it as Data with its own identity and attribute binding.
func TestParallelEdgeAttributeIntent(t *testing.T) {
	e1 := Ref{Scope: "graph-fixture", Kind: "edge-record", ID: "E-1"}
	e2 := Ref{Scope: "graph-fixture", Kind: "edge-record", ID: "E-2"}
	anchor := Ref{Scope: "graph-fixture", Kind: "graph", ID: "G"}
	action := Action{MeaningRevision: "m1", Revision: "a1", ContextID: "edges",
		Operation: "update-field", SubjectKind: "edge-record", TargetScope: "graph-fixture",
		FieldRef: "edge.weight", RequiresCompleteRead: true, CapabilityID: "edge.update-weight"}
	read := func(instance, first, second string) ReadEvidence {
		return ReadEvidence{MeaningRevision: "m1", ContextID: "edges", ContextInstanceID: instance,
			ContextEpoch: "epoch1", Anchor: anchor, Completeness: "complete", Rows: []Row{
				{OccurrenceID: first, Grain: "entity", Entity: e1, FieldRef: "edge.weight"},
				{OccurrenceID: second, Grain: "entity", Entity: e2, FieldRef: "edge.weight"},
			}}
	}
	change := func(r ReadEvidence, ids ...string) Change {
		return Change{MeaningRevision: "m1", ActionRevision: "a1", ContextID: "edges",
			ContextInstanceID: r.ContextInstanceID, ContextEpoch: "epoch1", Anchor: anchor,
			OccurrenceIDs: ids, Operation: "update-field", FieldRef: "edge.weight", Value: "20"}
	}
	want := func(instance string) *Intent {
		return &Intent{CapabilityID: "edge.update-weight", Operation: "update-field", Target: e2,
			FieldRef: "edge.weight", Value: "20", ContextID: "edges", ContextInstanceID: instance, ActionRev: "a1"}
	}
	for _, tc := range []struct{ name, first, second string }{
		{"table-binding", "row-a", "row-b"}, {"graph-binding", "line-9", "line-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := read(tc.name, tc.first, tc.second)
			r.Rows[0], r.Rows[1] = r.Rows[1], r.Rows[0]
			d := Interpret(r, change(r, tc.second), action)
			if d.Status != "candidate" || !reflect.DeepEqual(d.Intent, want(tc.name)) {
				t.Fatalf("decision=%+v intent=%+v", d, d.Intent)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		mutate func(*ReadEvidence, *Change)
		status string
		reason string
	}{
		{"relation-grain", func(r *ReadEvidence, _ *Change) { r.Rows[1].Grain = "relation"; r.Rows[1].Edge = e2 }, "unsupported", "relation-operation-or-role-unsupported"},
		{"both-parallel-records", func(_ *ReadEvidence, c *Change) { c.OccurrenceIDs = []string{"row-a", "row-b"} }, "ambiguous", "selected-view-has-multiple-semantic-targets"},
		{"stale-view", func(_ *ReadEvidence, c *Change) { c.ContextEpoch = "old" }, "stale", "context-or-selection-changed"},
		{"other-view", func(_ *ReadEvidence, c *Change) { c.ContextInstanceID = "other" }, "stale", "context-or-selection-changed"},
		{"partial-set", func(r *ReadEvidence, _ *Change) { r.Completeness = "partial" }, "unresolved", "collection-not-proven-complete"},
		{"wrong-scope", func(r *ReadEvidence, _ *Change) { r.Rows[1].Entity.Scope = "other" }, "unresolved", "semantic-target-not-qualified"},
		{"wrong-field", func(r *ReadEvidence, _ *Change) { r.Rows[1].FieldRef = "edge.label" }, "unsupported", "entity-field-binding-unsupported"},
		{"unknown-handle", func(_ *ReadEvidence, c *Change) { c.OccurrenceIDs = []string{"E-2"} }, "unresolved", "selected-occurrence-not-in-read-result"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := read("table", "row-a", "row-b")
			c := change(r, "row-b")
			tc.mutate(&r, &c)
			d := Interpret(r, c, action)
			if d.Status != tc.status || d.Reason != tc.reason || d.Intent != nil {
				t.Fatalf("decision=%+v, want %s/%s without intent", d, tc.status, tc.reason)
			}
		})
	}
	t.Run("misbound-input-is-not-detected-by-interpreter", func(t *testing.T) {
		r := read("table", "row-a", "row-b")
		r.Rows[0].Entity, r.Rows[1].Entity = r.Rows[1].Entity, r.Rows[0].Entity
		d := Interpret(r, change(r, "row-b"), action)
		// This is a counterexample, not acceptance: the interpreter trusts the
		// binding. Independent expected E-2 detects the incorrect E-1 candidate.
		if d.Status != "candidate" || d.Intent == nil || d.Intent.Target != e1 || reflect.DeepEqual(d.Intent, want("table")) {
			t.Fatalf("expected counterexample, decision=%+v intent=%+v", d, d.Intent)
		}
	})
}
