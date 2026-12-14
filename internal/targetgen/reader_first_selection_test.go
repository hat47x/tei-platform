package targetgen_test

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// A caller that names a reader and omits -rule asks for every rule the reader
// can serve. A relation rule is included when the reader's declared binding
// covers its relation, so the default selection stops reporting it as
// unlowered; rules the reader cannot fill are reported with the reason.
func TestReaderFirstDefaultSelectionIncludesTheRelationRule(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "stock-ledger")
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "stock_core/stock_core.stock_item/find_by_warehouse/sql/postgres",
	})
	if err != nil {
		t.Fatalf("default selection with a reader: %v", err)
	}
	foundRelation := false
	for _, rule := range app.Rules {
		if rule.ID == "stock.warehouse.stock.sku_unique" {
			foundRelation = rule.RelationUnique && rule.Relation == "stock.warehouse.stock" &&
				rule.RelationKey == "stock.stock_item.sku"
			if !foundRelation {
				t.Fatalf("the relation rule was selected with the wrong content: %+v", rule)
			}
		}
	}
	if !foundRelation {
		t.Fatalf("the reader-first default selection did not include sku_unique; rules=%v skipped=%v",
			ruleIDs(app.Rules), app.Skipped)
	}
	for _, skipped := range app.Skipped {
		if skipped.ID == "stock.warehouse.stock.sku_unique" {
			t.Fatalf("the reader-first selection still reports the relation rule as skipped: %+v", skipped)
		}
		if strings.TrimSpace(skipped.Reason) == "" {
			t.Fatalf("a skipped rule carries no reason: %+v", skipped)
		}
	}
	if app.Reader == nil || app.Reader.Coverage == nil || !app.Reader.Coverage.Complete {
		t.Fatalf("the selected reader does not carry a complete coverage: %+v", app.Reader)
	}
}

func ruleIDs(rules []targetgen.Rule) []string {
	ids := make([]string, 0, len(rules))
	for _, rule := range rules {
		ids = append(ids, rule.ID)
	}
	return ids
}
