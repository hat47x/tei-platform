package validation

import (
	"fmt"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// namespaceCountWorld builds a world with the given qualified table names, all
// mapped into one database.
func namespaceCountWorld(tables ...string) ir.World {
	world := ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{{ID: core.CanonicalID("sales.order")}},
		}},
	}
	for index, table := range tables {
		world.Persistence = append(world.Persistence, persistence.Mapping{
			ID:           core.CanonicalID(fmt.Sprintf("sales_core.mapping_%d", index)),
			Database:     core.CanonicalID("sales_core"),
			SemanticData: core.CanonicalID("sales.order"),
			Table:        table,
			Columns: []persistence.ColumnMapping{{
				Attribute:   core.CanonicalID("sales.order.id"),
				Column:      "id",
				Storage:     persistence.StorageInt64,
				Nullability: persistence.Required,
			}},
			PrimaryKey: []core.CanonicalID{core.CanonicalID("sales.order.id")},
		})
	}
	return world
}

// A database whose mappings name two namespaces is reported. SQLite holds one
// namespace and refuses to realize the tables, while PostgreSQL accepts several,
// so the same declaration builds on one provider and not another.
func TestNamespaceCountIsReportedForTwoNamespaces(t *testing.T) {
	w := namespaceCountWorld("public.orders", "shop.orders")
	out := ValidateDeclaredNamespaceCount(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if out[0].Code != "PERSISTENCE_NAMESPACE_COUNT" {
		t.Fatalf("code=%q", out[0].Code)
	}
	if out[0].Severity != Warning {
		t.Fatalf("severity=%v, want a warning: one namespace per database is SQLite's property", out[0].Severity)
	}
	if !strings.Contains(out[0].Message, "public") || !strings.Contains(out[0].Message, "shop") {
		t.Fatalf("message=%q, want both namespaces named", out[0].Message)
	}
}

// One namespace is what SQLite holds, so nothing is reported.
func TestNamespaceCountIsNotReportedForOneNamespace(t *testing.T) {
	w := namespaceCountWorld("public.orders", "public.items")
	if out := ValidateDeclaredNamespaceCount(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none for a single namespace", out)
	}
}

// An unqualified table name declares no namespace, so it is not counted: the
// provider supplies the default.
func TestNamespaceCountIsNotReportedForUnqualifiedTables(t *testing.T) {
	w := namespaceCountWorld("orders", "items")
	if out := ValidateDeclaredNamespaceCount(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none for tables that name no namespace", out)
	}
}
