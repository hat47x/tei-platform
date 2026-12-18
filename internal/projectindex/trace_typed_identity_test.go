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
func TestTraceReaderOrderingIsIndependentOfSourceOrderIncludingTies(t *testing.T) {
	managed := []workspace.ManagedFile{
		{Path: "semantic/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/leaf/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/leaf/model.tei", SourceRoot: "semantic"},
		{Path: "other/index.tei.md", SourceRoot: "other"},
		{Path: "other/reader-a.tei", SourceRoot: "other"},
		{Path: "other/reader-b.tei", SourceRoot: "other"},
	}
	indexes := []workspace.FeatureIndex{
		{ID: "design", Title: "Design", Summary: "The root.", File: "semantic/index.tei.md", Dir: "semantic"},
		{ID: "leaf", Title: "Leaf", Summary: "A child.", File: "semantic/leaf/index.tei.md", Dir: "semantic/leaf", HasParent: true, Parent: "design"},
		{ID: "observer", Title: "Observer", Summary: "An outside reader.", File: "other/index.tei.md", Dir: "other"},
	}
	subject := sourceindex.Subject{Kind: "semantic-data", ID: "leaf.customer"}
	start := sourceindex.Position{Offset: 0, Line: 1, Column: 1}
	rangeTo2 := sourceindex.Range{Start: start, End: sourceindex.Position{Offset: 2, Line: 1, Column: 3}}
	refs := []sourceindex.Reference{
		{Subject: subject, ArtifactPath: "semantic/leaf/model.tei", Role: sourceindex.RoleDefinition},
		{Subject: subject, ArtifactPath: "other/reader-b.tei", Role: sourceindex.RoleUsage, Range: rangeTo2},
		{Subject: subject, ArtifactPath: "other/reader-a.tei", Role: sourceindex.RoleUsage, Range: sourceindex.Range{Start: start, End: sourceindex.Position{Offset: 3, Line: 1, Column: 4}}},
		{Subject: subject, ArtifactPath: "other/reader-a.tei", Role: sourceindex.RoleUsage, Range: rangeTo2},
		{Subject: subject, ArtifactPath: "other/reader-a.tei", Role: sourceindex.RoleAuthoring, Range: rangeTo2},
		// An exact duplicate is intentionally present; deduplication must not
		// depend on the input position either.
		{Subject: subject, ArtifactPath: "other/reader-a.tei", Role: sourceindex.RoleUsage, Range: rangeTo2},
	}
	index := projectindex.Build(managed, indexes, sourceindex.Index{})
	trace := func(references []sourceindex.Reference, feature string) projectindex.Trace {
		t.Helper()
		result, found := index.TraceFeatureWithSources(core.MustCanonicalID(feature), sourceindex.Index{References: references})
		if !found {
			t.Fatalf("feature %q was not found", feature)
		}
		return result
	}
	firstLeaf := trace(refs, "leaf")
	lastLeaf := trace(reverseSourceReferences(refs), "leaf")
	if !reflect.DeepEqual(firstLeaf.Readers, lastLeaf.Readers) || len(firstLeaf.Readers) != 4 {
		t.Fatalf("reader order depends on source order:\nfirst=%+v\nreversed=%+v", firstLeaf.Readers, lastLeaf.Readers)
	}
	firstRoot := trace(refs, "design")
	lastRoot := trace(reverseSourceReferences(refs), "design")
	if !reflect.DeepEqual(firstRoot.SubtreeReaders, lastRoot.SubtreeReaders) || len(firstRoot.SubtreeReaders) != 4 {
		t.Fatalf("subtree-reader order depends on source order:\nfirst=%+v\nreversed=%+v", firstRoot.SubtreeReaders, lastRoot.SubtreeReaders)
	}
}

func reverseSourceReferences(references []sourceindex.Reference) []sourceindex.Reference {
	reversed := make([]sourceindex.Reference, len(references))
	for i := range references {
		reversed[len(references)-1-i] = references[i]
	}
	return reversed
}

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
		{Subject: relation, ArtifactPath: "semantic/customer/model.tei", Role: sourceindex.RoleDefinition},
		{Subject: data, ArtifactPath: "semantic/customer/model.tei", Role: sourceindex.RoleDefinition},
		{Subject: relation, ArtifactPath: "semantic/customer/rules.tei", Role: sourceindex.RoleUsage},
		{Subject: data, ArtifactPath: "semantic/customer/rules.tei", Role: sourceindex.RoleUsage},
	}}
	// Reversing references is deliberate: output order comes from typed identity,
	// not from source discovery order.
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
		t.Fatalf("readers=%+v, want deterministic data then relation readers despite reversed input", trace.Readers)
	}
	if trace.Readers[0].Subject != trace.Readers[1].Subject || trace.Readers[0].ArtifactPath != trace.Readers[1].ArtifactPath {
		t.Fatalf("readers=%+v, want same ID and location distinguished by SubjectKind", trace.Readers)
	}
}
