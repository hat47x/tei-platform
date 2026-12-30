package sqlite_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"
)

// These tests pin what SQLite actually does, not what the reader used to
// assume. Each expectation was measured on SQLite 3.46.0 through this package's
// own catalog reader, and the DDL that produces each shape is written out here
// so the expectation and the input cannot drift together.

func introspectSQLite(t *testing.T, db *sql.DB) physical.SchemaSnapshot {
	t.Helper()
	inst := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("probe.dev"),
		Definition: core.MustCanonicalID("probe"),
		Provider:   environment.ProviderSQLite,
	}
	p := sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}
	snapshot, err := provider.Introspect(context.Background(), p, inst)
	if err != nil {
		t.Fatalf("introspection failed: %v", err)
	}
	return snapshot
}

// TestSQLiteProviderSeparatesDeclaredUniqueConstraintsFromIndexes checks the
// origin distinction the reader used to collapse.
//
// PRAGMA index_list reports origin "u" for a UNIQUE constraint written inside
// CREATE TABLE and origin "c" for a CREATE UNIQUE INDEX. The physical model has
// separate UniqueConstraint and Index types for exactly that difference, so
// counting an origin "c" index as a constraint duplicates one object into two
// kinds and no Desired schema can converge.
func TestSQLiteProviderSeparatesDeclaredUniqueConstraintsFromIndexes(t *testing.T) {
	db := openTestSQLite(t)
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE codes (
			id INTEGER NOT NULL,
			code TEXT NOT NULL,
			alias TEXT NOT NULL,
			PRIMARY KEY (id),
			CONSTRAINT codes_code_uq UNIQUE (code)
		);
		CREATE UNIQUE INDEX codes_alias_idx ON codes(alias);
		CREATE INDEX codes_alias_plain_idx ON codes(alias);
	`); err != nil {
		t.Fatal(err)
	}

	codes, ok := introspectSQLite(t, db).Table("main.codes")
	if !ok {
		t.Fatal("main.codes not resolved")
	}

	// Exactly the declared constraint, and not the CREATE UNIQUE INDEX.
	if len(codes.UniqueConstraints) != 1 {
		t.Fatalf("unique constraints=%#v, want only the constraint declared in CREATE TABLE", codes.UniqueConstraints)
	}
	if got := codes.UniqueConstraints[0].Columns; len(got) != 1 || got[0] != "code" {
		t.Fatalf("unique constraint columns=%v", got)
	}

	// Both CREATE INDEX statements are indexes. The primary key's implicit
	// index must not appear either: the primary key is its own physical fact.
	if len(codes.Indexes) != 2 {
		t.Fatalf("indexes=%#v, want the two CREATE INDEX statements and not the primary key", codes.Indexes)
	}
	byName := map[string]physical.Index{}
	for _, index := range codes.Indexes {
		byName[index.Name] = index
	}
	for _, name := range []string{"codes_alias_idx", "codes_alias_plain_idx"} {
		if _, ok := byName[name]; !ok {
			t.Fatalf("index %q is missing from %#v", name, codes.Indexes)
		}
	}
	if !byName["codes_alias_idx"].Unique {
		t.Fatalf("unique index lost its uniqueness: %#v", byName["codes_alias_idx"])
	}
	if byName["codes_alias_plain_idx"].Unique {
		t.Fatalf("plain index gained uniqueness: %#v", byName["codes_alias_plain_idx"])
	}
}

// TestSQLiteProviderKeepsIndexKeyDirectionAndCollation checks the two facts the
// old reader dropped by using PRAGMA index_info instead of index_xinfo.
//
// Taking the key direction from index_info always reads ASC, so an index the
// mapping declared as descending was observed ascending and the diff produced a
// drop-and-recreate on every run. The collation was lost the same way.
func TestSQLiteProviderKeepsIndexKeyDirectionAndCollation(t *testing.T) {
	db := openTestSQLite(t)
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE events (
			id INTEGER NOT NULL,
			at TEXT NOT NULL,
			seq INTEGER NOT NULL,
			PRIMARY KEY (id)
		);
		CREATE INDEX events_at_desc ON events(at DESC, seq ASC);
		CREATE INDEX events_at_nocase ON events(at COLLATE NOCASE);
	`); err != nil {
		t.Fatal(err)
	}

	events, ok := introspectSQLite(t, db).Table("main.events")
	if !ok {
		t.Fatal("main.events not resolved")
	}
	byName := map[string]physical.Index{}
	for _, index := range events.Indexes {
		byName[index.Name] = index
	}

	desc, ok := byName["events_at_desc"]
	if !ok {
		t.Fatalf("events_at_desc missing from %#v", events.Indexes)
	}
	if len(desc.Keys) != 2 {
		t.Fatalf("descending index keys=%#v", desc.Keys)
	}
	if desc.Keys[0].Column != "at" || desc.Keys[0].Order != physical.IndexOrderDesc {
		t.Fatalf("first key of the descending index=%#v, want at/desc", desc.Keys[0])
	}
	// An ascending key is the default, so it is not physical information and
	// is not reported as "asc".
	if desc.Keys[1].Column != "seq" || desc.Keys[1].Order != physical.IndexOrderDefault {
		t.Fatalf("second key of the descending index=%#v, want seq/default", desc.Keys[1])
	}

	nocase, ok := byName["events_at_nocase"]
	if !ok {
		t.Fatalf("events_at_nocase missing from %#v", events.Indexes)
	}
	if len(nocase.Keys) != 1 || nocase.Keys[0].Collation != "NOCASE" {
		t.Fatalf("collation lost: %#v", nocase.Keys)
	}
}

// TestSQLiteProviderReportsRowidAliasAndWithoutRowidAsNotNull pins the two
// places where PRAGMA's notnull flag does not mean "may hold NULL".
//
// `x INTEGER PRIMARY KEY` reports notnull=0 but can never store NULL: inserting
// NULL stores the next rowid instead. A WITHOUT ROWID primary key reports
// notnull=0 and does reject NULL. Reading the flag at face value called both
// columns nullable, so a Desired schema that declared them required would
// report a difference forever.
//
// The discriminator is not the declared type spelling alone. The table below is
// what was measured on 3.46.0 by inserting NULL and reading typeof(): the cases
// that accept a real NULL are exactly those where SQLite had to build a
// primary-key index, which the catalog shows as PRAGMA index_list origin "pk".
func TestSQLiteProviderReportsRowidAliasAndWithoutRowidAsNotNull(t *testing.T) {
	db := openTestSQLite(t)
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE rowid_alias (id INTEGER PRIMARY KEY, note TEXT);
		CREATE TABLE int_not_alias (id INT PRIMARY KEY, note TEXT);
		CREATE TABLE table_constraint_integer (id INTEGER, note TEXT, PRIMARY KEY (id));
		CREATE TABLE table_constraint_int (id INT, note TEXT, PRIMARY KEY (id));
		CREATE TABLE without_rowid (key TEXT PRIMARY KEY, note TEXT) WITHOUT ROWID;
		CREATE TABLE nullable (first TEXT, note TEXT);
	`); err != nil {
		t.Fatal(err)
	}

	snapshot := introspectSQLite(t, db)
	cases := []struct {
		table    string
		column   string
		nullable bool
		why      string
	}{
		{"main.rowid_alias", "id", false, "an INTEGER PRIMARY KEY aliases the rowid, which is never NULL"},
		{"main.int_not_alias", "id", true, "INT is not INTEGER, so the column is not a rowid alias and SQLite stores a real NULL"},
		{"main.table_constraint_integer", "id", false, "an INTEGER primary key declared as a table constraint still aliases the rowid, so it is never NULL"},
		{"main.table_constraint_int", "id", true, "an INT primary key declared as a table constraint is not a rowid alias and accepts NULL"},
		{"main.without_rowid", "key", false, "a WITHOUT ROWID primary key really is enforced as NOT NULL"},
		{"main.nullable", "first", true, "ordinal 0 with no NOT NULL and no default is nullable"},
		{"main.nullable", "note", true, "no NOT NULL is nullable"},
	}
	for _, tc := range cases {
		table, ok := snapshot.Table(tc.table)
		if !ok {
			t.Fatalf("%s not resolved", tc.table)
		}
		column, ok := table.Column(tc.column)
		if !ok {
			t.Fatalf("%s.%s not resolved", tc.table, tc.column)
		}
		if column.Nullable != tc.nullable {
			t.Fatalf("%s.%s nullable=%v, want %v: %s", tc.table, tc.column, column.Nullable, tc.nullable, tc.why)
		}
	}
}

// PRAGMA table_info leaves out generated columns, so a plan added a column the
// table already had.
func TestSQLiteProviderReadsGeneratedColumns(t *testing.T) {
	db := openTestSQLite(t)
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE o (
		id INTEGER PRIMARY KEY,
		twice INTEGER GENERATED ALWAYS AS (id * 2) STORED,
		thrice INTEGER AS (id * 3) VIRTUAL,
		note TEXT
	)`); err != nil {
		t.Fatal(err)
	}
	table, _ := introspectSQLite(t, db).Table("main.o")
	var got []string
	for _, column := range table.Columns {
		got = append(got, column.Name+" "+column.PhysicalType)
	}
	if want := "id INTEGER, twice INTEGER, thrice INTEGER, note TEXT"; strings.Join(got, ", ") != want {
		t.Fatalf("columns=%q, want %q", got, want)
	}
}

// TestSQLiteProviderReadsTablesWhoseNamesNeedQuoting checks the PRAGMA argument
// form.
//
// PRAGMA table_info(name) takes an identifier, so a table name containing a
// space made every catalog call a syntax error and introspection failed
// outright. A quoted string literal is accepted by every PRAGMA that takes a
// name.
func TestSQLiteProviderReadsTablesWhoseNamesNeedQuoting(t *testing.T) {
	db := openTestSQLite(t)
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE "my table" (id INTEGER NOT NULL, "note column" TEXT, PRIMARY KEY (id));
		CREATE INDEX "my index" ON "my table"("note column");
		CREATE TABLE "it's" (id INTEGER NOT NULL, PRIMARY KEY (id));
	`); err != nil {
		t.Fatal(err)
	}

	snapshot := introspectSQLite(t, db)
	table, ok := snapshot.Table("main.my table")
	if !ok {
		t.Fatal("main.my table not resolved")
	}
	if len(table.Columns) != 2 {
		t.Fatalf("columns=%#v", table.Columns)
	}
	if _, ok := table.Column("note column"); !ok {
		t.Fatalf("quoted column name lost: %#v", table.Columns)
	}
	if len(table.Indexes) != 1 || table.Indexes[0].Name != "my index" {
		t.Fatalf("indexes=%#v", table.Indexes)
	}
	if len(table.Indexes[0].Keys) != 1 || table.Indexes[0].Keys[0].Column != "note column" {
		t.Fatalf("index keys=%#v", table.Indexes[0].Keys)
	}
	if _, ok := snapshot.Table(`main.it's`); !ok {
		t.Fatalf("table name with a quote not resolved: %#v", snapshot.Tables)
	}
}

// TestSQLiteProviderRefusesIndexShapesItCannotDescribe checks that an index the
// physical model cannot represent is named and refused instead of being read as
// an ordinary index.
//
// A partial index covers only the rows its WHERE clause keeps, and an
// expression key has no column nametag. PRAGMA index_xinfo reports both through
// cid=-2 and the partial flag, and neither can be reconstructed from the
// catalog, so reporting a keyless index instead would describe something the
// database does not have.
func TestSQLiteProviderRefusesIndexShapesItCannotDescribe(t *testing.T) {
	for _, tc := range []struct {
		name string
		ddl  string
		want string
	}{
		{
			name: "partial index",
			ddl: `CREATE TABLE p (id INTEGER NOT NULL, status TEXT NOT NULL, PRIMARY KEY (id));
			      CREATE INDEX p_status_partial ON p(status) WHERE status = 'open';`,
			want: "partial index",
		},
		{
			name: "expression key",
			ddl: `CREATE TABLE e (id INTEGER NOT NULL, name TEXT NOT NULL, PRIMARY KEY (id));
			      CREATE INDEX e_lower_name ON e(lower(name));`,
			want: "expression key",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openTestSQLite(t)
			defer db.Close()
			if _, err := db.Exec(tc.ddl); err != nil {
				t.Fatal(err)
			}
			snapshot, err := func() (physical.SchemaSnapshot, error) {
				inst := environment.DatabaseInstance{
					ID:         core.MustCanonicalID("probe.dev"),
					Definition: core.MustCanonicalID("probe"),
					Provider:   environment.ProviderSQLite,
				}
				p := sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}
				return provider.Introspect(context.Background(), p, inst)
			}()
			if err == nil {
				t.Fatalf("an index the model cannot describe was accepted: %#v", snapshot.Tables)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error does not name %q: %v", tc.want, err)
			}
		})
	}
}
