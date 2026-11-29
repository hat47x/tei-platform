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

// `plan/NOW.md` road item 5's next product change: the shipped typed absence
// mappings are `open` for a day (#6243 fixed it on real NULL rows), `empty` for a
// text, and `false` for a truth. The last two are stated by shipped
// implementations (`tei.text.same-as` and `tei.truth.is-true`) but no real
// PostgreSQL row had decided them.
//
// The operator is declared in one document and the rules in another, so the only
// way an answer can be produced is the assignment that crossed the source
// boundary.
//
// The expectations are written from the seed and the contracts, not read back
// from the run:
//
//	row 1: code A-100, note "A-100", flag true
//	row 2: code B-200, note NULL,    flag NULL
//	row 3: code A-100, note NULL,    flag false
//
// `code_same` compares the row's code with its note and reads a note that holds
// nothing as `empty`: row 1 is satisfied (equal texts), row 2 is not (A-100 is
// not the empty text), row 3 is satisfied (A-100 equals the empty text? no --
// so it is not satisfied; the note holds nothing and the code is A-100).
// `flag_holds` reads the flag and reads a flag that holds nothing as `false`:
// row 1 is satisfied, row 2 is not (it reads false), row 3 is not (false).
const typedAbsentTextTruthDatabase = "tei_destination_order_e2e"

const typedAbsentTextTruthOperatorDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.same_text:\n" +
	"  takes value: text\n" +
	"  takes other: text absent as empty\n" +
	"\n" +
	"operator sales.holds_truth:\n" +
	"  takes value: truth\n" +
	"```\n"

const typedAbsentTextTruthRuleDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"rule sales.order_line.code_same_as_note:\n" +
	"  sales.order_line.item_code is sales.same_text other: sales.order_line.note or empty\n" +
	"\n" +
	"rule sales.order_line.flag_holds:\n" +
	"  sales.order_line.flag is sales.holds_truth\n" +
	"```\n"

// typedAbsentTextTruthWorkspace copies the reference Workspace, adds the two
// columns the seeded table has, and writes the declarations and the rules into
// two different documents.
func typedAbsentTextTruthWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+
			"    attribute note type std.text\n"+
			"    attribute flag type std.boolean\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlColumn = "    unit_price\n"
	editedSQL := replaceOnce(t, string(sqlText), sqlColumn, "    unit_price,\n    note,\n    flag\n")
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
			"        column note -> sales.order_line.note\n"+
			"        column flag -> sales.order_line.flag\n")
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
		"  - operator: sales.same_text\n    use: tei.text.same-as\n" +
		"  - operator: sales.holds_truth\n    use: tei.truth.is-true\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-text-truth-absent-operator.tei.md"),
		[]byte(typedAbsentTextTruthOperatorDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-text-truth-absent-rule.tei.md"),
		[]byte(typedAbsentTextTruthRuleDocument), 0o644); err != nil {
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
			"    uses validation sales.order_line.code_same_as_note\n"+
			"    uses validation sales.order_line.flag_holds\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A `text` input read as `empty` and a `truth` input read as `false` decide rows
// PostgreSQL returned, including the rows whose column is NULL.
func TestATextAndTruthAbsentMappingDecidesRealPostgresRows(t *testing.T) {
	const databaseName = typedAbsentTextTruthDatabase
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
		note varchar,
		flag boolean
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, note, flag)
		values
			(1, 1001, 1, 'A-100', 2, 100, 'A-100', true),
			(2, 1001, 2, 'B-200', 0, 250, NULL,    NULL),
			(3, 1001, 3, 'A-100', 5, 0,   NULL,    false)
	`); err != nil {
		t.Fatalf("cannot seed the nullable text and truth columns: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	for i, want := range []struct {
		code string
		note sql.NullString
		flag sql.NullBool
	}{
		{"A-100", sql.NullString{String: "A-100", Valid: true}, sql.NullBool{Bool: true, Valid: true}},
		{"B-200", sql.NullString{}, sql.NullBool{}},
		{"A-100", sql.NullString{}, sql.NullBool{Bool: false, Valid: true}},
	} {
		var code string
		var note sql.NullString
		var flag sql.NullBool
		if err := db.QueryRow(`select item_code, note, flag from public.order_lines
			where order_line_id = $1`, i+1).Scan(&code, &note, &flag); err != nil {
			t.Fatal(err)
		}
		if code != want.code || note != want.note || flag != want.flag {
			t.Fatalf("row %d reads (%q, %v, %v), want (%q, %v, %v)", i+1, code, note, flag, want.code, want.note, want.flag)
		}
	}

	root := typedAbsentTextTruthWorkspace(t)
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
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage string                       `json:"coverage"`
			PerRow   map[string]map[string]string `json:"perRow"`
			// PerRowUndecided names the rows the rules could not decide; a row
			// read under a mapping must not appear here.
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

	// Row 1: the code equals the note ("A-100"), and the flag holds, so both
	// rules are satisfied.
	// Row 2: the note holds nothing and is read as `empty`, which is not
	// "B-200"; the flag holds nothing and is read as `false`, so neither rule
	// is satisfied.
	// Row 3: the note holds nothing and is read as `empty`, which is not
	// "A-100"; the flag is the value false, so neither rule is satisfied.
	for key, want := range map[string]map[string]string{
		"1": {"sales.order_line.code_same_as_note": "satisfied", "sales.order_line.flag_holds": "satisfied"},
		"2": {"sales.order_line.code_same_as_note": "not-satisfied", "sales.order_line.flag_holds": "not-satisfied"},
		"3": {"sales.order_line.code_same_as_note": "not-satisfied", "sales.order_line.flag_holds": "not-satisfied"},
	} {
		answers, present := report.Result.PerRow[key]
		if !present {
			t.Fatalf("row %s has no answers: %+v", key, report.Result.PerRow)
		}
		for ruleID, expected := range want {
			if answers[ruleID] != expected {
				t.Fatalf("row %s %s=%q, independently expected %q", key, ruleID, answers[ruleID], expected)
			}
		}
		if undecided, present := report.Result.PerRowUndecided[key]; present {
			t.Fatalf("row %s was left undecided (%v); the absence was read under a mapping", key, undecided)
		}
	}
}
