//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5's next product change is to decide the typed
// `absent as` names in the row-scoped form on real PostgreSQL rows. The
// one-record form is pinned (date `open`, text `empty`, truth `false`), and the
// row form's shipped implementations state the same names, but no product test
// had decided a NULL row of a relation's column through the mapping.
//
// The expectations are written from the seed and the operator's meaning, not
// read back from the run:
//
//   - a `truth of each row` whose column is NULL is read as `false`, so such a
//     row refutes the rule: the order is not-satisfied rather than undecided;
//   - a `text of each row` whose column is NULL is read as the empty text, which
//     is not "A-100", so such a row refutes the rule: the order is
//     not-satisfied rather than undecided.
//
// Each negative answer below is reachable *only* through the mapping: without it
// the rows would hold no value and the order would stay undecided, so the test
// fails if the shipped implementation stops stating the name.
//
// A second input is stated as a constant so the rule is a plain every-row
// comparison and the only unread state is the NULL cell.
func TestARowScopedAbsentMappingDecidesRealPostgresRows(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row-scoped absence not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	// Both columns are nullable: the row that holds no value is the case this
	// test is about, and it is a different state from a row nobody read.
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3) not null,
		unit_price numeric(12,2) not null,
		flag_note boolean,
		code_text varchar
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, flag_note, code_text)
		values
			(1, 1001, 1, 'A-100', 2, 100, true,  'A-100'),
			(2, 1001, 2, 'B-200', 0, 250, true,  'A-100'),
			(3, 1002, 1, 'C-300', 5, 0,   NULL,  'A-100'),
			(4, 1002, 2, 'D-400', 1, 10,  NULL,  'A-100'),
			(5, 1003, 1, 'E-500', 3, 20,  true,  NULL),
			(6, 1003, 2, 'F-600', 4, 30,  true,  NULL)
	`); err != nil {
		t.Fatalf("cannot seed the nullable truth and text columns: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	for _, tc := range []struct {
		order string
		flags []sql.NullBool
		codes []sql.NullString
	}{
		{order: "1001", flags: []sql.NullBool{{Bool: true, Valid: true}, {Bool: true, Valid: true}},
			codes: []sql.NullString{{String: "A-100", Valid: true}, {String: "A-100", Valid: true}}},
		{order: "1002", flags: []sql.NullBool{{}, {}},
			codes: []sql.NullString{{String: "A-100", Valid: true}, {String: "A-100", Valid: true}}},
		{order: "1003", flags: []sql.NullBool{{Bool: true, Valid: true}, {Bool: true, Valid: true}},
			codes: []sql.NullString{{}, {}}},
	} {
		rows, err := db.Query(`select flag_note, code_text from public.order_lines
			where order_id = $1 order by order_line_id`, tc.order)
		if err != nil {
			t.Fatal(err)
		}
		var gotFlags []sql.NullBool
		var gotCodes []sql.NullString
		for rows.Next() {
			var flag sql.NullBool
			var code sql.NullString
			if err := rows.Scan(&flag, &code); err != nil {
				t.Fatal(err)
			}
			gotFlags = append(gotFlags, flag)
			gotCodes = append(gotCodes, code)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
		if len(gotFlags) != len(tc.flags) || len(gotCodes) != len(tc.codes) {
			t.Fatalf("order %s holds %d flags and %d codes, not the %d and %d this test expects",
				tc.order, len(gotFlags), len(gotCodes), len(tc.flags), len(tc.codes))
		}
		for i := range gotFlags {
			if gotFlags[i] != tc.flags[i] || gotCodes[i] != tc.codes[i] {
				t.Fatalf("order %s row %d reads (%v, %v), not (%v, %v)",
					tc.order, i+1, gotFlags[i], gotCodes[i], tc.flags[i], tc.codes[i])
			}
		}
	}

	binary := buildCLIForLifecycle(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	installRowAbsentMappingRules(t, root)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the row-scoped absence mappings did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)

	truthRule := "sales.order.lines.every_flag_is_true"
	textRule := "sales.order.lines.every_code_is_a100"
	for _, tc := range []struct {
		order  string
		truth  string
		text   string
		reason string
	}{
		{
			order: "1001", truth: "satisfied", text: "satisfied",
			reason: "both rows hold true and the text A-100, so no row refutes either rule",
		},
		{
			order: "1002", truth: "not-satisfied", text: "satisfied",
			reason: "both NULL truths read as false refute the truth rule; the texts are A-100, so that rule holds",
		},
		{
			order: "1003", truth: "satisfied", text: "not-satisfied",
			reason: "both NULL texts read as the empty text refute the text rule; the truths are true, so that rule holds",
		},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
			read := readTypedRowRelation(t, binary, root, tc.order)
			if read.Coverage != "complete" {
				t.Fatalf("order=%s coverage=%q, want complete", tc.order, read.Coverage)
			}
			for rule, want := range map[string]string{truthRule: tc.truth, textRule: tc.text} {
				if answer := read.PerRelation[rule]; answer != want {
					t.Fatalf("order=%s %s=%q, want %q: %s", tc.order, rule, answer, want, tc.reason)
				}
				if reason := read.PerRelationUndecided[rule]; reason != "" {
					t.Fatalf("order=%s %s is undecided (%q); its NULL cell is read under the mapped name",
						tc.order, rule, reason)
				}
			}
		})
	}
}

// installRowAbsentMappingRules adds a nullable truth column and a nullable text
// column, makes the detail Query return them, maps them, and puts one rule over
// each with the shipped row implementations. The declarations state the absence
// mappings, and the rules name them, so a NULL cell is read as the mapped value.
func installRowAbsentMappingRules(t *testing.T, root string) {
	t.Helper()
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+
			"    attribute flagNote type std.boolean\n"+
			"    attribute codeText type std.text\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const column = "    unit_price\n"
	editedSQL := replaceOnce(t, string(sqlText), column, "    unit_price,\n    flag_note,\n    code_text\n")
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
			"        column flag_note -> sales.order_line.flag_note\n"+
			"        column code_text -> sales.order_line.code_text\n")
	if err := os.WriteFile(realizationPath, []byte(editedRealization), 0o644); err != nil {
		t.Fatal(err)
	}

	document := "# 行集合の値なし読み替え\n\n" +
		"明細のどの行も印が真であること、どの行も文字が A-100 であることを述べる。" +
		"値がない行は、宣言した名前で読み替える。\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator sales.every_flag_holds:\n" +
		"  takes value: truth of each row absent as false\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_code_equals:\n" +
		"  takes value: text of each row absent as empty\n" +
		"  takes other: text\n" +
		"  refutes on some rows\n\n" +
		"rule sales.order.lines.every_flag_is_true:\n" +
		"  sales.order_line.flag_note is sales.every_flag_holds per sales.order.lines\n\n" +
		"rule sales.order.lines.every_code_is_a100:\n" +
		"  sales.order_line.code_text is sales.every_code_equals other: \"A-100\" per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-row-absent.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if containsBytes(content, "languages:") {
		t.Fatal("the reference workspace already selects a language; this test would not describe the change it makes")
	}
	content = append(content, []byte(
		"languages:\n  - tei.authoring/v1\n"+
			"implementations:\n"+
			"  - operator: sales.every_flag_holds\n    use: tei.truth.every-is-true\n"+
			"  - operator: sales.every_code_equals\n    use: tei.text.every-same-as\n")...)
	if err := os.WriteFile(manifest, content, 0o644); err != nil {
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
			"    uses validation sales.order.lines.every_flag_is_true\n"+
			"    uses validation sales.order.lines.every_code_is_a100\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
}
