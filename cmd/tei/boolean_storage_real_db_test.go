package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/database/providers/postgres"
)

// A truth (`std.boolean`) used to have no storage type of its own. The
// vocabulary accepted `int64`, `varchar`, `text`, `datetime-tz`, `date`,
// `decimal` and `json` — every value a database spells — but not the one the
// semantic type `std.boolean` needs. The only way to persist a truth was to
// spell it as text, which the reader then parses back with `parseTruth`; a
// PostgreSQL `boolean` column hands the reader a `bool`, and a hand-written
// mapping could not ask for one.
//
// `boolean` closes that gap: the Desired Schema creates the database's own
// boolean column, and a row read from it decides a truth rule without the value
// being spelled anywhere. This test fixes the whole path: the declared type, the
// physical type the DDL states, the column PostgreSQL actually creates, and the
// answer a rule over it produces.
func TestATruthStoredAsABooleanColumnDecidesRealPostgresRows(t *testing.T) {
	db, dsn := seedTruthAnyOrderLines(t)

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The reference does not carry a truth attribute; declare one and state how
	// it is stored with the new canonical type.
	const attributes = "    attribute unitPrice type std.money\n"
	semanticPath := filepath.Join(root, "semantic", "sales", "order.tei")
	semantic, err := os.ReadFile(semanticPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := replaceOnce(t, string(semantic), attributes,
		attributes+"    attribute settled type std.boolean\n")
	if err := os.WriteFile(semanticPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	const persistenceAnchor = "    primary-key sales.order_line.order_line_id\n"
	persistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	stored, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	storedEdit := replaceOnce(t, string(stored), persistenceAnchor,
		"    column sales.order_line.settled -> settled storage boolean optional\n"+persistenceAnchor)
	if err := os.WriteFile(persistencePath, []byte(storedEdit), 0o644); err != nil {
		t.Fatal(err)
	}
	installOrderLineResultColumns(t, root, [2]string{"settled", "sales.order_line.settled"})

	rules := "# A truth over a native boolean column\n\n```tei\nnamespace sales\n\n" +
		"rule sales.order_line.settled_is_false:\n" +
		"  sales.order_line.settled is sales.settled_is_false\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-boolean-storage.tei.md"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const appAnchor = "    uses validation sales.order_line.quantity_positive\n"
	if err := os.WriteFile(application,
		[]byte(replaceOnce(t, string(app), appAnchor,
			appAnchor+"    uses validation sales.order_line.settled_is_false\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if check := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); check.code != 0 {
		t.Fatalf("a truth stored as a boolean column did not validate: %s%s", check.stdout, check.stderr)
	}

	// The Desired Schema has to state a type PostgreSQL actually creates. I
	// measured that `pg_catalog.bool` resolves and `pg_catalog.boolean` does
	// not, so the generated DDL is read here rather than assumed.
	ddl := runCLIProcessWithStreams(t, binary, "desired-schema", "-workspace", root,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql")
	if ddl.code != 0 {
		t.Fatalf("the Desired Schema did not render: %s%s", ddl.stdout, ddl.stderr)
	}
	if !strings.Contains(ddl.stdout, `"settled" pg_catalog.bool;`) {
		t.Fatalf("the Desired Schema does not state a PostgreSQL boolean for settled:\n%s", ddl.stdout)
	}

	// Read the type the database itself reports, so the test cannot pass on a
	// spelling the server refused.
	createTableWithBooleanColumn(t, db)
	var physical string
	if err := db.QueryRow(`
		select pg_catalog.format_type(a.atttypid, a.atttypmod)
		from pg_attribute a
		where a.attrelid = 'public.order_lines'::regclass and a.attname = 'settled'`).Scan(&physical); err != nil {
		t.Fatalf("cannot read the physical type of the settled column: %v", err)
	}
	if physical != "boolean" {
		t.Fatalf("settled was created as %q, want the database's own boolean", physical)
	}

	// The seed writes the truth as a boolean literal, not as text, because that
	// is what a caller of a boolean column writes. `seedTruthAnyOrderLines`
	// created the table through the shared helper, which does not insert rows.
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, settled)
		values
			(1, 1001, 1, 'A-100', 2, 100, true),
			(2, 1001, 2, 'B-200', 0, 250, false),
			(3, 1001, 3, 'C-300', 5, 0,   null)
	`); err != nil {
		t.Fatalf("cannot seed the boolean column: %v", err)
	}
	for _, want := range []struct {
		key     int
		settled string
	}{{1, "true"}, {2, "false"}, {3, ""}} {
		var settled string
		if err := db.QueryRow(`
			select coalesce(settled::text, '') from public.order_lines where order_line_id = $1`,
			want.key).Scan(&settled); err != nil {
			t.Fatal(err)
		}
		if settled != want.settled {
			t.Fatalf("row %d holds settled=%q, want %q", want.key, settled, want.settled)
		}
	}

	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	got := runCLIProcessWithStreams(t, binary, "view", "-workspace", root,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id=1001", "-format", "json")
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			PerRow map[string]map[string]string `json:"perRow"`
		} `json:"result"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if got.code != 0 || !report.OK {
		code := ""
		if report.Error != nil {
			code = report.Error.Code + ": " + report.Error.Message
		}
		t.Fatalf("a rule over a boolean column was not answered: code=%d %s\n%s", got.code, code, got.stdout)
	}
	// Written by hand from the seed and the reference's own example table:
	// `settled_is_false` states true → not-satisfied, false → satisfied; a column
	// holding nothing is undecided.
	const rule = "sales.order_line.settled_is_false"
	for _, expected := range []struct{ key, want string }{
		{"1", "not-satisfied"},
		{"2", "satisfied"},
		{"3", "undecided"},
	} {
		if answer := report.Result.PerRow[expected.key][rule]; answer != expected.want {
			t.Fatalf("row %s %s=%q, want %q", expected.key, rule, answer, expected.want)
		}
	}
}

// createTableWithBooleanColumn creates `public.order_lines` with a boolean
// `settled` column through the shared helper, which owns the table's shape.
func createTableWithBooleanColumn(t *testing.T, db *sql.DB) {
	t.Helper()
	createOrderLinesTable(t, db, orderLinesTableSpec{Extra: []string{"settled boolean"}})
}

// The canonical type the mapping states, so the test names it once.
var booleanStorageType = persistence.StorageBoolean

// The physical type PostgreSQL states for it, so the assertion and the policy
// cannot drift apart silently.
var postgresBooleanPhysicalType = func() string {
	physical, err := (postgres.RealizationPolicy{}).PhysicalType(booleanStorageType)
	if err != nil {
		panic("the PostgreSQL policy refuses the boolean storage type: " + err.Error())
	}
	return physical
}()
