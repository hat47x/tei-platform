package projectindex_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func traceIndex() projectindex.Index {
	managed := []workspace.ManagedFile{
		{Path: "semantic/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/root.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/sales/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/sales/order.tei.md", SourceRoot: "semantic"},
	}
	indexes := []workspace.FeatureIndex{
		{ID: "design", Title: "設計資産", Summary: "入口", File: "semantic/index.tei.md", Dir: "semantic"},
		{ID: "sales", Title: "販売", Summary: "受注", File: "semantic/sales/index.tei.md", Dir: "semantic/sales",
			HasParent: true, Parent: "design",
			Entries:  []workspace.FeatureIndexEntry{{Path: "semantic/sales/order.tei.md"}},
			Requires: []workspace.FeatureIndexReference{{ID: "customer.customer"}}},
	}
	idx := projectindex.Build(managed, indexes, sourceindex.Index{})
	return idx
}

func TestTraceFeatureCarriesPathChildrenAndReadingOrder(t *testing.T) {
	idx := traceIndex()
	trace, found := idx.TraceFeature(core.MustCanonicalID("sales"))
	if !found {
		t.Fatal("sales was not found")
	}
	if len(trace.Path) != 2 || trace.Path[0].ID != "design" || trace.Path[1].ID != "sales" {
		t.Fatalf("path=%+v", trace.Path)
	}
	if trace.ReadingOrder != 2 {
		t.Fatalf("readingOrder=%d, want 2", trace.ReadingOrder)
	}
	if !trace.InStartHere {
		t.Fatal("sales is in startHere")
	}
	if trace.Feature.Summary != "受注" {
		t.Fatalf("feature=%+v", trace.Feature)
	}
}

func TestTraceFeatureOfARootListsItsChildren(t *testing.T) {
	idx := traceIndex()
	trace, found := idx.TraceFeature(core.MustCanonicalID("design"))
	if !found {
		t.Fatal("design was not found")
	}
	if len(trace.Path) != 1 || trace.Path[0].ID != "design" {
		t.Fatalf("path=%+v", trace.Path)
	}
	if len(trace.Children) != 1 || trace.Children[0].ID != "sales" {
		t.Fatalf("children=%+v", trace.Children)
	}
	if trace.ReadingOrder != 1 {
		t.Fatalf("readingOrder=%d, want 1", trace.ReadingOrder)
	}
}

func TestTraceFeatureWithSourcesListsDeclaredMeaningAndReaders(t *testing.T) {
	managed := []workspace.ManagedFile{
		{Path: "semantic/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/design/reader.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/sales/index.tei.md", SourceRoot: "semantic"},
		{Path: "semantic/sales/order.tei.md", SourceRoot: "semantic"},
	}
	indexes := []workspace.FeatureIndex{
		{ID: "design", Title: "設計資産", Summary: "入口", File: "semantic/index.tei.md", Dir: "semantic"},
		{ID: "sales", Title: "販売", Summary: "受注", File: "semantic/sales/index.tei.md", Dir: "semantic/sales",
			HasParent: true, Parent: "design"},
	}
	sources := sourceindex.Index{References: []sourceindex.Reference{
		{Subject: sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, ArtifactPath: "semantic/sales/order.tei.md", Role: sourceindex.RoleDefinition},
		{Subject: sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.id"}, ArtifactPath: "semantic/sales/order.tei.md", Role: sourceindex.RoleDefinition},
		{Subject: sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, ArtifactPath: "semantic/design/reader.tei.md", Role: sourceindex.RoleUsage},
		{Subject: sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, ArtifactPath: "semantic/sales/order.tei.md", Role: sourceindex.RoleUsage},
	}}
	idx := projectindex.Build(managed, indexes, sources)
	trace, found := idx.TraceFeatureWithSources(core.MustCanonicalID("sales"), sources)
	if !found {
		t.Fatal("sales was not found")
	}
	if len(trace.Declares) != 2 || trace.Declares[0] != "sales.order" || trace.Declares[1] != "sales.order.id" {
		t.Fatalf("declares=%+v", trace.Declares)
	}
	if len(trace.Readers) != 2 {
		t.Fatalf("readers=%+v", trace.Readers)
	}
	if trace.Readers[0].Feature != "design" || trace.Readers[0].ArtifactPath != "semantic/design/reader.tei.md" {
		t.Fatalf("first reader=%+v", trace.Readers[0])
	}
	if trace.Readers[1].Feature != "sales" || trace.Readers[1].ArtifactPath != "semantic/sales/order.tei.md" {
		t.Fatalf("second reader=%+v", trace.Readers[1])
	}
}

func TestTraceFeatureOfAnUnknownIDIsNotFound(t *testing.T) {
	idx := traceIndex()
	if _, found := idx.TraceFeature(core.MustCanonicalID("unknown")); found {
		t.Fatal("unknown feature was found; the trace must not invent a unit")
	}
}

func TestTraceFeaturePreservesIndexErrorsAndPathFindings(t *testing.T) {
	idx := traceIndex()
	idx.Findings = []projectindex.Finding{
		{Code: "FEATURE_INDEX_PARENT_UNKNOWN", Severity: projectindex.SeverityError, Path: "semantic/index.tei.md"},
		{Code: "FEATURE_INDEX_DUPLICATE_ID", Severity: projectindex.SeverityError, Path: "other/index.tei.md"},
		{Code: "FEATURE_INDEX_REQUIRE_UNOBSERVED", Severity: projectindex.SeverityWarning, Path: "semantic/sales/index.tei.md"},
		{Code: "FEATURE_INDEX_DEPENDENCY_UNDECLARED", Severity: projectindex.SeverityWarning, Path: "semantic/index.tei.md"},
		{Code: "FEATURE_INDEX_FILE_UNOWNED", Severity: projectindex.SeverityWarning, Path: "other/unowned.tei.md"},
	}
	trace, found := idx.TraceFeature(core.MustCanonicalID("sales"))
	if !found {
		t.Fatal("sales was not found")
	}
	if len(trace.Findings) != 4 {
		t.Fatalf("findings=%+v, want four retained findings", trace.Findings)
	}
	for i := range trace.Findings {
		if trace.Findings[i].Code != idx.Findings[i].Code || trace.Findings[i].Path != idx.Findings[i].Path {
			t.Fatalf("finding %d=%+v, want %+v", i, trace.Findings[i], idx.Findings[i])
		}
	}
}

func TestTraceIncomingIsFeatureEdgesNotAllSubjectUsers(t *testing.T) {
	idx := traceIndex()
	idx.References = []projectindex.Reference{
		{From: "design", To: "sales", Kind: "feature", Declared: true},
		{From: "design", To: "sales", Kind: "subject", Declared: true},
		{From: "design", To: "sales.order", Kind: "subject", Observed: true},
		{From: "sales", To: "design", Kind: "feature", Observed: true},
	}
	trace, found := idx.TraceFeature(core.MustCanonicalID("sales"))
	if !found || len(trace.Incoming) != 1 || trace.Incoming[0].Kind != "feature" ||
		trace.Incoming[0].From != "design" || !trace.Incoming[0].Declared {
		t.Fatalf("incoming=%+v, want the single feature edge", trace.Incoming)
	}
	if len(trace.Outgoing) != 1 || trace.Outgoing[0].To != "design" {
		t.Fatalf("outgoing=%+v", trace.Outgoing)
	}
}
