package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/workspace"
)

const referenceFixture = "../../testdata/reuse-falsification/delivery-candidate/a"

func referenceFixtureCopy(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "a")
	if err := copyTree(referenceFixture, dst); err != nil {
		t.Fatalf("cannot copy the fixture: %v", err)
	}
	return dst
}

func loadReferenceFixture(t *testing.T, root string) workspace.Result {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("cannot load the fixture: %v", err)
	}
	return loaded
}

// Everything that needs no database is refused before the connection is
// opened: the unset DSN would otherwise be the first error.
func TestViewReferenceRefusesBeforeConnecting(t *testing.T) {
	t.Setenv("TEI_VIEW_PG_DSN", "")
	app, pattern, env := core.CanonicalID("sale_entry"), core.CanonicalID("sale_entry.customer_reference"), core.CanonicalID("development")
	loaded := loadReferenceFixture(t, referenceFixture)
	if _, err := readReferenceRows(loaded.World, app, pattern, env, map[string]string{}); !errors.Is(err, errViewEnvironmentInput) || !strings.Contains(err.Error(), "sale.order.customer_id") {
		t.Fatalf("a missing key input must be refused naming the key attribute: %v", err)
	}
	if _, err := readReferenceRows(loaded.World, app, pattern, env, map[string]string{"sale.order.customer_id": "C-1", "sale.customer.name": "Hanako"}); !errors.Is(err, errViewEnvironmentInput) {
		t.Fatalf("an -input that is not a key attribute must be refused, not used as a substitute key: %v", err)
	}
	// A relation with no key is not completed from the target's primary key.
	root := referenceFixtureCopy(t)
	order := filepath.Join(root, "semantic", "sale", "order.tei")
	text, err := os.ReadFile(order)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(text), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "key ") {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(order, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	keyless := loadReferenceFixture(t, root)
	_, err = readReferenceRows(keyless.World, app, pattern, env, map[string]string{"sale.order.customer_id": "C-1"})
	if err == nil || !strings.Contains(err.Error(), "declares no key") || strings.Contains(err.Error(), "TEI_VIEW_PG_DSN") {
		t.Fatalf("a keyless relation must be refused before connecting, with the reason: %v", err)
	}
}

// The key must be covered by declared uniqueness, and the read is one row:
// both are refused before connecting, and keyless or not, loading still works.
func TestViewReferenceRequiresDeclaredUniquenessAndOneRow(t *testing.T) {
	t.Setenv("TEI_VIEW_PG_DSN", "")
	app, pattern, env := core.CanonicalID("sale_entry"), core.CanonicalID("sale_entry.customer_reference"), core.CanonicalID("development")
	inputs := map[string]string{"sale.order.customer_id": "C-1"}
	const id, name = core.CanonicalID("sale.customer.customer_id"), core.CanonicalID("sale.customer.name")
	for label, testCase := range map[string]struct {
		change func(*persistence.Mapping)
		want   string
	}{
		"undeclared alternate key": {func(m *persistence.Mapping) { m.PrimaryKey = []core.CanonicalID{name} }, "not declared unique"},
		"part of a composite key":  {func(m *persistence.Mapping) { m.PrimaryKey = []core.CanonicalID{id, name} }, "not declared unique"},
		"unique constraint": {func(m *persistence.Mapping) {
			m.PrimaryKey = []core.CanonicalID{name}
			m.UniqueConstraints = []persistence.UniqueConstraintMapping{{Attributes: []core.CanonicalID{id}}}
		}, "TEI_VIEW_PG_DSN"},
		"unique index": {func(m *persistence.Mapping) {
			m.PrimaryKey = nil
			m.Indexes = []persistence.IndexMapping{{Unique: true, Attributes: []core.CanonicalID{id}}}
		}, "TEI_VIEW_PG_DSN"},
	} {
		loaded := loadReferenceFixture(t, referenceFixture)
		for i := range loaded.World.Persistence {
			if loaded.World.Persistence[i].SemanticData == "sale.customer" {
				testCase.change(&loaded.World.Persistence[i])
			}
		}
		if _, err := readReferenceRows(loaded.World, app, pattern, env, inputs); err == nil || !strings.Contains(err.Error(), testCase.want) {
			t.Errorf("%s: want %q, got %v", label, testCase.want, err)
		}
	}

	// With a second mapping the read cannot tell which table the Query answers.
	twice := loadReferenceFixture(t, referenceFixture)
	for _, mapping := range twice.World.Persistence {
		if mapping.SemanticData == "sale.customer" {
			mapping.ID += "_archive"
			twice.World.Persistence = append(twice.World.Persistence, mapping)
		}
	}
	if _, err := readReferenceRows(twice.World, app, pattern, env, inputs); err == nil || !strings.Contains(err.Error(), "exactly one persistence mapping") {
		t.Errorf("a second persistence mapping must be refused with its own reason: %v", err)
	}

	root := referenceFixtureCopy(t)
	contract := filepath.Join(root, "databases", "sale_core", "contracts", "customer.tei")
	text, err := os.ReadFile(contract)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(text), "result sale.customer one", "result sale.customer many", 1)
	if changed == string(text) {
		t.Fatal("the fixture contract has no result line to change")
	}
	if err := os.WriteFile(contract, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readReferenceRows(loadReferenceFixture(t, root).World, app, pattern, env, inputs); err == nil || !strings.Contains(err.Error(), "result many") {
		t.Errorf("a many result must be refused before connecting: %v", err)
	}

	var out bytes.Buffer
	code, err := runViewCommand([]string{"-workspace", referenceFixture, "-application", string(app), "-pattern", string(pattern), "-environment", string(env), "-input", "sale.order.customer_id=C-1", "-format", "html"}, &out)
	if code != 2 {
		t.Errorf("html must be refused with exit 2: code=%d err=%v out=%s", code, err, out.String())
	}
}

func TestSameReferenceKey(t *testing.T) {
	noon := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		storage   persistence.StorageType
		physical  string
		want, got any
		same      bool
	}{
		{persistence.StorageVarchar, "", "C-1", "C-1", true},
		{persistence.StorageVarchar, "BPCHAR", "C-1", "C-1    ", true},  // char(7)
		{persistence.StorageVarchar, "BPCHAR", "C-1", " C-1   ", false}, // a leading blank is part of the key
		{persistence.StorageVarchar, "VARCHAR", "C-1", "C-1 ", false},   // another key
		{persistence.StorageVarchar, "UUID", "A0EEBC99-9C0B-4EF8-BB6D-6BB9BD380A11", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", true},
		{persistence.StorageVarchar, "UUID", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a12", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", false},
		{persistence.StorageVarchar, "", "C-1", "C-2", false},
		{persistence.StorageVarchar, "", "7", "007", false},
		{persistence.StorageVarchar, "", "c-1", "C-1", false},
		{persistence.StorageVarchar, "", "C-1", nil, false},
		{persistence.StorageInt64, "", int64(7), int64(7), true},
		{persistence.StorageInt64, "", int64(7), int64(8), false},
		{persistence.StorageDecimal, "", "1.5", "1.50", true},
		{persistence.StorageDecimal, "", "1.5", "1.51", false},
		{persistence.StorageDateTimeTZ, "", "2026-01-02T21:00:00+09:00", noon, true},
		{persistence.StorageDateTimeTZ, "", "2026-01-02T21:00:00Z", noon, false},
		{persistence.StorageBoolean, "", true, false, false},
	} {
		if got := sameReferenceKey(c.storage, c.physical, c.want, c.got); got != c.same {
			t.Errorf("%s: %#v against %#v = %v, want %v", c.storage, c.want, c.got, got, c.same)
		}
	}
}

// The declared result cardinality decides the read on a real PostgreSQL: one
// row by key, a violation (none, or more than the contract allows) is an error
// and never the first row, and the table is unchanged by the read.
func TestViewReferenceHonoursResultCardinalityOnRealPostgreSQL(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the reference view real PostgreSQL read was not run")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	ctx := context.Background()
	const databaseName = "tei_reference_read_e2e"
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	var actualName string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}
	const table = "public.customers"
	for _, statement := range []string{
		"DROP TABLE IF EXISTS " + table,
		"CREATE TABLE " + table + " (customer_id varchar PRIMARY KEY, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar)",
		"INSERT INTO " + table + " (customer_id, name, postal_code) VALUES ('C-1','Hanako','100-0001'), ('C-2','Hanako','200-0002')",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the fixture table: %v", err)
		}
	}
	defer func() { _, _ = db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table) }()
	digest := func() string {
		var out string
		if err := db.QueryRowContext(ctx, "SELECT count(*) || ':' || coalesce(md5(string_agg(t::text, '|' ORDER BY t::text)), '') FROM "+table+" t").Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	loaded := loadReferenceFixture(t, referenceFixture)
	app, pattern, env := core.CanonicalID("sale_entry"), core.CanonicalID("sale_entry.customer_reference"), core.CanonicalID("development")
	read := func(key string) (referenceRead, error) {
		return readReferenceRows(loaded.World, app, pattern, env, map[string]string{"sale.order.customer_id": key})
	}
	before := digest()
	for key, postal := range map[string]string{"C-1": "100-0001", "C-2": "200-0002"} {
		got, err := read(key)
		if err != nil || got.RowCount != 1 || got.Rows[0]["sale.customer.postal_code"] != postal || got.KeyBasis != "primary-key" {
			t.Fatalf("key %s must resolve exactly its own row: %+v err=%v", key, got, err)
		}
	}
	for _, key := range []string{"C-9", "Hanako", "100-0001"} {
		if got, err := read(key); err == nil || !strings.Contains(err.Error(), "0件") {
			t.Fatalf("key %q must violate the one contract, not return another row or an empty answer: %+v err=%v", key, got, err)
		}
	}
	if digest() != before {
		t.Fatal("the read changed the table")
	}
	t.Run("lookup outputs", func(t *testing.T) { checkLookupProposalOnRealPostgreSQL(t, db, digest) })
	t.Run("browse selection", func(t *testing.T) { checkBrowseSelectionOnRealPostgreSQL(t, db, digest) })
	t.Run("entry confirm", func(t *testing.T) { checkEntryConfirmOnRealPostgreSQL(t, db, dsn, digest) })
	// A table that no longer honours the declared primary key returns two rows
	// for one key: the contract is violated, the first row is not adopted.
	for _, statement := range []string{
		"DROP TABLE " + table,
		"CREATE TABLE " + table + " (customer_id varchar, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar)",
		"INSERT INTO " + table + " (customer_id, name, postal_code) VALUES ('C-1','First','100-0001'), ('C-1','Second','999-9999')",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	before = digest()
	if got, err := read("C-1"); err == nil || !strings.Contains(err.Error(), "2件") {
		t.Fatalf("two rows for one key must violate the one contract: %+v err=%v", got, err)
	}
	if digest() != before {
		t.Fatal("the read changed the table")
	}

	// SQL that does not select by the key answers with one row of another key.
	root := referenceFixtureCopy(t)
	realization := filepath.Join(root, "databases", "sale_core", "query-realizations", "customer-find-by-key.sql")
	text, err := os.ReadFile(realization)
	if err != nil {
		t.Fatal(err)
	}
	where := strings.Index(strings.ToUpper(string(text)), "WHERE")
	if where < 0 {
		t.Fatal("the fixture SQL has no WHERE to change")
	}
	unfiltered := string(text)[:where] + "WHERE CAST(:customer_id AS text) IS NOT NULL ORDER BY 1 LIMIT 1\n"
	if err := os.WriteFile(realization, []byte(unfiltered), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded = loadReferenceFixture(t, root)
	if got, err := read("C-9"); err == nil || !strings.Contains(err.Error(), "not the selected key") {
		t.Fatalf("a row of another key must not be returned: %+v err=%v", got, err)
	}
	// Nor may a Query leave the required key out of its declared result: the
	// same row of another key would then come back without saying so.
	mapping := strings.TrimSuffix(realization, ".sql") + ".tei"
	declared, err := os.ReadFile(mapping)
	if err != nil {
		t.Fatal(err)
	}
	const keyColumn = "column customer_id -> sale.customer.customer_id"
	if strings.Count(string(declared), keyColumn) != 1 {
		t.Fatalf("the fixture does not return the key once:\n%s", declared)
	}
	if err := os.WriteFile(mapping, []byte(strings.Replace(string(declared), keyColumn, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(realization, []byte(strings.Replace(unfiltered, "customer_id, ", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := readReferenceRows(loadReferenceFixture(t, root).World, app, pattern, env, map[string]string{"sale.order.customer_id": "C-9"}); err == nil || !strings.Contains(err.Error(), "required key attribute sale.customer.customer_id") {
		t.Fatalf("a row without its required key must not be returned: %+v err=%v", got, err)
	}
	// Whether a trailing blank belongs to the key depends on the column's own
	// type, which the declared storage (varchar for all three) does not say.
	for _, c := range []struct{ column, stored, input, want string }{
		{"varchar", "C-7 ", "C-7", "not the selected key"},
		{"varchar", "C-7 ", "C-7 ", ""},
		{"char(8)", "C-7", "C-7", ""},
		{"uuid", "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", "A0EEBC99-9C0B-4EF8-BB6D-6BB9BD380A11", ""},
	} {
		for _, statement := range []string{
			"DROP TABLE " + table,
			"CREATE TABLE " + table + " (customer_id " + c.column + " PRIMARY KEY, name varchar NOT NULL, postal_code varchar, phone varchar, address_line1 varchar, address_line2 varchar)",
			"INSERT INTO " + table + " (customer_id, name) VALUES ('" + c.stored + "', 'Hanako')",
		} {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				t.Fatal(err)
			}
		}
		got, err := read(c.input)
		if c.want == "" && (err != nil || got.RowCount != 1 || !got.Keys[0].MatchedInRow) || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s holding %q read by %q: want %q, got %+v err=%v", c.column, c.stored, c.input, c.want, got, err)
		}
	}
	// A database error is reported without its own text.
	if _, err := db.ExecContext(ctx, "DROP TABLE "+table); err != nil {
		t.Fatal(err)
	}
	if _, err := read("C-1"); err == nil || strings.Contains(err.Error(), "SQLSTATE") || strings.Contains(err.Error(), "customers") {
		t.Fatalf("a database error must be refused without the database's text: %v", err)
	}
}
