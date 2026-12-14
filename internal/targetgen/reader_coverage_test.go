package targetgen_test

import (
	"path/filepath"
	"testing"

	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// The stock-ledger reader is declared by a header-detail binding that covers
// stock.warehouse.stock, and its SQL is the plain parent-column read of the
// persistence table. The generator resolves that through the shared coverage
// authority and carries the physical facts the generated program re-checks.
func TestReaderCarriesTheResolvedRelationCoverage(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "stock-ledger")
	loaded, err := workspace.LoadForGeneration(root)
	if err != nil {
		t.Fatal(err)
	}
	readers, err := targetgen.DeclaredReaders(loaded)
	if err != nil {
		t.Fatal(err)
	}
	const id = "stock_core/stock_core.stock_item/find_by_warehouse/sql/postgres"
	for _, reader := range readers {
		if reader.ID != id {
			continue
		}
		if reader.Coverage == nil {
			t.Fatalf("reader %s carries no coverage qualification", id)
		}
		if !reader.Coverage.Complete {
			t.Fatalf("the stock-ledger reader should qualify complete: %+v", reader.Coverage)
		}
		if reader.Coverage.Basis == "" {
			t.Fatalf("a complete qualification must say what it matched: %+v", reader.Coverage)
		}
		if reader.Coverage.PhysicalSchema != "public" || reader.Coverage.PhysicalTable != "stock_items" {
			t.Fatalf("physical table is %s.%s", reader.Coverage.PhysicalSchema, reader.Coverage.PhysicalTable)
		}
		if len(reader.Coverage.DeclaredColumns) == 0 {
			t.Fatal("the resolved coverage carries no declared columns to verify")
		}
		return
	}
	t.Fatalf("reader %s was not declared", id)
}
