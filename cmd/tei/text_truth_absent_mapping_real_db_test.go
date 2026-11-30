//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5's next product change is to decide the typed
// `absent as` names for `text` and `truth` on real PostgreSQL rows. The date
// name `open` was pinned by TestATypedAbsentMappingDecidesRealPostgresRows; the
// shipped implementations also state `tei.text.same-as` → `empty` and
// `tei.truth.is-true` → `false`, and neither had been decided on a NULL row
// that came from PostgreSQL.
//
// The operator is declared in one document and the rules in another, so the only
// way an answer can be produced is the assignment that crossed the source
// boundary.
//
// The expectations are written from the seed and the operator's meaning, not
// read back from the run:
//
//	order 1001: item_code 'A-100' / 'B-200' / NULL
//	            settled   true    / false    / NULL
//
// The text rule compares each row's item_code with "A-100", so row 1 is
// satisfied. Row 3 holds no text, which the rule reads as `empty`: the empty
// text is not "A-100", so row 3 is not satisfied rather than undecided.
//
// The truth rule asks whether each row's `settled` holds. Row 3 holds no truth,
// which the rule reads as `false`: the truth does not hold, so row 3 is not
// satisfied rather than undecided. Rows 1 and 2 state their own truth.
const textTruthAbsentDatabase = "tei_destination_order_e2e"

const textTruthAbsentOperatorDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.code_equals_a100:\n" +
	"  takes value: text absent as empty\n" +
	"  takes other: text\n" +
	"\n" +
	"operator sales.is_settled:\n" +
	"  takes value: truth absent as false\n" +
	"```\n"

const textTruthAbsentRuleDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"rule sales.order_line.code_is_a100:\n" +
	"  sales.order_line.code_text is sales.code_equals_a100 other: \"A-100\"\n" +
	"\n" +
	"rule sales.order_line.settled_ok:\n" +
	"  sales.order_line.settled is sales.is_settled\n" +
	"```\n"

// textTruthAbsentWorkspace copies the reference Workspace, adds a nullable text
// column and a nullable truth column, and writes the operator declarations and
// the rules into two different documents.
func textTruthAbsentWorkspace(t *testing.T) string {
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
		"  - operator: sales.code_equals_a100\n    use: tei.text.same-as\n" +
		"  - operator: sales.is_settled\n    use: tei.truth.is-true\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-text-truth-absent-operator.tei.md"),
		[]byte(textTruthAbsentOperatorDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-text-truth-absent-rules.tei.md"),
		[]byte(textTruthAbsentRuleDocument), 0o644); err != nil {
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
			"    uses validation sales.order_line.code_is_a100\n"+
			"    uses validation sales.order_line.settled_ok\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A `text` input and a `truth` input that hold no value are read under the
// names the shipped implementations state (`empty` and `false`) on rows
// PostgreSQL returned, so those rows are decided rather than left undecided.
func TestATextAndTruthAbsentMappingDecidesRealPostgresRows(t *testing.T) {
	const databaseName = textTruthAbsentDatabase
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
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
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, code_text, settled)
		values
			(1, 1001, 1, 'A-100', 2, 100, 'A-100', true),
			(2, 1001, 2, 'B-200', 0, 250, 'B-200', false),
			(3, 1001, 3, 'C-300', 5, 0,   NULL,    NULL)
	`); err != nil {
		t.Fatalf("cannot seed the nullable text and truth columns: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	texts := []sql.NullString{
		{String: "A-100", Valid: true},
		{String: "B-200", Valid: true},
		{},
	}
	truths := []sql.NullBool{
		{Bool: true, Valid: true},
		{Bool: false, Valid: true},
		{},
	}
	for i := range texts {
		var code sql.NullString
		var settled sql.NullBool
		if err := db.QueryRow(`select code_text, settled from public.order_lines
			where order_line_id = $1`, i+1).Scan(&code, &settled); err != nil {
			t.Fatal(err)
		}
		if code != texts[i] || settled != truths[i] {
			t.Fatalf("row %d read (%v, %v), want (%v, %v)", i+1, code, settled, texts[i], truths[i])
		}
	}

	root := textTruthAbsentWorkspace(t)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose rules state typed absence mappings did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "order_id=1001", "-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("the read failed: %s%s", got.stdout, got.stderr)
	}
	if containsBytes([]byte(got.stdout), dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage string                       `json:"coverage"`
			PerRow   map[string]map[string]string `json:"perRow"`
			// PerRowUndecided names the rows the rule could not decide; a row
			// read under the mapping must not appear here.
			PerRowUndecided map[string]map[string]string `json:"perRowUndecided"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the read did not succeed: %s", got.stdout)
	}
	if report.Result.Coverage != "complete" {
		t.Fatalf("coverage=%q, want complete", report.Result.Coverage)
	}

	cases := []struct {
		row  string
		rule string
		want string
	}{
		// Row 1's text is "A-100", which the rule compares against; its truth holds.
		{"1", "sales.order_line.code_is_a100", "satisfied"},
		{"1", "sales.order_line.settled_ok", "satisfied"},
		// Row 2's text is another text and its truth does not hold.
		{"2", "sales.order_line.code_is_a100", "not-satisfied"},
		{"2", "sales.order_line.settled_ok", "not-satisfied"},
		// Row 3 holds no text and no truth: read as the empty text and as false,
		// so both rules are decided rather than undecided.
		{"3", "sales.order_line.code_is_a100", "not-satisfied"},
		{"3", "sales.order_line.settled_ok", "not-satisfied"},
	}
	for _, tc := range cases {
		answer, present := report.Result.PerRow[tc.row][tc.rule]
		if !present {
			t.Fatalf("row %s carries no answer for %s: %+v", tc.row, tc.rule, report.Result.PerRow)
		}
		if answer != tc.want {
			t.Fatalf("row %s %s=%q, independently expected %q", tc.row, tc.rule, answer, tc.want)
		}
		if undecided, present := report.Result.PerRowUndecided[tc.row]; present {
			t.Fatalf("row %s was left undecided (%v); its absence is read under the mapped name", tc.row, undecided)
		}
	}
}
