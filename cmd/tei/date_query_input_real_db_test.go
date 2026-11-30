package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5's next named change is to use a calendar-day column
// as a `tei view -environment` Query input and read the result from real
// PostgreSQL. Two changes made the pieces possible but left them unconnected:
//
//   - #6379: the environment entry accepts a `date` column's input as a
//     calendar day (in a unit test only);
//   - #6387: the Browse Query runtime contract accepts `std.date` as a
//     `time.Time` (in a unit test only).
//
// No test read a Query whose input is a calendar day from real rows. This test
// does that through the product entry, with expectations written from the seed.
//
// The Query returns the lines shipped on or before the given day. The seed holds
// three days: 2026-03-01, 2026-04-02 and 2026-05-01. A read for
// `from=2026-04-02` therefore returns the first two lines and not the third,
// which is what the calendar-day input did to the WHERE clause.
const dateQueryInputDatabase = "tei_destination_order_e2e"

// dateQueryInputWorkspace copies the reference Workspace and adds a Contract
// Query whose input is the declared calendar-day attribute. The reference
// Workspace declares `sales.order_line.shippedOn` of type std.date and stores
// it as a `date` column (#6290, #6366), so nothing has to be declared twice.
func dateQueryInputWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The header-detail binding may only pass a source attribute of the
	// relation's source Data, and the reference Data has no calendar day of its
	// own. State one: the day by which the order is to ship, as a `date` column.
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const orderAttributes = "    attribute externalId type std.text\n"
	editedData := replaceOnce(t, string(data), orderAttributes,
		orderAttributes+"    attribute shipBy type std.date\n")
	if err := os.WriteFile(dataPath, []byte(editedData), 0o644); err != nil {
		t.Fatal(err)
	}
	orderPersistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order.tei")
	orderPersistence, err := os.ReadFile(orderPersistencePath)
	if err != nil {
		t.Fatal(err)
	}
	const orderPrimaryKey = "    primary-key sales.order.order_id\n"
	editedPersistence := replaceOnce(t, string(orderPersistence), orderPrimaryKey,
		"    column sales.order.ship_by -> ship_by storage date optional\n"+orderPrimaryKey)
	if err := os.WriteFile(orderPersistencePath, []byte(editedPersistence), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. The Contract Query: the input is a calendar day, not an identity.
	contractPath := filepath.Join(root, "databases", "sales-core", "contracts", "order-line.tei")
	contract, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	const findToday = "    query find_by_order {\n        input order_id type sales.order_id\n        result sales.order_line many\n    }\n"
	editedContract := replaceOnce(t, string(contract), findToday,
		findToday+
			"    query find_by_ship_day {\n"+
			"        input from type std.date\n"+
			"        result sales.order_line many\n"+
			"    }\n")
	if err := os.WriteFile(contractPath, []byte(editedContract), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. The SQL and its realization. The day is a parameter, and every column
	// the persistence stores is returned so the read can cover the relation.
	const sqlText = "SELECT\n" +
		"    order_line_id,\n" +
		"    line_number,\n" +
		"    item_code,\n" +
		"    quantity,\n" +
		"    unit_price,\n" +
		"    shipped_on\n" +
		"FROM public.order_lines\n" +
		"WHERE shipped_on <= :from\n" +
		"ORDER BY line_number, order_line_id;\n"
	if err := os.WriteFile(
		filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-ship-day.sql"),
		[]byte(sqlText), 0o644); err != nil {
		t.Fatal(err)
	}
	const realization = "contract-query-sql-realization {\n" +
		"    database sales_core\n" +
		"    contract sales_core.order_line\n" +
		"    query find_by_ship_day\n" +
		"    sql postgres file \"order-line-find-by-ship-day.sql\"\n" +
		"    input from -> from\n" +
		"    result {\n" +
		"        column order_line_id -> sales.order_line.order_line_id\n" +
		"        column line_number -> sales.order_line.line_number\n" +
		"        column item_code -> sales.order_line.item_code\n" +
		"        column quantity -> sales.order_line.quantity\n" +
		"        column unit_price -> sales.order_line.unit_price\n" +
		"        column shipped_on -> sales.order_line.shipped_on\n" +
		"    }\n" +
		"}\n"
	if err := os.WriteFile(
		filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-ship-day.tei"),
		[]byte(realization), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. The binding names the calendar-day attribute as the Query input.
	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const orderQuery = "    query find_by_order\n"
	const orderInput = "    input sales.order.order_id to order_id\n"
	editedBinding := replaceOnce(t, string(binding), orderQuery, "    query find_by_ship_day\n")
	editedBinding = replaceOnce(t, editedBinding, orderInput, "    input sales.order.ship_by to from\n")
	if err := os.WriteFile(bindingPath, []byte(editedBinding), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. The environment binds an executor to the new Query; without it the
	// read has no way to run the Query at all (measured: "Contract Query
	// sales_core/sales_core.order_line/find_by_ship_dayへexecutor Bindingがありません").
	executorsDir := filepath.Join(root, "environments", "development", "contract-query-executors")
	existing, err := os.ReadFile(filepath.Join(executorsDir, "order-line-find-by-order.tei"))
	if err != nil {
		t.Fatal(err)
	}
	newBinding := replaceOnce(t, string(existing), "    query find_by_order\n", "    query find_by_ship_day\n")
	if err := os.WriteFile(filepath.Join(executorsDir, "order-line-find-by-ship-day.tei"), []byte(newBinding), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A calendar-day attribute is used as a Contract Query input and the answer
// comes from real PostgreSQL rows.
func TestACalendarDayIsUsedAsAQueryInputAgainstRealPostgresRows(t *testing.T) {
	dsn, db := dateQueryInputFixture(t)
	root := dateQueryInputWorkspace(t)
	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace with a date Query input did not validate: %s%s", validated.stdout, validated.stderr)
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "from=2026-04-02", "-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("the read failed: %s%s", got.stdout, got.stderr)
	}
	// The report states each row's fields with the state the read found and the
	// value it read, so a row that holds no day is not the same as a row whose
	// day was empty.
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage string `json:"coverage"`
			Rows     []struct {
				Key    string `json:"key"`
				Fields map[string]struct {
					State string `json:"state"`
					Value any    `json:"value"`
				} `json:"fields"`
			} `json:"rows"`
		} `json:"result"`
		Error *typedRowFailure `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if !report.OK || report.Error != nil {
		t.Fatalf("CLI failed: %s%s", got.stdout, got.stderr)
	}
	// Coverage is partial and says why: the Query filters with `<`, which the
	// coverage matcher does not read as a whole-relation read. This test is
	// about the input reaching the Query, not about claiming completeness the
	// Query cannot prove.
	if report.Result.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial for a Query that filters with <", report.Result.Coverage)
	}
	// The seed says which lines are shipped on or before 2026-04-02: the
	// 2026-03-01 line and the 2026-04-02 line, not the 2026-05-01 one. The Query
	// is the one that filters, so the days it returned are the answer the
	// calendar-day input produced.
	var shipped []string
	for _, row := range report.Result.Rows {
		field, ok := row.Fields["sales.order_line.shipped_on"]
		if !ok {
			t.Fatalf("row %s carries no shipped day: %+v", row.Key, row.Fields)
		}
		if field.State != "present" {
			t.Fatalf("row %s shipped day state is %q", row.Key, field.State)
		}
		shipped = append(shipped, dayText(t, field.Value))
	}
	want := []string{"2026-03-01", "2026-04-02"}
	if !equalStrings(shipped, want) {
		t.Fatalf("the read returned the days %v, not the ones the Query asked for %v", shipped, want)
	}
	// Keys are the primary key the persistence declares, so the two rows are
	// identified rather than counted.
	if report.Result.Rows[0].Key != "1" || report.Result.Rows[1].Key != "2" {
		t.Fatalf("the rows are keyed %q and %q, not by order line id",
			report.Result.Rows[0].Key, report.Result.Rows[1].Key)
	}

	// A day that does not exist is refused before any database work, so the
	// conversion is the entry's, not the provider's.
	refused := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "from=2026-02-30", "-format", "json",
	)
	if refused.code == 0 {
		t.Fatalf("an impossible calendar day was accepted as an input: %s", refused.stdout)
	}
	_ = db
}

// dayText renders a returned calendar day as the text section 7 fixes, whether
// the report carries it as a string or as a timestamp.
func dayText(t *testing.T, value any) string {
	t.Helper()
	switch v := value.(type) {
	case string:
		return v
	case map[string]any:
		if s, ok := v["text"].(string); ok {
			return s
		}
	}
	t.Fatalf("the report carries the day as %T, which this test cannot read", value)
	return ""
}

// dateQueryInputFixture seeds the three days the expectations are written from.
func dateQueryInputFixture(t *testing.T) (string, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL date Query input not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != dateQueryInputDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", dateQueryInputDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != dateQueryInputDatabase {
		t.Fatalf("expected %q, got %q: %v", dateQueryInputDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-01'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-02'),
			(3, 1001, 3, 'C-300', 5, 0,   '2026-05-01')
	`); err != nil {
		t.Fatalf("cannot seed the day column: %v", err)
	}
	var days []string
	for i := 1; i <= 3; i++ {
		var day string
		if err := db.QueryRow(`select to_char(shipped_on, 'YYYY-MM-DD') from public.order_lines
			where order_line_id = $1`, i).Scan(&day); err != nil {
			t.Fatal(err)
		}
		days = append(days, day)
	}
	if len(days) != 3 || days[0] != "2026-03-01" || days[1] != "2026-04-02" || days[2] != "2026-05-01" {
		t.Fatalf("the seeded column reads %v, not the three days this test expects", days)
	}
	return dsn, db
}

// equalStrings reports whether two string slices hold the same values in order.
func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
