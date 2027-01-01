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

const textBlankDatabase = "tei_destination_order_e2e"

// Three rules read the same rows: a varchar column and a char(7) column under
// `absent as empty`, and the varchar column under an operator that states no
// reading of an absent value.
const textBlankDocument = "# 空白のコード\n\n" +
	"```tei\n" +
	"namespace sales\n\n" +
	"operator sales.no_code:\n" +
	"  takes value: text absent as empty\n\n" +
	"operator sales.blank_code:\n" +
	"  takes value: text\n\n" +
	"rule sales.order_line.var_no_code:\n" +
	"  sales.order_line.code_var is sales.no_code\n\n" +
	"rule sales.order_line.char_no_code:\n" +
	"  sales.order_line.code_char is sales.no_code\n\n" +
	"rule sales.order_line.var_blank_code:\n" +
	"  sales.order_line.code_var is sales.blank_code\n" +
	"```\n" +
	"\n<!-- tei: cases of sales.no_code -->\n" +
	"| value | expect |\n| --- | --- |\n" +
	"| \"\" | satisfied |\n| \"       \" | satisfied |\n" +
	"| \"P000001\" | not-satisfied |\n| \"\u3000\" | not-satisfied |\n"

func textBlankWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	columns := [][2]string{
		{"code_var", "sales.order_line.code_var"},
		{"code_char", "sales.order_line.code_char"},
	}
	installOrderLinePersistenceColumns(t, root, columns...)
	installOrderLineResultColumns(t, root, columns...)
	edit := func(anchor, added string, path ...string) {
		t.Helper()
		full := filepath.Join(append([]string{root}, path...)...)
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(replaceOnce(t, string(raw), anchor, anchor+added)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("    attribute unitPrice type std.money\n",
		"    attribute codeVar type std.text\n    attribute codeChar type std.text\n",
		"semantic", "sales", "order.tei")
	edit("    uses validation sales.order_line.quantity_positive\n",
		"    uses validation sales.order_line.var_no_code\n"+
			"    uses validation sales.order_line.char_no_code\n"+
			"    uses validation sales.order_line.var_blank_code\n",
		"applications", "order-entry", "application.tei")
	addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"), "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.no_code\n    use: tei.text.blank\n"+
		"  - operator: sales.blank_code\n    use: tei.text.blank\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-text-blank.tei.md"), []byte(textBlankDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A fixed-length column can spell "no code" as NULL, as an empty text or as
// blanks. The shipped CLI reads all three as no code where the rule's operator
// says so, and nothing else: a value, a tab and a full-width space stay values,
// and NULL stays undecided for the operator that declares no reading of it.
// The expectations are written from the inserted rows.
func TestATextBlankRuleIsAnsweredFromRealPostgresRows(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL blank text read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != textBlankDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", textBlankDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != textBlankDatabase {
		t.Fatalf("expected %q, got %q: %v", textBlankDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{Extra: []string{"code_var varchar", "code_char char(7)"}})
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })

	rows := []struct {
		code                      any
		noCode, withoutAbsentRead string
	}{
		{nil, "satisfied", "undecided"},
		{"", "satisfied", "satisfied"},
		{"       ", "satisfied", "satisfied"},
		{"P000001", "not-satisfied", "not-satisfied"},
		{"\t", "not-satisfied", "not-satisfied"},
		{"\u3000", "not-satisfied", "not-satisfied"},
	}
	for i, row := range rows {
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, code_var, code_char)
			values ($1::int, 1090, $1::int, 'A-100', 1, 100, $2::varchar, $2::varchar)`, i+1, row.code); err != nil {
			t.Fatalf("cannot seed row %d: %v", i+1, err)
		}
	}
	var padded int
	if err := db.QueryRow(`select octet_length(code_char) from public.order_lines where order_line_id = 2`).Scan(&padded); err != nil || padded != 7 {
		t.Fatalf("the empty text is stored in char(7) as %d bytes, want 7 blanks: %v", padded, err)
	}

	root := textBlankWorkspace(t)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the blank rules: %s%s", validated.stdout, validated.stderr)
	}
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "order_id=1090", "-format", "json",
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
	if len(report.Result.PerRow) != len(rows) {
		t.Fatalf("answered %d rows, want %d: %+v", len(report.Result.PerRow), len(rows), report.Result.PerRow)
	}
	for i, row := range rows {
		answers := report.Result.PerRow[string(rune('1'+i))]
		for rule, want := range map[string]string{
			"sales.order_line.var_no_code":    row.noCode,
			"sales.order_line.char_no_code":   row.noCode,
			"sales.order_line.var_blank_code": row.withoutAbsentRead,
		} {
			if answers[rule] != want {
				t.Errorf("code %q: %s=%q, independently expected %q", row.code, rule, answers[rule], want)
			}
		}
	}
}
