package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A member-facing service must show each member their own rows. The product
// list read has no notion of who is asking, so this test measures what it does
// return: the rows of every customer the Seed put in, because the Query the
// Workspace declares has no customer condition.
//
// The authorization boundary itself belongs to the standard Web API work
// (#1656). This test only pins the product list read's current behaviour, so
// that the two are not confused and so that adding a subject binding later
// cannot happen silently.
//
// A missing DSN skips the test; a skip is not a pass.
func TestBrowseListReadIsNotNarrowedToOneCustomer(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the member-scope boundary was not measured")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspace := filepath.Join("..", "..", "reference", "workspace")
	fixtures := filepath.Join("..", "..", "testdata", "destination-order-change")
	binary := buildCLIForLifecycle(t)

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql")
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}

	// The Seed puts one order on each of three customers: 11, 12 and 13.
	// The Query the Workspace declares filters on the time only, so a list read
	// returns all three orders.
	rows := readListedOrders(t, binary, workspace)
	if len(rows) != 3 {
		t.Fatalf("the list read returned %d rows, the Seed has three orders", len(rows))
	}
	customers := map[string]bool{}
	for _, row := range rows {
		customers[row.customer] = true
	}
	for _, customer := range []string{"11", "12", "13"} {
		if !customers[customer] {
			t.Fatalf("the list read does not carry order of customer %s; the customers are %v", customer, customers)
		}
	}

	// The product path has no way to ask for one customer: the Query declares
	// no customer input, so naming one is refused rather than silently ignored.
	refused := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.recent_orders",
		"-environment", "development",
		"-input", "from=2026-01-01T00:00:00Z",
		"-input", "customer_id=11",
		"-format", "json")
	if refused.code != 2 {
		t.Fatalf("a customer filter was accepted: code=%d stdout=%s stderr=%s", refused.code, refused.stdout, refused.stderr)
	}
	var report struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(refused.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, refused.stdout)
	}
	if report.OK || report.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("ok=%v code=%q, want INVALID_ARGUMENT", report.OK, report.Error.Code)
	}
	if !strings.Contains(refused.stdout, "customer_id") {
		t.Fatalf("the refusal does not name the input it refused: %s", refused.stdout)
	}
}

// browseOrderRow is the part of one order row this test reads: the business
// key and the customer the order belongs to.
type browseOrderRow struct {
	key      string
	customer string
}

// readListedOrders reads the reference Workspace's browse Pattern and returns the
// orders it listed.
func readListedOrders(t *testing.T, binary, workspace string) []browseOrderRow {
	t.Helper()
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.recent_orders",
		"-environment", "development",
		"-input", "from=2026-01-01T00:00:00Z",
		"-format", "json")
	if got.code != 0 {
		t.Fatalf("browse read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Rows []struct {
				Key    string `json:"key"`
				Fields map[string]struct {
					State string `json:"state"`
					Value any    `json:"value"`
				} `json:"fields"`
			} `json:"rows"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the browse read did not succeed: %s", got.stdout)
	}
	rows := make([]browseOrderRow, 0, len(report.Result.Rows))
	for _, row := range report.Result.Rows {
		value := row.Fields["sales.order.customer_id"].Value
		// The provider hands an integer column back as a number and a text
		// column back as text. Both are read as the customer the order belongs
		// to; the expectation is written as the Seed's numbers.
		var customer string
		switch typed := value.(type) {
		case string:
			customer = typed
		case float64:
			customer = strconv.FormatInt(int64(typed), 10)
		default:
			t.Fatalf("order %s has a customer of an unexpected type: %#v", row.Key, value)
		}
		if customer == "" {
			t.Fatalf("order %s has no customer in the read: %+v", row.Key, row.Fields)
		}
		rows = append(rows, browseOrderRow{key: row.Key, customer: customer})
	}
	return rows
}
