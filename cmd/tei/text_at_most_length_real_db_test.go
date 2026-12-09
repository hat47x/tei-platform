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

// `tei.text.at-most-length` is the shipped implementation of the
// max-length declaration that the model-derived case generator used to report
// as having no evaluating rule (MAX_LENGTH_WITHOUT_RULE). The synthetic tests
// fix its meaning; this test decides it on rows PostgreSQL returned.
//
// The operator is the reference Workspace's own declaration
// (`sales.code_at_most_length` with its example table, selected to
// `tei.text.at-most-length`), so `tei validate` checks the examples and this
// test asks the same operator to rule over a real text column.
//
// The rows this test inserts and the answer the rule must give (limit 5):
//
//	id 1 order 1080: "A-100"        5 characters -> satisfied
//	id 2 order 1080: ""             0 characters -> satisfied
//	id 3 order 1080: "ABCDEF"       6 characters -> not-satisfied
//	id 4 order 1080: "あいうえお"    5 characters -> satisfied
//	id 5 order 1081: "あいうえおか"  6 characters -> not-satisfied
//	id 6 order 1081: "😀😀"         2 characters -> satisfied
//
// PostgreSQL's char_length counts characters the same way the implementation
// counts code points, so the seed itself is the independent oracle: the test
// queries the lengths and refuses to read the CLI when they differ from the
// hand-written list above.
const atMostLengthDatabase = "tei_destination_order_e2e"

const atMostLengthDocument = "# コードの長さ\n\n" +
	"```tei\n" +
	"namespace sales\n" +
	"\n" +
	"rule sales.order_line.code_at_most_length:\n" +
	"  sales.order_line.code_text is sales.code_at_most_length limit: 5\n" +
	"```\n"

func atMostLengthWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	installOrderLinePersistenceColumns(t, root,
		[2]string{"code_text", "sales.order_line.code_text"},
	)
	installOrderLineResultColumns(t, root,
		[2]string{"code_text", "sales.order_line.code_text"},
	)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute codeText type std.text\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	// The operator declaration and its examples already live in the reference
	// Workspace; this test adds only the rule that reads the real column.
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-at-most-length.tei.md"),
		[]byte(atMostLengthDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation sales.order_line.code_at_most_length\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The shipped CLI accepts the reference operator's own examples, reads the
// text column from PostgreSQL, and answers the one-record rule for each row.
func TestATextAtMostLengthRuleIsAnsweredFromRealPostgresRows(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL text length read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != atMostLengthDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", atMostLengthDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != atMostLengthDatabase {
		t.Fatalf("expected %q, got %q: %v", atMostLengthDatabase, actual, err)
	}

	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{Extra: []string{"code_text varchar"}})
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, code_text)
		values
			(1, 1080, 1, 'A-100', 2, 100, 'A-100'),
			(2, 1080, 2, 'B-200', 1, 250, ''),
			(3, 1080, 3, 'A-100', 2, 100, 'ABCDEF'),
			(4, 1080, 4, 'B-200', 1, 250, 'あいうえお'),
			(5, 1081, 1, 'A-100', 2, 100, 'あいうえおか'),
			(6, 1081, 2, 'B-200', 1, 250, '😀😀')
	`); err != nil {
		t.Fatalf("cannot seed the text length rows: %v", err)
	}

	// PostgreSQL's char_length is the independent oracle for the characters
	// the rule counts. The hand-written list is the expectation; a seed whose
	// lengths differ is refused before the CLI's answer is read.
	wantLengths := []int{5, 0, 6, 5, 6, 2}
	rows, err := db.Query("select char_length(code_text) from public.order_lines order by order_line_id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var gotLengths []int
	for rows.Next() {
		var length int
		if err := rows.Scan(&length); err != nil {
			t.Fatal(err)
		}
		gotLengths = append(gotLengths, length)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(gotLengths) != len(wantLengths) {
		t.Fatalf("the seeded rows hold %d lengths, want %d", len(gotLengths), len(wantLengths))
	}
	for index := range wantLengths {
		if gotLengths[index] != wantLengths[index] {
			t.Fatalf("seeded row %d holds %d characters, independently expected %d: %v",
				index+1, gotLengths[index], wantLengths[index], gotLengths)
		}
	}

	root := atMostLengthWorkspace(t)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the text length rule: %s%s", validated.stdout, validated.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)

	const rule = "sales.order_line.code_at_most_length"
	for _, tc := range []struct {
		order   string
		answers map[string]string
	}{
		{
			order: "1080",
			answers: map[string]string{
				"1": "satisfied",     // 5 characters
				"2": "satisfied",     // 0 characters
				"3": "not-satisfied", // 6 characters
				"4": "satisfied",     // 5 characters, wide
			},
		},
		{
			order: "1081",
			answers: map[string]string{
				"5": "not-satisfied", // 6 characters, wide
				"6": "satisfied",     // 2 characters, emoji
			},
		},
	} {
		t.Run("order_"+tc.order, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines", "-environment", "development",
				"-input", "order_id="+tc.order, "-format", "json",
			)
			if got.code != 0 {
				t.Fatalf("view failed: %s%s", got.stdout, got.stderr)
			}
			var report struct {
				OK     bool `json:"ok"`
				Result struct {
					PerRow map[string]map[string]string `json:"perRow"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
				t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
			}
			if len(report.Result.PerRow) != len(tc.answers) {
				t.Fatalf("order %s answered %d rows, want %d: %+v",
					tc.order, len(report.Result.PerRow), len(tc.answers), report.Result.PerRow)
			}
			for key, want := range tc.answers {
				rowAnswers, ok := report.Result.PerRow[key]
				if !ok {
					t.Fatalf("order %s has no row %s: %+v", tc.order, key, report.Result.PerRow)
				}
				if gotAnswer := rowAnswers[rule]; gotAnswer != want {
					t.Fatalf("order %s row %s rule %s=%q, independently expected %q",
						tc.order, key, rule, gotAnswer, want)
				}
			}
		})
	}
}
