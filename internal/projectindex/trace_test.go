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

func TestTraceFeatureOfAnUnknownIDIsNotFound(t *testing.T) {
	idx := traceIndex()
	if _, found := idx.TraceFeature(core.MustCanonicalID("unknown")); found {
		t.Fatal("unknown feature was found; the trace must not invent a unit")
	}
}
