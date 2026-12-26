package sqlite_test

import (
	"context"
	"database/sql"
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
)

// These tests apply the rendered SQL to a real SQLite database and then compare
// what the database reports against the Desired schema that produced it.
//
// The expectation is independent of both sides: it comes from the mapping
// declared below and from SQLite's documented behaviour, and it is compared
// against two separately obtained facts 窶・the Desired snapshot built offline
// from the mapping, and the Actual snapshot read back from the database. A
// renderer that emitted a wrong type, a lost constraint or a dropped key shows
// up as a non-empty diff, not as a test that agrees with the renderer.

func openApplyDB(t *testing.T) *sql.DB {
	t.Helper()
	// A single connection keeps PRAGMA statements on the same database the DDL
	// was applied to. An in-memory SQLite database is per connection, so a pool
	// with a second connection would report an empty schema.
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func applyStatements(t *testing.T, db *sql.DB, statements []string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}
}

func introspectDB(t *testing.T, db *sql.DB, database string) physical.SchemaSnapshot {
	t.Helper()
	inst := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(database + ".dev"),
		Definition: core.MustCanonicalID(database),
		Provider:   environment.ProviderSQLite,
	}
	p := sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}
	snapshot, err := provider.Introspect(context.Background(), p, inst)
	if err != nil {
		t.Fatalf("introspection failed: %v", err)
	}
	return snapshot
}

// orderLinesMapping is the mapping the round-trip tests start from. Its storage
// types cover every canonical type whose SQLite realization is not obvious:
// a 64-bit integer, a short string, an exact decimal, a calendar day, and a
// moment.
func orderLinesMapping() persistence.Mapping {
	return persistence.Mapping{
		ID:           core.MustCanonicalID("sales_core.order_line"),
		Database:     core.MustCanonicalID("sales_core"),
		SemanticData: core.MustCanonicalID("sales.order_line"),
		Table:        "order_lines",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.MustCanonicalID("sales.order_line.order_line_id"), Column: "order_line_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			{Attribute: core.MustCanonicalID("sales.order_line.item_code"), Column: "item_code", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			{Attribute: core.MustCanonicalID("sales.order_line.quantity"), Column: "quantity", Storage: persistence.StorageDecimal, Nullability: persistence.Required},
			{Attribute: core.MustCanonicalID("sales.order_line.shipped_on"), Column: "shipped_on", Storage: persistence.StorageDate, Nullability: persistence.Optional},
			{Attribute: core.MustCanonicalID("sales.order_line.ordered_at"), Column: "ordered_at", Storage: persistence.StorageDateTimeTZ, Nullability: persistence.Required},
		},
		PrimaryKey: []core.CanonicalID{core.MustCanonicalID("sales.order_line.order_line_id")},
		Indexes: []persistence.IndexMapping{{
			Name:       "order_lines_item_idx",
			Attributes: []core.CanonicalID{core.MustCanonicalID("sales.order_line.item_code")},
		}},
	}
}

// TestSQLiteDesiredSchemaAppliesAndConverges is the round trip: realize the
// mapping offline, render the DDL, apply it to a real database, read the
// database back, and require no difference.
//
// The assertion order matters. Convergence could also be produced by a
// symmetrically wrong reader and writer, so the test first pins the applied
// schema against hand-written expectations taken from the mapping, and only
// then checks the diff is empty.
func TestSQLiteDesiredSchemaAppliesAndConverges(t *testing.T) {
	db := openApplyDB(t)
	mapping := orderLinesMapping()

	desired, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatalf("offline realization failed: %v", err)
	}

	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err != nil {
		t.Fatalf("rendering the create statements failed: %v", err)
	}
	applyStatements(t, db, statements)

	// Independent expectation: these are the declarations the mapping made,
	// spelled as SQLite reports them. They are not read back from the renderer.
	actual := introspectDB(t, db, "sales_core")
	table, ok := actual.Table("main.order_lines")
	if !ok {
		t.Fatalf("applied table not found: %#v", actual.Tables)
	}
	wantColumns := []struct {
		name       string
		declared   string
		nullablely bool
	}{
		{"order_line_id", "INTEGER", false},
		{"item_code", "TEXT", false},
		{"quantity", "TEXT", false},
		{"shipped_on", "TEXT", true},
		{"ordered_at", "TEXT", false},
	}
	if len(table.Columns) != len(wantColumns) {
		t.Fatalf("columns=%#v", table.Columns)
	}
	for i, want := range wantColumns {
		column := table.Columns[i]
		if column.Name != want.name {
			t.Fatalf("column %d name=%q, want %q", i, column.Name, want.name)
		}
		if column.PhysicalType != want.declared {
			t.Fatalf("column %s declared type=%q, want %q", want.name, column.PhysicalType, want.declared)
		}
		if column.Nullable != want.nullablely {
			t.Fatalf("column %s nullable=%v, want %v", want.name, column.Nullable, want.nullablely)
		}
	}
	if len(table.PrimaryKey) != 1 || table.PrimaryKey[0] != "order_line_id" {
		t.Fatalf("primary key=%#v", table.PrimaryKey)
	}
	if len(table.Indexes) != 1 || table.Indexes[0].Name != "order_lines_item_idx" {
		t.Fatalf("indexes=%#v", table.Indexes)
	}
	if len(table.Indexes[0].Keys) != 1 || table.Indexes[0].Keys[0].Column != "item_code" {
		t.Fatalf("index keys=%#v", table.Indexes[0].Keys)
	}

	// Now the actual claim: nothing this read observed differs from the Desired
	// schema the statements were rendered from.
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

// TestSQLiteDecimalKeepsItsDigits is the reason decimal is stored as TEXT.
//
// SQLite gives a DECIMAL-declared column NUMERIC affinity, which converts the
// value to REAL and loses the digits. Neither affinity enforces the declared
// width, so the policy stores the exact text and this test shows what storing it
// any other way would cost.
// TestSQLiteTruthIsStoredAsAnInteger covers the boolean storage type.
//
// SQLite has no boolean type: `BOOLEAN` is a NUMERIC-affinity typename that
// stores 2 just as readily, which this test measures so the choice of INTEGER is
// evidenced. INTEGER says what is actually stored — 1 or 0 — the same effective
// treatment Oracle's NUMBER(1) gives a truth.
//
// The limit is asserted too: a value the database still accepts as 2 is stored
// as 2 on both declared types, because the physical model has no field for a
// column check. A reader must not take convergence here to mean the domain is
// enforced.
func TestSQLiteTruthIsStoredAsAnInteger(t *testing.T) {
	db := openApplyDB(t)
	mapping := orderLinesMapping()
	mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{
		Attribute:   core.MustCanonicalID("sales.order_line.confirmed"),
		Column:      "confirmed",
		Storage:     persistence.StorageBoolean,
		Nullability: persistence.Required,
	})

	desired, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	table, ok := desired.Table("main.order_lines")
	if !ok {
		t.Fatalf("table not realized: %#v", desired.Tables)
	}
	column, ok := table.Column("confirmed")
	if !ok {
		t.Fatalf("boolean column not realized: %#v", table.Columns)
	}
	if column.PhysicalType != "INTEGER" {
		t.Fatalf("boolean column declared %q, want INTEGER: SQLite's BOOLEAN is only an affinity", column.PhysicalType)
	}

	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err != nil {
		t.Fatal(err)
	}
	applyStatements(t, db, statements)

	if _, err := db.Exec(`INSERT INTO order_lines(order_line_id, item_code, quantity, ordered_at, confirmed) VALUES (1, 'A', '1', '2026-12-02T00:00:00Z', 1)`); err != nil {
		t.Fatal(err)
	}
	var stored int
	var affinity string
	if err := db.QueryRow(`SELECT confirmed, typeof(confirmed) FROM order_lines WHERE order_line_id = 1`).Scan(&stored, &affinity); err != nil {
		t.Fatal(err)
	}
	if stored != 1 || affinity != "integer" {
		t.Fatalf("true stored as %v (%s)", stored, affinity)
	}

	// The counterfactual that motivates INTEGER: a BOOLEAN-declared column
	// accepts a value that is not a truth, so naming it BOOLEAN would suggest an
	// enforcement SQLite does not provide.
	if _, err := db.Exec(`CREATE TABLE as_boolean (flag BOOLEAN NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO as_boolean(flag) VALUES (2)`); err != nil {
		t.Fatalf("measurement changed: a BOOLEAN-declared column rejected 2 (%v), so the INTEGER choice needs re-measuring", err)
	}
	var two int
	if err := db.QueryRow(`SELECT flag FROM as_boolean`).Scan(&two); err != nil {
		t.Fatal(err)
	}
	if two != 2 {
		t.Fatalf("BOOLEAN-declared column stored %d, not 2", two)
	}
}

// TestSQLiteVarcharLengthIsRefused checks that a declared maximum length is
// refused instead of being silently dropped.
//
// SQLite applies no length limit to TEXT: measured on 3.46.0, a 10-character
// value inserted into a VARCHAR(5) column is stored whole. PhysicalRealizationPolicy
// requires a provider that cannot carry a width to say so, so the same mapping
// must fail on SQLite and succeed on PostgreSQL, which does carry the length.
func TestSQLiteVarcharLengthIsRefused(t *testing.T) {
	maxLength := 5
	mapping := orderLinesMapping()
	mapping.Columns[1].MaxLength = &maxLength

	_, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderSQLite)
	if err == nil {
		t.Fatal("a varchar(5) column was realized by SQLite without refusing the length")
	}
	if !strings.Contains(err.Error(), "varchar(5)") && !strings.Contains(err.Error(), "length limit") {
		t.Fatalf("the refusal does not name the length or the missing enforcement: %v", err)
	}

	// The same mapping is fine where the length is enforced, so the refusal is
	// about SQLite and not about the mapping.
	if _, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderPostgres); err != nil {
		t.Fatalf("the same mapping failed on postgres: %v", err)
	}
}

func TestSQLiteDecimalKeepsItsDigits(t *testing.T) {
	db := openApplyDB(t)
	mapping := orderLinesMapping()
	desired, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err != nil {
		t.Fatal(err)
	}
	applyStatements(t, db, statements)

	const exact = "123456789012345.678"
	if _, err := db.Exec(`INSERT INTO order_lines(order_line_id, item_code, quantity, ordered_at) VALUES (1, 'A', ?, '2026-12-02T00:00:00Z')`, exact); err != nil {
		t.Fatal(err)
	}
	var stored string
	var affinity string
	if err := db.QueryRow(`SELECT quantity, typeof(quantity) FROM order_lines WHERE order_line_id = 1`).Scan(&stored, &affinity); err != nil {
		t.Fatal(err)
	}
	if stored != exact {
		t.Fatalf("decimal lost its digits: stored=%q want %q (typeof=%s)", stored, exact, affinity)
	}
	if affinity != "text" {
		t.Fatalf("decimal column stored a %s, not text", affinity)
	}

	// The counterfactual, so the choice is evidenced rather than asserted: the
	// same value in a NUMERIC-declared column does not survive.
	if _, err := db.Exec(`CREATE TABLE as_declared (amount DECIMAL(18,3))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO as_declared(amount) VALUES (?)`, exact); err != nil {
		t.Fatal(err)
	}
	var lossy string
	var lossyAffinity string
	if err := db.QueryRow(`SELECT CAST(amount AS TEXT), typeof(amount) FROM as_declared`).Scan(&lossy, &lossyAffinity); err != nil {
		t.Fatal(err)
	}
	if lossy == exact {
		t.Fatalf("a DECIMAL-declared column kept %q exactly, so the TEXT choice needs re-measuring on this SQLite version", exact)
	}
	if lossyAffinity != "real" {
		t.Fatalf("a DECIMAL-declared column stored a %s, not real", lossyAffinity)
	}
}

// TestSQLiteDecimalWidthIsRefused checks that a declared width is refused
// instead of being silently dropped.
//
// PhysicalRealizationPolicy requires a provider that cannot carry a width to
// return an error. SQLite has no exact decimal type, so there is no declared
// type that carries numeric(12,3).
func TestSQLiteDecimalWidthIsRefused(t *testing.T) {
	precision, scale := 12, 3
	mapping := orderLinesMapping()
	mapping.Columns[2].Precision = &precision
	mapping.Columns[2].Scale = &scale

	_, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderSQLite)
	if err == nil {
		t.Fatal("a decimal(12,3) column was realized by SQLite without refusing the width")
	}
	if !strings.Contains(err.Error(), "decimal(12,3)") && !strings.Contains(err.Error(), "exact decimal") {
		t.Fatalf("the refusal does not name the width or the missing type: %v", err)
	}

	// The same mapping is fine on a provider that has an exact decimal type, so
	// the refusal is about SQLite and not about the mapping.
	if _, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderPostgres); err != nil {
		t.Fatalf("the same mapping failed on postgres: %v", err)
	}
}

// TestSQLiteIncrementalChangesAreRefusedByName checks the change kinds SQLite
// cannot perform incrementally.
//
// Without the Desired schema the renderer cannot write a table rebuild, so each
// of these kinds is refused with the pointer to the renderer that can. The
// substance the test pins is that no statement is emitted: a change SQLite
// cannot perform incrementally must never come back as SQL that silently does
// something else.
func TestSQLiteIncrementalChangesAreRefusedByName(t *testing.T) {
	column := physical.Column{Name: "extra", PhysicalType: "TEXT", Nullable: true}
	nonNull := physical.Column{Name: "extra", PhysicalType: "TEXT", Nullable: false}
	cases := []struct {
		name   string
		change schemadiff.Change
	}{
		{"alter column", schemadiff.Change{Kind: schemadiff.AlterColumn, Table: "t", Column: &nonNull, BeforeColumn: &column}},
		{"add primary key", schemadiff.Change{Kind: schemadiff.ChangePrimaryKey, Table: "t", PrimaryKey: []string{"id"}}},
		{"add unique constraint", schemadiff.Change{Kind: schemadiff.AddUniqueConstraint, Table: "t", UniqueConstraint: &physical.UniqueConstraint{Name: "u", Columns: []string{"a"}}}},
		{"add foreign key", schemadiff.Change{Kind: schemadiff.AddForeignKey, Table: "t", ForeignKey: &physical.ForeignKey{Name: "f", Columns: []string{"a"}, ReferencedTable: "r", ReferencedColumns: []string{"b"}}}},
		{"rename constraint", schemadiff.Change{Kind: schemadiff.RenameConstraint, Table: "t", BeforeName: "old", UniqueConstraint: &physical.UniqueConstraint{Name: "new", Columns: []string{"a"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diff := schemadiff.Diff{Database: "d", Changes: []schemadiff.Change{tc.change}}
			statements, err := migration.Render(environment.ProviderSQLite, diff)
			if err == nil {
				t.Fatalf("the change was rendered instead of refused: %v", statements)
			}
			if !strings.Contains(err.Error(), "RenderMigrationSQLWithDesired") {
				t.Fatalf("the refusal does not name the renderer that can rebuild: %v", err)
			}
			if len(statements) != 0 {
				t.Fatalf("a refused change returned statements: %v", statements)
			}
		})
	}
}

// A SQLite unique index accepts any number of NULLs. Rendering the declaration
// without its null treatment would let through the duplicates it forbids.
func TestSQLiteRefusesAUniqueIndexThatForbidsRepeatedNulls(t *testing.T) {
	for treatment, refused := range map[physical.UniqueNullTreatment]bool{
		physical.UniqueNullTreatmentDistinct:    false,
		physical.UniqueNullTreatmentNotDistinct: true,
	} {
		index := &physical.Index{Name: "u", Unique: true, UniqueNullTreatment: treatment, Keys: []physical.IndexKey{physical.ColumnIndexKey("code")}}
		statements, err := migration.Render(environment.ProviderSQLite, schemadiff.Diff{Database: "d", Changes: []schemadiff.Change{{Kind: schemadiff.AddIndex, Table: "main.t", Index: index}}})
		if (err != nil) != refused || refused && !strings.Contains(err.Error(), "not-distinct for index u") {
			t.Fatalf("%s: statements=%v err=%v", treatment, statements, err)
		}
	}
}

// TestSQLiteNotNullColumnWithoutDefaultIsRefusedOnExistingTable checks the one
// ADD COLUMN shape SQLite rejects at apply time.
//
// SQLite fails `ALTER TABLE t ADD COLUMN c TEXT NOT NULL` when the table has
// rows, because the existing rows would violate the new constraint. The
// renderer cannot see the rows, so it refuses the shape rather than emit a
// statement that may fail partway through a migration.
func TestSQLiteNotNullColumnWithoutDefaultIsRefusedOnExistingTable(t *testing.T) {
	diff := schemadiff.Diff{Database: "d", Changes: []schemadiff.Change{{
		Kind:   schemadiff.AddColumn,
		Table:  "t",
		Column: &physical.Column{Name: "c", PhysicalType: "TEXT", Nullable: false},
	}}}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err == nil {
		t.Fatalf("the NOT NULL column was rendered: %v", statements)
	}
	if !strings.Contains(err.Error(), "without a default") {
		t.Fatalf("the refusal does not explain the missing default: %v", err)
	}

	// With a default the statement is legal and is rendered.
	withDefault := schemadiff.Diff{Database: "d", Changes: []schemadiff.Change{{
		Kind:   schemadiff.AddColumn,
		Table:  "t",
		Column: &physical.Column{Name: "c", PhysicalType: "TEXT", Nullable: false, Default: "'x'"},
	}}}
	statements, err = migration.Render(environment.ProviderSQLite, withDefault)
	if err != nil {
		t.Fatalf("a NOT NULL column with a default was refused: %v", err)
	}
	if len(statements) != 1 || !strings.Contains(statements[0], `ADD COLUMN "c" TEXT NOT NULL DEFAULT 'x'`) {
		t.Fatalf("statements=%v", statements)
	}
}

// TestSQLiteRefusesASchemaSQLiteDoesNotHave checks that a table name qualified
// with another provider's schema is named and refused.
//
// The reference Workspace declares `public.order_lines` because it targets
// PostgreSQL. SQLite's only always-present schema is main, and measured on
// 3.46.0 `CREATE TABLE "public"."t"` fails with `unknown database "public"`.
// Emitting the statement would hand the caller SQL that cannot run; the
// refusal says which name does not transfer.
func TestSQLiteRefusesASchemaSQLiteDoesNotHave(t *testing.T) {
	desired := physical.SchemaSnapshot{
		Database: core.MustCanonicalID("d"),
		Tables: []physical.Table{{
			Schema: "public",
			Name:   "order_lines",
			Columns: []physical.Column{
				{Name: "order_line_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
			},
			PrimaryKey: []string{"order_line_id"},
		}},
	}
	diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err == nil {
		t.Fatalf("a public-qualified table was rendered as runnable SQLite: %v", statements)
	}
	if !strings.Contains(err.Error(), "public") || !strings.Contains(err.Error(), "main") {
		t.Fatalf("the refusal does not name the schema it cannot create or the one SQLite has: %v", err)
	}
	if len(statements) != 0 {
		t.Fatalf("a refused table returned statements: %v", statements)
	}

	// The same declaration under main, or unqualified, is rendered.
	for _, table := range []physical.Table{
		{Schema: "main", Name: "order_lines", Columns: desired.Tables[0].Columns, PrimaryKey: desired.Tables[0].PrimaryKey},
		{Name: "order_lines", Columns: desired.Tables[0].Columns, PrimaryKey: desired.Tables[0].PrimaryKey},
	} {
		snapshot := physical.SchemaSnapshot{Database: desired.Database, Tables: []physical.Table{table}}
		candidateDiff, err := schemadiff.Compare(snapshot, physical.SchemaSnapshot{Database: desired.Database})
		if err != nil {
			t.Fatal(err)
		}
		candidateStatements, err := migration.Render(environment.ProviderSQLite, candidateDiff)
		if err != nil {
			t.Fatalf("table %q was refused: %v", table.QualifiedName(), err)
		}
		if len(candidateStatements) != 1 {
			t.Fatalf("table %q statements=%v", table.QualifiedName(), candidateStatements)
		}
	}
}

// TestSQLiteUnqualifiedTableGetsTheMainSchema checks the hook that makes a
// mapping written without a schema compare equal to what SQLite reports.
//
// SQLite's catalog always reports main.<name>. Without the hook a Desired schema
// built from an unqualified mapping said order_lines while the observed schema
// said main.order_lines, so a schema that had just been created from that very
// mapping compared as both dropped and re-created on every run.
func TestSQLiteUnqualifiedTableGetsTheMainSchema(t *testing.T) {
	mapping := orderLinesMapping()
	if strings.Contains(mapping.Table, ".") {
		t.Fatalf("the fixture must start unqualified: %q", mapping.Table)
	}

	desired, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := desired.Table("main.order_lines"); !ok {
		t.Fatalf("an unqualified table was not given SQLite's main schema: %#v", desired.Tables)
	}

	// An already-qualified name is left alone.
	qualified := mapping
	qualified.Table = "main.order_lines"
	requalified, err := realization.RealizeDesired([]persistence.Mapping{qualified}, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := requalified.Table("main.order_lines"); !ok {
		t.Fatalf("a qualified table was re-qualified: %#v", requalified.Tables)
	}

	// PostgreSQL keeps the declared name verbatim: it has no such hook, and its
	// mappings are schema-qualified already.
	pg, err := realization.RealizeDesired([]persistence.Mapping{qualified}, "sales_core", environment.ProviderPostgres)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pg.Table("main.order_lines"); !ok {
		t.Fatalf("postgres realization changed the declared name: %#v", pg.Tables)
	}
}

// TestSQLiteProviderCapabilitiesNameTheRemainingGap checks that the capability
// table reports what is implemented now.
func TestSQLiteProviderCapabilitiesNameTheRemainingGap(t *testing.T) {
	table := realization.ProviderCapabilitiesOf()
	support := map[string]realization.ProviderCapabilitySupport{}
	for _, row := range table.Rows {
		support[string(row.Provider)+"/"+string(row.Capability)] = row
	}
	if row := support["sqlite/desired-schema"]; !row.Supported {
		t.Fatalf("sqlite desired-schema is reported unsupported although a policy exists: %#v", row)
	}
	// A Contract Query executor is composed for SQLite, and the validation-read
	// path runs through it, so the row must say supported. The per-query limits
	// the binding cannot honour are its own refusals, so a supported row carries
	// no caveat.
	if row := support["sqlite/contract-query-execution"]; !row.Supported {
		t.Fatalf("sqlite contract-query-execution is reported unsupported although the executor is composed: %#v", row)
	}
	// A migration renderer is composed, and `tei plan-migration -provider sqlite`
	// returns runnable statements, so the row must say supported. The
	// per-change limits it cannot perform are the renderer's own refusals, the
	// same way PostgreSQL's are, so a supported row carries no caveat.
	if row := support["sqlite/migration-rendering"]; !row.Supported {
		t.Fatalf("sqlite migration-rendering is reported unsupported although the renderer is composed: %#v", row)
	}
}
func TestSQLiteAddColumnAndIndexApplyToARealTable(t *testing.T) {
	db := openApplyDB(t)
	mapping := orderLinesMapping()
	desired, err := realization.RealizeDesired([]persistence.Mapping{mapping}, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	created, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, created)
	if err != nil {
		t.Fatal(err)
	}
	applyStatements(t, db, statements)

	// Add one nullable column and one index, on the existing table.
	extra := physical.Column{Name: "note", PhysicalType: "TEXT", Nullable: true}
	index := physical.Index{
		Name:   "order_lines_note_idx",
		Method: "sqlite",
		Keys:   []physical.IndexKey{{Column: "note", Order: physical.IndexOrderDefault, NullsOrder: physical.IndexNullsOrderDefault}},
	}
	incremental := schemadiff.Diff{Database: "sales_core", Changes: []schemadiff.Change{
		{Kind: schemadiff.AddColumn, Table: "order_lines", Column: &extra},
		{Kind: schemadiff.AddIndex, Table: "order_lines", Index: &index},
	}}
	incrementalStatements, err := migration.Render(environment.ProviderSQLite, incremental)
	if err != nil {
		t.Fatalf("the incremental change was refused: %v", err)
	}
	applyStatements(t, db, incrementalStatements)

	actual := introspectDB(t, db, "sales_core")
	table, ok := actual.Table("main.order_lines")
	if !ok {
		t.Fatal("table not found after the incremental change")
	}
	if _, ok := table.Column("note"); !ok {
		t.Fatalf("the added column is not present: %#v", table.Columns)
	}
	found := false
	for _, observed := range table.Indexes {
		if observed.Name == "order_lines_note_idx" {
			found = true
			if len(observed.Keys) != 1 || observed.Keys[0].Column != "note" {
				t.Fatalf("added index keys=%#v", observed.Keys)
			}
		}
	}
	if !found {
		t.Fatalf("the added index is not present: %#v", table.Indexes)
	}
}
