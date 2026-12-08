package applicationview_test

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/semantic"
)

// The Environment read path refuses a `browse` Pattern, but until now nothing
// held the REASON it refuses with. The existing boundary test
// (browse_and_header_detail_boundary_test.go) asserts that a header-detail Query
// resolution is not produced for a browse Pattern and that the refusal names the
// Pattern; it does not pin which sentence the refusal uses.
//
// That matters because `ResolveHeaderDetailContractQuery` calls
// `ResolvePattern` first and returns its error unchanged. A browse Pattern with
// no Query therefore refuses with `browse Pattern ...のQueryを解決できません`,
// which is a sentence about a missing Query rather than about the kind. Only a
// browse Pattern whose Query resolves reaches the kind check, and only then does
// the refusal say `Pattern ...はheader-detailではありません: browse`.
//
// The expectation is the sentence the code states for the kind: the resolution
// is refused because the Pattern is not a header-detail Pattern, and a reader
// who declared `browse` is told exactly that rather than to go looking for a
// Query. Measured from the declaration, not from the run: a browse Pattern
// carries a Query of its own, so a refusal about a missing Query would name a
// defect the declaration does not have.
func TestTheEnvironmentReadRefusesABrowsePatternForItsKind(t *testing.T) {
	world := resolvableBrowseWorld()

	// The Pattern's own Query resolves, so nothing else can be the reason for
	// the refusal below. If this failed, the assertion would be about a broken
	// probe rather than about the kind.
	if _, err := driver.NewResolver(world).ResolvePattern("stock_app", "stock.items"); err != nil {
		t.Fatalf("the probe's browse Pattern does not resolve, so the kind cannot be the reason: %v", err)
	}

	resolved, err := driver.NewResolver(world).ResolveHeaderDetailContractQuery("stock_app", "stock.items")
	if err != nil {
		// The refusal must be the kind's sentence, naming the Pattern and the
		// kind it is instead.
		for _, want := range []string{"stock.items", "header-detail", "browse"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal does not name %q, so a reader cannot tell the kind was wrong: %v", want, err)
			}
		}
		return
	}
	t.Fatalf("a header-detail Contract Query was resolved for a browse Pattern: %+v", resolved)
}

// resolvableBrowseWorld is one Application whose browse Pattern carries a Query
// and a readable Datasource, so `ResolvePattern` succeeds and the Environment
// path's own kind check is what refuses.
func resolvableBrowseWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "stock",
			Data: []semantic.Data{{
				ID: "stock.item",
				Attributes: []semantic.Attribute{
					{ID: "stock.item.item_id", Display: "品目", TypeRef: "std.identifier"},
				},
			}},
		}},
		Queries: []query.EmbeddedSQL{{
			ID:          "stock_app.items",
			Application: "stock_app",
			Datasource:  "store",
			ResultColumns: []query.ResultColumnMapping{
				{Column: "item_id", Attribute: "stock.item.item_id"},
			},
		}},
		Applications: []application.Application{{
			ID:           "stock_app",
			SemanticUses: []core.CanonicalID{"stock"},
			Databases: []application.DatabaseRequirement{
				{Alias: "store", TargetDatabase: "stock_db", Access: database.AccessRead},
			},
			Patterns: []application.Pattern{{
				ID: "stock.items", Kind: application.PatternBrowse,
				Data: "stock.item", Query: "stock_app.items", Datasource: "store",
			}},
		}},
		HeaderDetailContractQueryBindings: []realization.HeaderDetailContractQueryBinding{},
	}
}

// applicationview must not build a browse view through the header-detail path
// either, and this is the other half of the same boundary: the kind check there
// runs before anything about the relation, so its sentence is stable.
func TestThePageProjectionRefusesABrowsePatternForItsKind(t *testing.T) {
	_, err := applicationview.BuildHeaderDetail(resolvableBrowseWorld(), "stock_app", "stock.items")
	if err == nil {
		t.Fatal("a header-detail view was built over a browse Pattern")
	}
	for _, want := range []string{"stock.items", "header-detail", "browse"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the projection's refusal does not name %q: %v", want, err)
		}
	}
}
