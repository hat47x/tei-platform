//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5's next product change: the typed `absent as` names
// for `text` and `truth` (`empty` and `false`) have to be decided on real
// PostgreSQL rows in the row-scoped form too. The one-record form is pinned by
// TestATextAndTruthAbsentMappingDecidesRealPostgresRows; the row forms
// (`tei.text.every-same-as` and `tei.truth.every-is-true`) state the same names
// and were only covered by synthetic tests.
//
// The operator declarations and the rules are written in one document here,
// beside the Workspace's own declarations; the shipped implementations decide
// them.
//
// The expectations are written from the seed and the operator's meaning, not
// read back from the run:
//
//	order 1001: code_text 'A-100', 'B-200', NULL
//	            a row that holds 'A-100' differs from the empty text, so the
//	            relation is refuted: not-satisfied
//	order 1002: code_text NULL, NULL
//	            both rows hold no text and are read as `empty`, which equals
//	            the empty text the rule compares with: satisfied -- only
//	            because the mapping was read; unread, both rows stay undecided
//	            and the relation answers `undecided`
//	order 1001: settled true, false, true -> one row holds false, refuted
//	order 1002: settled NULL, NULL -> both read as `false`, which is a truth
//	            that does not hold, so the relation is refuted rather than
//	            left undecided
const textTruthRowAbsentDatabase = "tei_destination_order_e2e"

const textTruthRowAbsentDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_code_is_empty:\n" +
	"  takes value: text of each row absent as empty\n" +
	"  takes other: text of each row\n" +
	"  refutes on some rows\n" +
	"\n" +
	"operator sales.every_settled:\n" +
	"  takes value: truth of each row absent as false\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.every_code_is_empty:\n" +
	"  sales.order_line.code_text is sales.every_code_is_empty other: \"\" per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.every_settled:\n" +
	"  sales.order_line.settled is sales.every_settled per sales.order.lines\n" +
	"```\n"

// textTruthRowAbsentFixture seeds a nullable text column and a nullable truth
// column. The values are written here, by hand, so the expected answers below
// are not read back from the database.
func textTruthRowAbsentFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row-scoped text/truth absence mapping not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != textTruthRowAbsentDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", textTruthRowAbsentDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != textTruthRowAbsentDatabase {
		t.Fatalf("expected %q, got %q: %v", textTruthRowAbsentDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3) not null,
		unit_price numeric(12,2) not null,
		shipped_on varchar,
		code_text varchar,
		settled boolean
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up disposable order lines: %v", err)
		}
	})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, code_text, settled)
		values
			(1, 1001, 1, 'A-100', 2, 100, 'A-100', true),
			(2, 1001, 2, 'B-200', 0, 250, 'B-200', false),
			(3, 1001, 3, 'C-300', 5, 0,   NULL,    true),
			(4, 1002, 1, 'A-100', 1, 100, NULL,    NULL),
			(5, 1002, 2, 'B-200', 3, 250, NULL,    NULL)
	`); err != nil {
		t.Fatalf("cannot seed the nullable text and truth columns: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	want := []struct {
		orderLine int
		code      sql.NullString
		settled   sql.NullBool
	}{
		{1, sql.NullString{String: "A-100", Valid: true}, sql.NullBool{Bool: true, Valid: true}},
		{2, sql.NullString{String: "B-200", Valid: true}, sql.NullBool{Bool: false, Valid: true}},
		{3, sql.NullString{}, sql.NullBool{Bool: true, Valid: true}},
		{4, sql.NullString{}, sql.NullBool{}},
		{5, sql.NullString{}, sql.NullBool{}},
	}
	for _, w := range want {
		var code sql.NullString
		var settled sql.NullBool
		if err := db.QueryRow(`select code_text, settled from public.order_lines
			where order_line_id = $1`, w.orderLine).Scan(&code, &settled); err != nil {
			t.Fatal(err)
		}
		if code != w.code || settled != w.settled {
			t.Fatalf("row %d read (%v, %v), want (%v, %v)", w.orderLine, code, settled, w.code, w.settled)
		}
	}
	return buildCLIForLifecycle(t), dsn
}

// textTruthRowAbsentWorkspace copies the reference Workspace, declares the two
// nullable attributes the rules read, and writes the operators and rules.
func textTruthRowAbsentWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	installOrderLinePersistenceColumns(t, root,
		[2]string{"code_text", "sales.order_line.code_text"},
		[2]string{"settled", "sales.order_line.settled"},
	)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+
			"    attribute codeText type std.text\n"+
			"    attribute settled type std.boolean\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	// The Query has to return the columns; without them the reader would report
	// the attributes as not read, which is a different state from "no value".
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlColumn = "    unit_price,\n    shipped_on\n"
	editedSQL := replaceOnce(t, string(sqlText), sqlColumn, "    unit_price,\n    code_text,\n    settled,\n    shipped_on\n")
	if err := os.WriteFile(sqlPath, []byte(editedSQL), 0o644); err != nil {
		t.Fatal(err)
	}
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const mapping = "        column unit_price -> sales.order_line.unit_price\n"
	editedRealization := replaceOnce(t, string(realization), mapping,
		mapping+
			"        column code_text -> sales.order_line.code_text\n"+
			"        column settled -> sales.order_line.settled\n")
	if err := os.WriteFile(realizationPath, []byte(editedRealization), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if containsBytes(content, "languages:") {
		t.Fatal("the reference Workspace already selects a language")
	}
	additions := "languages:\n  - tei.authoring/v1\n" +
		"implementations:\n" +
		"  - operator: sales.every_code_is_empty\n    use: tei.text.every-same-as\n" +
		"  - operator: sales.every_settled\n    use: tei.truth.every-is-true\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-text-truth-row-absent.tei.md"),
		[]byte(textTruthRowAbsentDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+
			"    uses validation sales.order.lines.every_code_is_empty\n"+
			"    uses validation sales.order.lines.every_settled\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A row-scoped `text` input and a row-scoped `truth` input whose columns hold no
// value are decided from the names the shipped implementations state, on rows
// PostgreSQL returned.
func TestATextAndTruthRowScopedAbsentMappingDecidesRealPostgresRows(t *testing.T) {
	binary, dsn := textTruthRowAbsentFixture(t)
	root := textTruthRowAbsentWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the row-scoped text/truth mapping: %s%s",
			validated.stdout, validated.stderr)
	}

	const (
		textRule  = "sales.order.lines.every_code_is_empty"
		truthRule = "sales.order.lines.every_settled"
	)
	for _, tc := range []struct {
		order string
		want  map[string]string
		why   string
	}{
		{
			order: "1001",
			want: map[string]string{
				textRule:  "not-satisfied",
				truthRule: "not-satisfied",
			},
			why: "a line holds 'A-100' (not the empty text) and a line holds false",
		},
		{
			order: "1002",
			want: map[string]string{
				// Both columns are NULL, so every row is read as `empty` and as
				// `false`. The text compares equal and the truth does not hold:
				// both answers are decided only because the mapping was read.
				textRule:  "satisfied",
				truthRule: "not-satisfied",
			},
			why: "every absent text reads as `empty` and every absent truth as `false`",
		},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines", "-environment", "development",
				"-input", "order_id="+tc.order, "-format", "json",
			)
			var report typedRowReport
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
				t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
			}
			if got.code != 0 || !report.OK || report.Error != nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read == nil || read.Coverage != "complete" {
				t.Fatalf("the read did not cover the relation: %+v", read)
			}
			for rule, expected := range tc.want {
				answer, present := read.PerRelation[rule]
				if !present {
					t.Fatalf("rule %s is absent from perRelation: %+v", rule, read.PerRelation)
				}
				if answer != expected {
					t.Fatalf("order=%s %s=%q (undecided=%v), independently expected %q (%s)",
						tc.order, rule, answer, read.PerRelationUndecided, expected, tc.why)
				}
			}
			if len(read.PerRelationUndecided) != 0 {
				t.Fatalf("undecided relation answers where the mapping reads every absence: %v",
					read.PerRelationUndecided)
			}
		})
	}
}
