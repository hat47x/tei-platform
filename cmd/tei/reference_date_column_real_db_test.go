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

// `plan/NOW.md` road item 5's next product change is to decide a `date` operator
// from the reference Workspace's own calendar-day column. The reference
// Workspace declares `sales.order_line.shippedOn` of type std.date (#6290), but
// no test had yet decided an operator over it: the earlier date tests declared a
// calendar-day attribute of their own and added a column for it.
//
// This test reads the reference column itself. The Query and the persistence
// mapping that carry the column are this test's own edits, because the
// reference Query does not return it — the reference Workspace only declares the
// attribute. That is the shape the existing typed tests use for `code_text` and
// `settled`.
//
// The expectations are written from the seed and the operator's meaning, not
// read back from the run:
//
//	order 1001: shipped_on '2026-03-31', '2026-04-01', NULL
//
// The rule is "shipped_on is not before 2026-04-01". The first row is before it
// and is not satisfied, the second row is on it and is satisfied, and the third
// row holds no day. Without a mapping that row is undecided with its own reason;
// the declaration that states `absent as open` reads it as the earliest day,
// which is before the deadline, so the same row is decided as not satisfied.
const referenceDateColumnDatabase = "tei_destination_order_e2e"

const referenceDateColumnDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.not_before_april:\n" +
	"  takes value: date\n" +
	"  takes deadline: date\n" +
	"\n" +
	"operator sales.not_before_april_open:\n" +
	"  takes value: date absent as open\n" +
	"  takes deadline: date\n" +
	"\n" +
	"rule sales.order_line.shipped_not_before_april:\n" +
	"  sales.order_line.shipped_on is sales.not_before_april deadline: 2026-04-01\n" +
	"\n" +
	"rule sales.order_line.shipped_not_before_april_open:\n" +
	"  sales.order_line.shipped_on is sales.not_before_april_open deadline: 2026-04-01\n" +
	"```\n"

// referenceDateColumnFixture seeds the physical column the reference Workspace
// declares. The values are written here, by hand, so the expected answers below
// are not read back from the database.
func referenceDateColumnFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read of the reference date column not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != referenceDateColumnDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", referenceDateColumnDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != referenceDateColumnDatabase {
		t.Fatalf("expected %q, got %q: %v", referenceDateColumnDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	// The reference Workspace stores the calendar day as varchar, so the
	// physical column is varchar and a day is written as YYYY-MM-DD.
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3) not null,
		unit_price numeric(12,2) not null,
		shipped_on varchar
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
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-31'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-01'),
			(3, 1001, 3, 'C-300', 5, 0,   NULL)
	`); err != nil {
		t.Fatalf("cannot seed the calendar-day column: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to them
	// shows up as a wrong expectation rather than as a silently different read.
	want := []sql.NullString{
		{String: "2026-03-31", Valid: true},
		{String: "2026-04-01", Valid: true},
		{},
	}
	for i := range want {
		var day sql.NullString
		if err := db.QueryRow(`select shipped_on from public.order_lines
			where order_line_id = $1`, i+1).Scan(&day); err != nil {
			t.Fatal(err)
		}
		if day != want[i] {
			t.Fatalf("row %d reads %v, want %v", i+1, day, want[i])
		}
	}
	return buildCLIForLifecycle(t), dsn
}

// referenceDateColumnWorkspace copies the reference Workspace, states how the
// calendar-day column is stored and makes the detail Query return it, and writes
// the two operators and rules over the reference attribute.
func referenceDateColumnWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The attribute is the reference Workspace's own: `sales.order_line.shippedOn`
	// of type std.date, declared by the reference source. This only says how it
	// is stored.
	installOrderLinePersistenceColumns(t, root,
		[2]string{"shipped_on", "sales.order_line.shipped_on"},
	)

	// The Query has to return the column; without it the reader would report the
	// attribute as not read, which is a different state from "no value".
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const sqlColumn = "    unit_price\n"
	editedSQL := replaceOnce(t, string(sqlText), sqlColumn, "    unit_price,\n    shipped_on\n")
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
		mapping+"        column shipped_on -> sales.order_line.shipped_on\n")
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
		"  - operator: sales.not_before_april\n    use: tei.day.not-before\n" +
		"  - operator: sales.not_before_april_open\n    use: tei.day.not-before\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-reference-date-column.tei.md"),
		[]byte(referenceDateColumnDocument), 0o644); err != nil {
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
			"    uses validation sales.order_line.shipped_not_before_april\n"+
			"    uses validation sales.order_line.shipped_not_before_april_open\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A `date` operator is decided from the calendar-day column the reference
// Workspace declares, on rows PostgreSQL returned.
func TestADateOperatorIsDecidedFromTheReferenceCalendarDayColumn(t *testing.T) {
	binary, dsn := referenceDateColumnFixture(t)
	root := referenceDateColumnWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace over the reference calendar-day column did not validate: %s%s",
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
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	// The read reports per row here: these rules are asked of one record, not
	// of the whole relation, so the answers arrive under `perRow`.
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage        string                       `json:"coverage"`
			PerRow          map[string]map[string]string `json:"perRow"`
			PerRowUndecided map[string]map[string]string `json:"perRowUndecided"`
		} `json:"result"`
		Error *typedRowFailure `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if !report.OK || report.Error != nil {
		t.Fatalf("CLI failed: stdout=%s stderr=%s", got.stdout, got.stderr)
	}
	read := report.Result
	if read.Coverage != "complete" {
		t.Fatalf("the read did not cover the relation: %+v", read)
	}

	const (
		plain = "sales.order_line.shipped_not_before_april"
		open  = "sales.order_line.shipped_not_before_april_open"
	)
	for _, tc := range []struct {
		row  string
		rule string
		want string
		why  string
	}{
		{"1", plain, "not-satisfied", "2026-03-31 is before the deadline"},
		{"2", plain, "satisfied", "the day is the deadline itself"},
		{"3", plain, "undecided", "the row holds no day and the declaration states no mapping"},
		{"1", open, "not-satisfied", "2026-03-31 is before the deadline"},
		{"2", open, "satisfied", "the day is the deadline itself"},
		{"3", open, "not-satisfied", "`open` is the earliest day, which is before the deadline"},
	} {
		answer, present := read.PerRow[tc.row][tc.rule]
		if !present {
			t.Fatalf("row %s carries no answer for %s: %+v", tc.row, tc.rule, read.PerRow)
		}
		if answer != tc.want {
			t.Fatalf("row %s %s=%q, independently expected %q (%s)", tc.row, tc.rule, answer, tc.want, tc.why)
		}
		if tc.want == "undecided" {
			reason := read.PerRowUndecided[tc.row][tc.rule]
			if !strings.Contains(reason, "value-null") {
				t.Fatalf("row %s %s is undecided for the wrong reason: %q", tc.row, tc.rule, reason)
			}
			continue
		}
		if reason := read.PerRowUndecided[tc.row][tc.rule]; reason != "" {
			t.Fatalf("row %s %s is undecided (%q) although the mapping decided it", tc.row, tc.rule, reason)
		}
	}
}
