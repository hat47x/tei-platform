package applicationview_test

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
)

// A `browse` Pattern is not a header-detail Pattern, and two entry points have
// to say so rather than build a header-detail view over it.
//
// Nothing held either refusal in place before this test: a change that started
// answering a header-detail view (or a header-detail Query resolution) for a
// browse Pattern would have passed every test here while silently changing what
// `tei view -environment` and the page projection answer.
//
// The expectation comes from the Pattern model: a Pattern's Kind is part of its
// declaration, so "which Pattern is this" is read from the declaration and never
// inferred from the fields it carries.
func TestAHeaderDetailViewRefusesABrowsePattern(t *testing.T) {
	world := browseAndDetailWorld()
	// Both kinds resolve, so a refusal below is about the kind rather than about
	// a missing Pattern.
	if kind, err := applicationview.PatternKind(world, "stock_app", "stock.items"); err != nil || kind != application.PatternBrowse {
		t.Fatalf("PatternKind(browse)=%q err=%v", kind, err)
	}
	if kind, err := applicationview.PatternKind(world, "stock_app", "stock.item_detail"); err != nil || kind != application.PatternHeaderDetail {
		t.Fatalf("PatternKind(header-detail)=%q err=%v", kind, err)
	}

	// 1. The page projection refuses it, naming the Pattern and its kind so the
	//    author learns which declaration was wrong.
	_, err := applicationview.BuildHeaderDetail(world, "stock_app", "stock.items")
	if err == nil {
		t.Fatalf("a header-detail view was built over a browse Pattern")
	}
	for _, want := range []string{"stock.items", "header-detail", "browse"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the projection's refusal does not name %q: %v", want, err)
		}
	}

	// 2. The Environment read path refuses it too, and never resolves a
	//    header-detail Contract Query for it. Which sentence it uses depends on
	//    what is checked first: this probe's browse Pattern carries no Query, so
	//    the resolver reports that before the kind. What this asserts is the
	//    property the product needs -- a header-detail resolution is not produced
	//    for a browse Pattern -- and that the refusal names the Pattern.
	_, err = driver.NewResolver(world).ResolveHeaderDetailContractQuery("stock_app", "stock.items")
	if err == nil {
		t.Fatalf("a header-detail Contract Query was resolved for a browse Pattern")
	}
	if !strings.Contains(err.Error(), "stock.items") {
		t.Errorf("the resolver's refusal does not name the Pattern: %v", err)
	}
}

// browseAndDetailWorld is one Application holding a browse Pattern and a
// header-detail Pattern over the same Data, written from the Pattern model rather
// than from the reference Workspace's current declarations.
func browseAndDetailWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "stock",
			Data: []semantic.Data{{
				ID: "stock.item",
				Attributes: []semantic.Attribute{
					{ID: "stock.item.item_id", Display: "品目", TypeRef: "std.identifier"},
					{ID: "stock.item.quantity", Display: "数量", TypeRef: "std.integer"},
				},
			}},
		}},
		Applications: []application.Application{{
			ID:           "stock_app",
			SemanticUses: []core.CanonicalID{"stock"},
			Patterns: []application.Pattern{
				{ID: "stock.items", Kind: application.PatternBrowse, Data: "stock.item"},
				{ID: "stock.item_detail", Kind: application.PatternHeaderDetail, Data: "stock.item"},
			},
		}},
		// The header-detail read path needs a binding to resolve a Pattern; its
		// absence would make the refusal be about the binding rather than the kind.
		HeaderDetailContractQueryBindings: []realization.HeaderDetailContractQueryBinding{},
	}
}
