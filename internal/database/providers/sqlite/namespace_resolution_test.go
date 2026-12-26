package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/database/realization"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
	workspacepkg "tei/internal/workspace"
)

// TestSQLiteResolvesAnotherProvidersNamespace pins the translation the
// reference Workspace depends on.
//
// The reference Workspace declares `table public.orders` because its database
// is PostgreSQL. SQLite has one namespace, `main`, and its catalog always
// reports main.<name>. So the declared name has to become `main` on the way to
// the Desired schema, or the two snapshots never compare as the same table.
//
// The expected values are written from what SQLite's catalog reports, not from
// the resolver's output.
func TestSQLiteResolvesAnotherProvidersNamespace(t *testing.T) {
	cases := []struct {
		name  string
		table string
		want  string
		other string
	}{
		{name: "a PostgreSQL namespace", table: "public.orders", want: "main.orders"},
		{name: "an unqualified name", table: "orders", want: "main.orders"},
		{name: "SQLite's own namespace", table: "main.orders", want: "main.orders"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mapping := persistence.Mapping{
				ID:           core.MustCanonicalID("d.order"),
				Database:     core.MustCanonicalID("d"),
				SemanticData: core.MustCanonicalID("sales.order"),
				Table:        tc.table,
				Columns: []persistence.ColumnMapping{
					{Attribute: core.MustCanonicalID("sales.order.id"), Column: "id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				},
				PrimaryKey: []core.CanonicalID{core.MustCanonicalID("sales.order.id")},
			}
			desired, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "d", environment.ProviderSQLite)
			if err != nil {
				t.Fatalf("realization failed: %v", err)
			}
			if len(desired.Tables) != 1 {
				t.Fatalf("tables=%#v", desired.Tables)
			}
			if got := desired.Tables[0].QualifiedName(); got != tc.want {
				t.Fatalf("qualified name=%q, want %q", got, tc.want)
			}
		})
	}
}

// TestSQLiteRefusesTwoNamespacesItCannotHold checks the case where collapsing
// would lose what the mapping said.
//
// One namespace is a label SQLite can carry into its one namespace. Two are a
// statement that two groups of tables must not meet, and SQLite cannot honour
// that. The refusal names both namespaces so the reader can see which
// declaration to change.
func TestSQLiteRefusesTwoNamespacesItCannotHold(t *testing.T) {
	mapping := func(id, table string) persistence.Mapping {
		return persistence.Mapping{
			ID:           core.MustCanonicalID(id),
			Database:     core.MustCanonicalID("d"),
			SemanticData: core.MustCanonicalID(id),
			Table:        table,
			Columns: []persistence.ColumnMapping{
				{Attribute: core.MustCanonicalID(id + ".id"), Column: "id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			},
			PrimaryKey: []core.CanonicalID{core.MustCanonicalID(id + ".id")},
		}
	}
	mappings := []persistence.Mapping{
		mapping("d.orders", "public.orders"),
		mapping("d.lines", "archive.lines"),
	}
	_, err := realization.RealizeDesired(mappings, "d", environment.ProviderSQLite)
	if err == nil {
		t.Fatal("two namespaces were realized into the one SQLite holds")
	}
	for _, want := range []string{"public", "archive", "main"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal does not name %q: %v", want, err)
		}
	}

	// The same two namespaces are fine on a provider that holds several.
	if _, err := realization.RealizeDesired(mappings, "d", environment.ProviderPostgres); err != nil {
		t.Fatalf("the same mappings failed on postgres: %v", err)
	}
}

// TestPostgresKeepsItsDeclaredNamespace checks that the translation is
// SQLite's own and does not leak into another provider.
func TestPostgresKeepsItsDeclaredNamespace(t *testing.T) {
	mapping := persistence.Mapping{
		ID:           core.MustCanonicalID("d.orders"),
		Database:     core.MustCanonicalID("d"),
		SemanticData: core.MustCanonicalID("sales.order"),
		Table:        "public.orders",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.MustCanonicalID("sales.order.id"), Column: "id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
		},
		PrimaryKey: []core.CanonicalID{core.MustCanonicalID("sales.order.id")},
	}
	desired, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "d", environment.ProviderPostgres)
	if err != nil {
		t.Fatalf("realization failed: %v", err)
	}
	if got := desired.Tables[0].QualifiedName(); got != "public.orders" {
		t.Fatalf("postgres qualified name=%q, want public.orders", got)
	}
}

// TestSQLiteForeignKeyLandsInTheResolvedNamespace checks that a foreign key
// follows the same namespace as the table it points at.
//
// A foreign key that kept the declared namespace while its table moved to
// `main` would name a table that does not exist, and the difference would
// appear as a missing constraint rather than as a wrong namespace.
func TestSQLiteForeignKeyLandsInTheResolvedNamespace(t *testing.T) {
	mappings := []persistence.Mapping{
		{
			ID:           core.MustCanonicalID("d.order"),
			Database:     core.MustCanonicalID("d"),
			SemanticData: core.MustCanonicalID("sales.order"),
			Table:        "public.orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: core.MustCanonicalID("sales.order.id"), Column: "id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			},
			PrimaryKey: []core.CanonicalID{core.MustCanonicalID("sales.order.id")},
		},
		{
			ID:           core.MustCanonicalID("d.line"),
			Database:     core.MustCanonicalID("d"),
			SemanticData: core.MustCanonicalID("sales.line"),
			Table:        "public.order_lines",
			Columns: []persistence.ColumnMapping{
				{Attribute: core.MustCanonicalID("sales.line.order_id"), Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			},
			ForeignKeys: []persistence.ForeignKeyMapping{{
				Name:                 "order_lines_order_fk",
				ReferencedMapping:    core.MustCanonicalID("d.order"),
				Attributes:           []core.CanonicalID{core.MustCanonicalID("sales.line.order_id")},
				ReferencedAttributes: []core.CanonicalID{core.MustCanonicalID("sales.order.id")},
			}},
		},
	}
	desired, err := realization.RealizeDesired(mappings, "d", environment.ProviderSQLite)
	if err != nil {
		t.Fatalf("realization failed: %v", err)
	}
	var found bool
	for _, table := range desired.Tables {
		if table.Name != "order_lines" {
			continue
		}
		found = true
		if len(table.ForeignKeys) != 1 {
			t.Fatalf("foreign keys=%#v", table.ForeignKeys)
		}
		fk := table.ForeignKeys[0]
		if fk.ReferencedSchema != "main" || fk.ReferencedTable != "orders" {
			t.Fatalf("foreign key target=%#v, want main.orders", fk)
		}
	}
	if !found {
		t.Fatalf("order_lines was not realized: %#v", desired.Tables)
	}

	// The realized schema can be created, and reads back as the same schema.
	// SQLite reports neither declared constraint name, so neither is a difference.
	for i := range desired.Tables {
		if desired.Tables[i].Name == "order_lines" {
			desired.Tables[i].UniqueConstraints = []physical.UniqueConstraint{{Name: "order_lines_once", Columns: []string{"order_id"}}}
		}
	}
	db := onDeleteDB(t)
	applyOnDelete(t, db, desired)
	diff, err := schemadiff.Compare(desired, introspectOnDelete(t, db))
	if err != nil || len(diff.Changes)+len(diff.Unresolved) > 0 {
		t.Fatalf("the applied schema differs from the desired schema: %#v err=%v", diff, err)
	}
}

// TestSQLiteReferenceWorkspaceRendersAndConverges is the end-to-end proof on
// the Workspace the repository ships.
//
// It renders the Desired schema for SQLite from the reference Workspace's own
// mappings, applies the rendered DDL to a real SQLite database, reads the
// database back, and requires no difference. The expectation is the catalog's
// own answer: every table is in `main`, and the columns, keys and index are
// the ones the mapping declared.
func TestSQLiteReferenceWorkspaceRendersAndConverges(t *testing.T) {
	workspace := referenceWorkspaceRoot(t)
	mappings := loadReferenceMappings(t, workspace)

	desired, err := realization.RealizeDesired(mappings, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatalf("realizing the reference Workspace for sqlite failed: %v", err)
	}
	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err != nil {
		t.Fatalf("rendering the create statements failed: %v", err)
	}
	for _, statement := range statements {
		if strings.Contains(statement, "public") {
			t.Fatalf("a statement still names another provider's namespace: %s", statement)
		}
	}

	db := openApplyDB(t)
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}

	inst := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("sales_core.dev"),
		Definition: core.MustCanonicalID("sales_core"),
		Provider:   environment.ProviderSQLite,
	}
	actual, err := provider.Introspect(context.Background(), sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, inst)
	if err != nil {
		t.Fatalf("introspection failed: %v", err)
	}

	orders, ok := actual.Table("main.orders")
	if !ok {
		t.Fatalf("main.orders was not read back: %#v", actual.Tables)
	}
	if len(orders.Columns) != 7 {
		t.Fatalf("orders columns=%#v", orders.Columns)
	}
	if orders.Columns[4].PhysicalType != "TEXT" {
		t.Fatalf("total_amount declared type=%q, want TEXT", orders.Columns[4].PhysicalType)
	}
	if len(orders.PrimaryKey) != 1 || orders.PrimaryKey[0] != "order_id" {
		t.Fatalf("orders primary key=%#v", orders.PrimaryKey)
	}
	if len(orders.Indexes) != 1 || orders.Indexes[0].Name != "orders_customer_idx" {
		t.Fatalf("orders indexes=%#v", orders.Indexes)
	}

	afterApply, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterApply.Unresolved) > 0 {
		t.Fatalf("unresolved comparisons after apply: %#v", afterApply.Unresolved)
	}
	if len(afterApply.Changes) > 0 {
		t.Fatalf("the applied schema differs from the desired schema: %#v", afterApply.Changes)
	}
}

// referenceWorkspaceRoot returns the repository's reference Workspace.
func referenceWorkspaceRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); err != nil {
		t.Skipf("the reference Workspace is not available here: %v", err)
	}
	return root
}

// loadReferenceMappings reads the reference Workspace's persistence mappings
// through the product's own loader, so the test uses the same declarations the
// product reads.
func loadReferenceMappings(t *testing.T, workspace string) []persistence.Mapping {
	t.Helper()
	loaded, err := workspacepkg.Load(workspace)
	if err != nil {
		t.Fatalf("reading the reference Workspace failed: %v", err)
	}
	mappings := loaded.World.Persistence
	if len(mappings) == 0 {
		t.Fatal("the reference Workspace declared no persistence mapping")
	}
	return mappings
}
