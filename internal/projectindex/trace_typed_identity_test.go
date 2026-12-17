package projectindex_test

import (
	"reflect"
	"testing"

	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// The Source Index identity is the kind/id pair. A feature can share its
// spelling with two semantic subjects, so a trace must preserve all typed
// declarations/readers rather than collapsing them by bare ID.
func TestTraceKeepsCrossKindSubjectsWithTheSameID(t *testing.T) {
	managed := []workspace.ManagedFile{
		{Path: "semantic/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/customer/model.tei", SourceRoot: "semantic"},
		{Path: "semantic/customer/rules.tei", SourceRoot: "semantic"},
	}
	indexes := []workspace.FeatureIndex{{
		ID: "customer", Title: "Customer", Summary: "A customer feature sharing a subject ID.",
		File: "semantic/index.tei.md", Dir: "semantic",
	}}
	data := sourceindex.Subject{Kind: "semantic-data", ID: "customer"}
	relation := sourceindex.Subject{Kind: "semantic-relation", ID: "customer"}
	sources := sourceindex.Index{References: []sourceindex.Reference{
		{Subject: data, ArtifactPath: "semantic/customer/model.tei", Role: sourceindex.RoleDefinition},
		{Subject: relation, ArtifactPath: "semantic/customer/model.tei", Role: sourceindex.RoleDefinition},
		{Subject: data, ArtifactPath: "semantic/customer/rules.tei", Role: sourceindex.RoleUsage},
		{Subject: relation, ArtifactPath: "semantic/customer/rules.tei", Role: sourceindex.RoleUsage},
	}}
	index := projectindex.Build(managed, indexes, sources)
	trace, found := index.TraceFeatureWithSources(core.MustCanonicalID("customer"), sources)
	if !found {
		t.Fatal("feature was not found")
	}
	wantSubjects := []sourceindex.Subject{data, relation}
	if !reflect.DeepEqual(trace.DeclaredSubjects, wantSubjects) {
		t.Fatalf("declaredSubjects=%+v, want both typed subjects %+v", trace.DeclaredSubjects, wantSubjects)
	}
	if !reflect.DeepEqual(trace.Declares, []string{"customer", "customer"}) {
		t.Fatalf("declares=%+v, want legacy ID list with both occurrences", trace.Declares)
	}
	if len(trace.Readers) != 2 || trace.Readers[0].SubjectKind != "semantic-data" || trace.Readers[1].SubjectKind != "semantic-relation" {
		t.Fatalf("readers=%+v, want data and relation readers kept separate", trace.Readers)
	}
}
