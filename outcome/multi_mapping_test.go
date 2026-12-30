package tabledoc

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
)

// A second mapping of the same Data must not replace the first one's columns,
// and neither the order nor the ids decide which is shown.
func TestEveryMappingOfADataKeepsItsColumns(t *testing.T) {
	second := persistence.Mapping{ID: "m.archive", Database: "archive", SemanticData: "s.order", Table: "old_orders",
		Columns: []persistence.ColumnMapping{{Attribute: "s.order.no", Column: "no", Storage: persistence.StorageText, Nullability: persistence.Optional}}}
	w := world()
	w.Persistence = append(w.Persistence, second)
	doc, err := Render(w)
	if err != nil {
		t.Fatal(err)
	}
	want := "| no（`m.archive`）、order_no（`m.order`） | " + string(persistence.StorageText) + "（`m.archive`）、" + string(persistence.StorageVarchar) + "（`m.order`） | " + string(persistence.Optional) + "（`m.archive`）、" + string(persistence.Required) + "（`m.order`） |"
	if !strings.Contains(doc.Markdown, want) {
		t.Fatalf("missing %q in:\n%s", want, doc.Markdown)
	}
	reordered := world()
	reordered.Persistence = append([]persistence.Mapping{second}, reordered.Persistence...)
	other, _ := Render(reordered)
	if !strings.Contains(other.Markdown, want) {
		t.Fatal("the order of the mappings changed the columns")
	}
	one, _ := Render(world())
	if !strings.Contains(one.Markdown, "| order_no | ") || strings.Contains(one.Markdown, "order_no（") {
		t.Fatal("a single mapping is written differently")
	}
}
