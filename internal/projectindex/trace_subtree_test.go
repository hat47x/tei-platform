package projectindex_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// A parent's own files declare little; the rules and data live in its
// children. Tracing the parent answered "change scope: none", which reads as
// "changing this subtree affects nothing" while an outside unit read the
// child's meaning all along.
func TestTraceOfAParentShowsWhatTheSubtreeDeclaresAndWhoOutsideReadsIt(t *testing.T) {
	managed := []workspace.ManagedFile{
		{Path: "semantic/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/design/leaf/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/design/leaf/rules.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/design/leaf/own-use.tei", SourceRoot: "semantic"},
		// The observer lives in a different source root, so it is beside the
		// design unit rather than one of its children: a reader below the
		// semantic root would be inside the subtree, not outside it.
		{Path: "other/index.tei.md", SourceRoot: "other"},
		{Path: "other/reader.tei", SourceRoot: "other"},
	}
	indexes := []workspace.FeatureIndex{
		{ID: "design", Title: "設計資産", Summary: "入口", File: "semantic/index.tei.md", Dir: "semantic"},
		{ID: "design.leaf", Title: "葉", Summary: "規則", File: "semantic/design/leaf/index.tei.md",
			Dir: "semantic/design/leaf", HasParent: true, Parent: "design"},
		{ID: "observer", Title: "観測", Summary: "外の単位", File: "other/index.tei.md", Dir: "other"},
	}
	sources := sourceindex.Index{References: []sourceindex.Reference{
		{Subject: sourceindex.Subject{Kind: "semantic-validation", ID: "design.leaf.rule"},
			ArtifactPath: "semantic/design/leaf/rules.tei.md", Role: sourceindex.RoleDefinition},
		{Subject: sourceindex.Subject{Kind: "semantic-validation", ID: "design.leaf.rule"},
			ArtifactPath: "other/reader.tei", Role: sourceindex.RoleUsage},
		{Subject: sourceindex.Subject{Kind: "semantic-validation", ID: "design.leaf.rule"},
			ArtifactPath: "semantic/design/leaf/own-use.tei", Role: sourceindex.RoleUsage},
	}}
	idx := projectindex.Build(managed, indexes, sources)
	trace, found := idx.TraceFeatureWithSources(core.MustCanonicalID("design"), sources)
	if !found {
		t.Fatal("design was not found")
	}
	if trace.SubtreeDeclares != 1 {
		t.Fatalf("subtreeDeclares=%d, want the leaf's one subject", trace.SubtreeDeclares)
	}
	// The leaf's own use closes inside the subtree; only the observer is an
	// outside reader of the subtree's meaning.
	if len(trace.SubtreeReaders) != 1 {
		t.Fatalf("subtreeReaders=%+v, want only the outside reader", trace.SubtreeReaders)
	}
	reader := trace.SubtreeReaders[0]
	if reader.Subject != "design.leaf.rule" || reader.Feature != "observer" ||
		reader.ArtifactPath != "other/reader.tei" || reader.Role != "usage" {
		t.Fatalf("subtreeReader=%+v", reader)
	}
	// The parent declares nothing itself here, so its own scope stays empty: the
	// two answers are about different things and must not be merged.
	if len(trace.Declares) != 0 || len(trace.Readers) != 0 {
		t.Fatalf("own declares=%+v readers=%+v, want the parent's own scope to stay empty", trace.Declares, trace.Readers)
	}
}

// A leaf has nothing below it, so the subtree projection stays absent rather
// than reporting an empty count as a measurement.
func TestTraceOfALeafHasNoSubtreeScope(t *testing.T) {
	managed := []workspace.ManagedFile{
		{Path: "semantic/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/leaf/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/leaf/rules.tei.md", SourceRoot: "semantic"},
	}
	indexes := []workspace.FeatureIndex{
		{ID: "design", Title: "設計資産", Summary: "入口", File: "semantic/index.tei.md", Dir: "semantic"},
		{ID: "leaf", Title: "葉", Summary: "規則", File: "semantic/leaf/index.tei.md",
			Dir: "semantic/leaf", HasParent: true, Parent: "design"},
	}
	sources := sourceindex.Index{References: []sourceindex.Reference{
		{Subject: sourceindex.Subject{Kind: "semantic-validation", ID: "leaf.rule"},
			ArtifactPath: "semantic/leaf/rules.tei.md", Role: sourceindex.RoleDefinition},
	}}
	idx := projectindex.Build(managed, indexes, sources)
	trace, found := idx.TraceFeatureWithSources(core.MustCanonicalID("leaf"), sources)
	if !found {
		t.Fatal("leaf was not found")
	}
	if trace.SubtreeDeclares != 0 || len(trace.SubtreeReaders) != 0 {
		t.Fatalf("subtreeDeclares=%d readers=%+v, want none below a leaf", trace.SubtreeDeclares, trace.SubtreeReaders)
	}
	if len(trace.Declares) != 1 || trace.Declares[0] != "leaf.rule" {
		t.Fatalf("declares=%+v, want the leaf's own subject", trace.Declares)
	}
}
