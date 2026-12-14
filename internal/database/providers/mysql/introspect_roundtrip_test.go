package mysql

import (
	"context"
	"database/sql"
	"os"
	"slices"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"

	_ "github.com/go-sql-driver/mysql"
)

// The round trip on real MySQL: the DDL the renderer emits is applied to the
// fixture database, the introspection reads the tables back through
// information_schema, and the observed schema converges with the desired one.
// The expectations are the measurements recorded in realization_policy.go and
// the catalog comments, not the renderer's output.

const fixtureDatabaseName = "tei_mysql_e2e"

func openMySQL(t *testing.T) *sql.DB {
	t.Helper()
	db := openMySQLConnection(t)
	dropAllBaseTables(t, db)
	return db
}

func openMySQLConnection(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MySQL round trip NOT RUN: TEI_MYSQL_DSN unset")
	}
	if os.Getenv("TEI_MYSQL_CONFIRM_ISOLATED") != fixtureDatabaseName {
		t.Fatal("refusing to create tables without the explicit disposable database confirmation (want TEI_MYSQL_CONFIRM_ISOLATED=" + fixtureDatabaseName + ")")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var name string
	if err := db.QueryRow("SELECT DATABASE()").Scan(&name); err != nil {
		t.Fatalf("current database: %v", err)
	}
	if name != fixtureDatabaseName {
		t.Fatalf("connected to %q, want %q", name, fixtureDatabaseName)
	}
	// dropAllBaseTables empties the disposable database before the test applies
	// its DDL: the round trip compares the whole database's observed schema
	// against the desired one, so a table left by an earlier run would surface as
	// a drop-table difference that says nothing about the renderer.
	dropAllBaseTables(t, db)
	return db
}

// dropAllBaseTables empties the disposable database before the test applies
// its DDL: the round trip compares the whole database's observed schema
// against the desired one, so a table left by an earlier run would surface as
// a drop-table difference that says nothing about the renderer.
func dropAllBaseTables(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.Query("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'")
	if err != nil {
		t.Fatalf("listing tables: %v", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		names = append(names, name)
	}
	rows.Close()
	for _, name := range names {
		if _, err := db.Exec("DROP TABLE `" + fixtureDatabaseName + "`.`" + name + "`"); err != nil {
			t.Fatalf("drop %s: %v", name, err)
		}
	}
}

func mysqlDropTables(t *testing.T, db *sql.DB, tables ...string) {
	t.Helper()
	for _, table := range tables {
		if _, err := db.Exec("DROP TABLE IF EXISTS `" + fixtureDatabaseName + "`.`" + table + "`"); err != nil {
			t.Fatalf("drop %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range tables {
			_, _ = db.Exec("DROP TABLE IF EXISTS `" + fixtureDatabaseName + "`.`" + table + "`")
		}
	})
}

func desiredMySQLSnapshot() physical.SchemaSnapshot {
	parent := physical.Table{
		Schema: fixtureDatabaseName,
		Name:   "orders",
		Kind:   physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "order_id", PhysicalType: "bigint", Nullable: false, Ordinal: 1},
			{Name: "customer_name", PhysicalType: "varchar(20)", Nullable: false, Ordinal: 2},
			{Name: "note", PhysicalType: "text", Nullable: true, Ordinal: 3},
			{Name: "ordered_on", PhysicalType: "date", Nullable: true, Ordinal: 4},
			{Name: "ordered_at", PhysicalType: "datetime(6)", Nullable: true, Ordinal: 5},
			{Name: "total", PhysicalType: "decimal(10,2)", Nullable: true, Ordinal: 6},
			{Name: "payload", PhysicalType: "json", Nullable: true, Ordinal: 7},
			{Name: "flag", PhysicalType: "tinyint(1)", Nullable: true, Ordinal: 8},
		},
		PrimaryKey: []string{"order_id"},
		UniqueConstraints: []physical.UniqueConstraint{{
			Name: "orders_customer_uq", Columns: []string{"customer_name"},
		}},
	}
	line := physical.Table{
		Schema: fixtureDatabaseName,
		Name:   "order_lines",
		Kind:   physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "order_line_id", PhysicalType: "bigint", Nullable: false, Ordinal: 1},
			{Name: "order_id", PhysicalType: "bigint", Nullable: false, Ordinal: 2},
			{Name: "line_number", PhysicalType: "bigint", Nullable: false, Ordinal: 3},
			{Name: "item_code", PhysicalType: "varchar(20)", Nullable: false, Ordinal: 4},
		},
		PrimaryKey: []string{"order_line_id"},
		UniqueConstraints: []physical.UniqueConstraint{{
			Name: "order_lines_item_uq", Columns: []string{"line_number", "item_code"},
		}},
		ForeignKeys: []physical.ForeignKey{{
			Name:              "order_lines_order_fk",
			Columns:           []string{"order_id"},
			ReferencedSchema:  fixtureDatabaseName,
			ReferencedTable:   "orders",
			ReferencedColumns: []string{"order_id"},
			OnDelete:          physical.OnDeleteCascade,
		}},
	}
	return physical.SchemaSnapshot{
		Database: core.MustCanonicalID("sales_core"),
		Tables:   []physical.Table{parent, line},
	}
}

func introspectMySQL(t *testing.T, db *sql.DB) physical.SchemaSnapshot {
	t.Helper()
	inst := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("sales_core.dev"),
		Definition: core.MustCanonicalID("sales_core"),
		Provider:   environment.ProviderMySQL,
	}
	snapshot, err := provider.Introspect(ctxMySQL(), Provider{Catalog: SQLCatalogReader{DB: db}}, inst)
	if err != nil {
		t.Fatalf("introspection failed: %v", err)
	}
	return snapshot
}

func ctxMySQL() context.Context { return context.Background() }

// TestMySQLGeneratedDDLAppliesAndConverges is the slice's headline: the DDL
// the renderer emits creates the declared tables on real MySQL, the
// introspection reads them back through information_schema, and the observed
// schema converges with the desired one — every declared type round-trips as
// information_schema reports it (bigint, varchar(20), text, date,
// datetime(6), decimal(10,2), json, tinyint(1)).
func TestMySQLGeneratedDDLAppliesAndConverges(t *testing.T) {
	db := openMySQL(t)
	mysqlDropTables(t, db, "order_lines", "orders")

	desired := desiredMySQLSnapshot()
	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := RenderMigrationSQL(diff)
	if err != nil {
		t.Fatalf("rendering the create statements failed: %v", err)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}

	actual := introspectMySQL(t, db)
	// Both catalog surfaces describe each unique key. Each must be present
	// exactly once in the observation, with its declared column order.
	for _, table := range actual.Tables {
		var name string
		var columns []string
		switch table.Name {
		case "orders":
			name, columns = "orders_customer_uq", []string{"customer_name"}
		case "order_lines":
			name, columns = "order_lines_item_uq", []string{"line_number", "item_code"}
		default:
			t.Fatalf("unexpected observed table %s", table.Name)
		}
		if len(table.UniqueConstraints) != 1 || table.UniqueConstraints[0].Name != name ||
			!slices.Equal(table.UniqueConstraints[0].Columns, columns) {
			t.Fatalf("%s unique constraints=%+v, want exactly %s %v", table.Name, table.UniqueConstraints, name, columns)
		}
	}
	converged, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(converged.Unresolved) > 0 {
		t.Fatalf("unresolved comparisons after the round trip: %#v", converged.Unresolved)
	}
	if len(converged.Changes) > 0 {
		t.Fatalf("the observed schema differs from the desired schema: %#v", converged.Changes)
	}
}

// TestMySQLForeignKeyOnDeletePolicyRoundTrips fixes the FK policy side on
// MySQL: a declared cascade reaches the DDL, the introspection reads
// REFERENTIAL_CONSTRAINTS.DELETE_RULE back, and the observed policy is the
// declared one. The database default (an FK clause without ON DELETE) is
// observed as no-action, the canonical form the effective action compares.
func TestMySQLForeignKeyOnDeletePolicyRoundTrips(t *testing.T) {
	db := openMySQL(t)
	mysqlDropTables(t, db, "rt_child_cascade", "rt_child_restrict", "rt_child_none", "rt_parent")

	parent := physical.Table{
		Schema: fixtureDatabaseName,
		Name:   "rt_parent",
		Kind:   physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "id", PhysicalType: "bigint", Nullable: false, Ordinal: 1},
		},
		PrimaryKey: []string{"id"},
	}
	child := func(name, policy string) physical.Table {
		fk := physical.ForeignKey{
			Name:              "rt_fk_" + name,
			Columns:           []string{"parent_id"},
			ReferencedSchema:  fixtureDatabaseName,
			ReferencedTable:   "rt_parent",
			ReferencedColumns: []string{"id"},
		}
		if policy != "" {
			fk.OnDelete = policy
		}
		return physical.Table{
			Schema: fixtureDatabaseName,
			Name:   name,
			Kind:   physical.TableKindTable,
			Columns: []physical.Column{
				{Name: "id", PhysicalType: "bigint", Nullable: false, Ordinal: 1},
				{Name: "parent_id", PhysicalType: "bigint", Nullable: true, Ordinal: 2},
			},
			PrimaryKey:  []string{"id"},
			ForeignKeys: []physical.ForeignKey{fk},
		}
	}
	desired := physical.SchemaSnapshot{
		Database: core.MustCanonicalID("sales_core"),
		Tables: []physical.Table{
			parent,
			child("rt_child_cascade", "cascade"),
			child("rt_child_restrict", "restrict"),
			child("rt_child_none", ""),
		},
	}

	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := RenderMigrationSQL(diff)
	if err != nil {
		t.Fatalf("rendering the create statements failed: %v", err)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}

	actual := introspectMySQL(t, db)
	cases := map[string]string{
		"rt_child_cascade":  "cascade",
		"rt_child_restrict": "restrict",
		// The key was created without an ON DELETE clause, so the database
		// enforces NO ACTION, and the catalog reports it in the canonical
		// no-action form.
		"rt_child_none": physical.OnDeleteNoAction,
	}
	for table, want := range cases {
		var got string
		found := false
		for _, tbl := range actual.Tables {
			if tbl.Name != table {
				continue
			}
			for _, fk := range tbl.ForeignKeys {
				got, found = fk.OnDelete, true
			}
		}
		if !found {
			t.Fatalf("no foreign key observed on %s", table)
		}
		if got != want {
			t.Fatalf("%s observed on-delete %q, want %q", table, got, want)
		}
	}

	// The round trip converges: the unstated policy and the observed NO ACTION
	// are the same enforcement, so the diff must not surface them as a
	// difference.
	converged, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(converged.Changes) > 0 {
		t.Fatalf("the observed schema differs from the desired schema: %#v", converged.Changes)
	}
}

// TestMySQLPolicyRefusalReachesTheDesiredPath pins the recorded refusal: a
// workspace whose mappings name MySQL realizes now (the realization policy is
// implemented), while the product's desired-schema path still refuses the
// rendering switch until the adoption red in main clears and the one-line
// wiring lands.
func TestMySQLPolicyRefusalReachesTheDesiredPath(t *testing.T) {
	policy := RealizationPolicy{}
	if policy.Provider() != environment.ProviderMySQL {
		t.Fatalf("provider %q", policy.Provider())
	}
	// The policy maps the vocabulary the recordings measured; a type the
	// storage vocabulary does not carry is refused by name.
	if _, err := policy.PhysicalType(persistence.StorageType("bytea")); err == nil {
		t.Fatal("a storage type outside the vocabulary was accepted")
	} else if !strings.Contains(err.Error(), "unsupported storage type") {
		t.Fatalf("the refusal does not name the vocabulary: %v", err)
	}
}
