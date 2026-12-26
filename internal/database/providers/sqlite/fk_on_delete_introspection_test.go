package sqlite_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// These tests fix the on-delete round trip: a foreign key whose declared policy
// reaches the DDL must be observed back as the same policy, and a hand-made
// table whose policy differs from the declaration must surface as a policy
// difference, not converge silently.
//
// The declared vocabulary is cascade, restrict, and the database's default
// (stated by omitting the policy). SQLite's PRAGMA foreign_key_list reports
// NO ACTION for the default, so the catalog normalizes it into the canonical
// no-action form; SET NULL and SET DEFAULT normalize into their canonical
// forms too, and the diff surfaces a declaration pointed at them as a policy
// difference because the foreign-key declaration language does not offer
// them.

func onDeleteDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func onDeleteTable(policy string) physical.Table {
	fk := physical.ForeignKey{
		Name:              "orders_customer_fk",
		NameGenerated:     true,
		Columns:           []string{"customer_id"},
		ReferencedSchema:  "main",
		ReferencedTable:   "customers",
		ReferencedColumns: []string{"customer_id"},
	}
	if policy != "" {
		fk.OnDelete = policy
	}
	return physical.Table{
		Schema: "main",
		Name:   "orders",
		Kind:   physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "order_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
			{Name: "customer_id", PhysicalType: "INTEGER", Nullable: true, Ordinal: 2},
		},
		PrimaryKey:  []string{"order_id"},
		ForeignKeys: []physical.ForeignKey{fk},
	}
}

func onDeleteSnapshot(database string, tables ...physical.Table) physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: core.MustCanonicalID(database),
		Tables:   tables,
	}
}

// onDeleteCustomers is the referenced table the policies name.
func onDeleteCustomers() physical.Table {
	return physical.Table{
		Schema: "main",
		Name:   "customers",
		Kind:   physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
			{Name: "customer_name", PhysicalType: "TEXT", Nullable: false, Ordinal: 2},
		},
		PrimaryKey: []string{"customer_id"},
	}
}

func applyOnDelete(t *testing.T, db *sql.DB, desired physical.SchemaSnapshot) []string {
	t.Helper()
	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err != nil {
		t.Fatalf("rendering the create statements failed: %v", err)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}
	return statements
}

func introspectOnDelete(t *testing.T, db *sql.DB) physical.SchemaSnapshot {
	t.Helper()
	inst := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("d.dev"),
		Definition: core.MustCanonicalID("d"),
		Provider:   environment.ProviderSQLite,
	}
	snapshot, err := provider.Introspect(context.Background(), sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, inst)
	if err != nil {
		t.Fatalf("introspection failed: %v", err)
	}
	return snapshot
}

func observedOnDelete(t *testing.T, snapshot physical.SchemaSnapshot, table string) string {
	t.Helper()
	for _, tbl := range snapshot.Tables {
		if tbl.Name != table {
			continue
		}
		for _, fk := range tbl.ForeignKeys {
			return fk.OnDelete
		}
	}
	t.Fatalf("no foreign key observed on %s: %#v", table, snapshot.Tables)
	return ""
}

// TestSQLiteOnDeletePolicyRoundTripsThroughIntrospection is the round trip the
// goal asks for: each declared policy reaches the DDL, the DDL is applied to a
// real SQLite database, the introspection reads the policy back, and the
// observed policy is the declared one. The three declared values — cascade,
// restrict, and empty for the database's default — are each fixed.
func TestSQLiteOnDeletePolicyRoundTripsThroughIntrospection(t *testing.T) {
	cases := []struct {
		declared     string
		wantInDDL    string
		wantObserved string
	}{
		{"cascade", "ON DELETE CASCADE", "cascade"},
		{"restrict", "ON DELETE RESTRICT", "restrict"},
		// The database default is declared by omitting the policy, and observed
		// as NO ACTION, which the catalog normalizes into the canonical
		// no-action form. The unstated declaration and the observed default are
		// the same enforcement, so the round trip still converges.
		{"", "", physical.OnDeleteNoAction},
	}
	for _, tc := range cases {
		t.Run(tc.declared, func(t *testing.T) {
			db := onDeleteDB(t)
			desired := onDeleteSnapshot("d", onDeleteCustomers(), onDeleteTable(tc.declared))
			statements := applyOnDelete(t, db, desired)

			joined := strings.Join(statements, "\n")
			if tc.wantInDDL == "" {
				if strings.Contains(joined, "ON DELETE") {
					t.Fatalf("an empty policy must not render an on-delete clause: %v", statements)
				}
			} else if !strings.Contains(joined, tc.wantInDDL) {
				t.Fatalf("the declared policy did not reach the DDL: want %q in %v", tc.wantInDDL, statements)
			}

			actual := introspectOnDelete(t, db)
			got := observedOnDelete(t, actual, "orders")
			if got != tc.wantObserved {
				t.Fatalf("observed on-delete %q, want %q", got, tc.wantObserved)
			}

			// The round trip converges: the desired schema and the observed one
			// no longer differ.
			after, err := schemadiff.Compare(desired, actual)
			if err != nil {
				t.Fatal(err)
			}
			if len(after.Unresolved) > 0 {
				t.Fatalf("unresolved comparisons after round trip: %#v", after.Unresolved)
			}
			if len(after.Changes) > 0 {
				t.Fatalf("the observed schema differs from the desired schema: %#v", after.Changes)
			}
		})
	}
}

// TestSQLiteOnDeletePolicyDifferenceSurfacesAsRebuild is the refusal of silent
// convergence: a hand-made table carries ON DELETE SET NULL, which the declared
// vocabulary cannot state. Pointing the declaration (cascade) at that table
// must surface the difference as the drop-and-add pair, not report no change.
func TestSQLiteOnDeletePolicyDifferenceSurfacesAsRebuild(t *testing.T) {
	db := onDeleteDB(t)
	if _, err := db.Exec(`
		CREATE TABLE main.customers (customer_id INTEGER NOT NULL PRIMARY KEY, customer_name TEXT NOT NULL);
		CREATE TABLE main.orders (
			order_id INTEGER NOT NULL PRIMARY KEY,
			customer_id INTEGER,
			FOREIGN KEY (customer_id) REFERENCES customers(customer_id) ON DELETE SET NULL
		);
	`); err != nil {
		t.Fatal(err)
	}

	desired := onDeleteSnapshot("d", onDeleteCustomers(), onDeleteTable("cascade"))
	actual := introspectOnDelete(t, db)

	observed := observedOnDelete(t, actual, "orders")
	if observed != physical.OnDeleteSetNull {
		t.Fatalf("the raw policy was not observed as written: %q", observed)
	}

	diff, err := schemadiff.Compare(desired, actual)
	if err != nil {
		t.Fatal(err)
	}
	var drops, adds int
	for _, change := range diff.Changes {
		switch change.Kind {
		case schemadiff.DropForeignKey:
			drops++
		case schemadiff.AddForeignKey:
			adds++
		}
	}
	if drops != 1 || adds != 1 {
		t.Fatalf("the policy difference must surface as one drop and one add, got drops=%d adds=%d in %#v", drops, adds, diff.Changes)
	}
}

// A mapping cannot state an update action, so one in the database is reported
// and is not a difference. REFERENCES keeps the spelling it was written with,
// and the observation gives the table's own.
func TestSQLiteUpdateActionIsReportedAndTheReferencedTableIsSpelledAsItIs(t *testing.T) {
	for clause, want := range map[string]string{"": "", " ON UPDATE NO ACTION": "", " ON UPDATE CASCADE": physical.OnDeleteCascade, " ON UPDATE SET NULL": physical.OnDeleteSetNull} {
		db := onDeleteDB(t)
		if _, err := db.Exec(`CREATE TABLE customers (customer_id INTEGER NOT NULL, customer_name TEXT NOT NULL, PRIMARY KEY (customer_id));
			CREATE TABLE orders (order_id INTEGER NOT NULL, customer_id INTEGER, PRIMARY KEY (order_id), FOREIGN KEY (customer_id) REFERENCES CUSTOMERS (customer_id)` + clause + `)`); err != nil {
			t.Fatal(err)
		}
		actual := introspectOnDelete(t, db)
		orders, _ := actual.Table("main.orders")
		if len(orders.ForeignKeys) != 1 || orders.ForeignKeys[0].ReferencedTable != "customers" {
			t.Fatalf("%q: foreign keys=%#v", clause, orders.ForeignKeys)
		}
		diff, err := schemadiff.Compare(onDeleteSnapshot("d", onDeleteCustomers(), onDeleteTable("")), actual)
		if err != nil || len(diff.Changes)+len(diff.Unresolved) > 0 {
			t.Fatalf("%q: diff=%#v err=%v", clause, diff, err)
		}
		if got := len(diff.Undeclared); (got == 1) != (want != "") || got == 1 && diff.Undeclared[0].ActualValue != want {
			t.Fatalf("%q: undeclared=%#v want %q", clause, diff.Undeclared, want)
		}
	}
}

// SQLite folds the case of ASCII letters only. Taking one of these tables for the
// other would turn a broken reference into one that looks sound.
func TestSQLiteReferencedTableKeepsNonASCIICase(t *testing.T) {
	for name, ddl := range map[string]string{
		"both exist":    `CREATE TABLE "Ä" (id INTEGER PRIMARY KEY); CREATE TABLE "ä" (id INTEGER PRIMARY KEY);`,
		"only one does": `CREATE TABLE "Ä" (id INTEGER PRIMARY KEY);`,
	} {
		db := onDeleteDB(t)
		if _, err := db.Exec(ddl + `CREATE TABLE c (pid INTEGER REFERENCES "ä" (id))`); err != nil {
			t.Fatal(err)
		}
		c, _ := introspectOnDelete(t, db).Table("main.c")
		if len(c.ForeignKeys) != 1 || c.ForeignKeys[0].ReferencedTable != "ä" {
			t.Fatalf("%s: foreign keys=%#v", name, c.ForeignKeys)
		}
	}
}

// TestSQLiteRebuildKeepsTheDeclaredOnDeleteClause fixes the rebuild side of the
// policy: a declared cascade reaches the DDL, and a later rebuild (SQLite's
// only form for a declared-type change) recreates the foreign keys from the
// Desired definition, so the clause must survive. Losing it would turn a
// declared cascade into the database's silent default.
func TestSQLiteRebuildKeepsTheDeclaredOnDeleteClause(t *testing.T) {
	db := onDeleteDB(t)
	desired := onDeleteSnapshot("d", onDeleteCustomers(), onDeleteTable("cascade"))
	applyOnDelete(t, db, desired)

	// The rebuild trigger: the declared type of customer_name is tightened.
	tightened := onDeleteCustomers()
	tightened.Columns[1].PhysicalType = "VARCHAR(30)"
	next := onDeleteSnapshot("d", tightened, onDeleteTable("cascade"))

	actual := introspectOnDelete(t, db)
	diff, err := schemadiff.Compare(next, actual)
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.RenderWithDesired(environment.ProviderSQLite, diff, &next)
	if err != nil {
		t.Fatalf("rendering the rebuild failed: %v", err)
	}
	joined := strings.Join(statements, "\n")
	if !strings.Contains(joined, "_tei_new") {
		t.Fatalf("the statements are not a rebuild: %v", statements)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}

	after := introspectOnDelete(t, db)
	got := observedOnDelete(t, after, "orders")
	if got != "cascade" {
		t.Fatalf("the rebuild lost the declared policy: observed %q, want cascade", got)
	}

	converged, err := schemadiff.Compare(next, after)
	if err != nil {
		t.Fatal(err)
	}
	if len(converged.Changes) > 0 {
		t.Fatalf("the rebuilt schema differs from the desired schema: %#v", converged.Changes)
	}
}
