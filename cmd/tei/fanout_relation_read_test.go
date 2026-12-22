package main

import (
	"database/sql"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A detail Query can return the same declared row identity twice through a
// join. Neither the view nor the generated app may count those rows as two
// details. Distinct detail keys with the same line number remain a valid
// counterexample to uniqueness even on a partial read.
const fanoutDatabase = "tei_destination_order_e2e"

func fanoutWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sql, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "FROM public.order_lines\n"
	if strings.Count(string(sql), anchor) != 1 {
		t.Fatalf("the reference Query has no unique FROM clause")
	}
	edited := strings.Replace(string(sql), anchor,
		"FROM public.order_lines JOIN (VALUES (1),(2)) AS fanout(n) ON n = 1 OR order_id = 7301\n", 1)
	if err := os.WriteFile(sqlPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func fanoutFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL fan-out read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != fanoutDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", fanoutDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != fanoutDatabase {
		t.Fatalf("expected %q, got %q: %v", fanoutDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 7301, 1, 'A-100', 4, 10),
		(2, 7301, 2, 'B-200', 3, 10),
		(3, 7302, 1, 'A-100', 4, 10),
		(4, 7302, 1, 'B-200', 3, 10)`); err != nil {
		t.Fatalf("cannot seed the fan-out rows: %v", err)
	}
	return buildCLIForLifecycle(t), dsn
}

// TestTheGeneratedApplicationDoesNotAnswerARelationFromAFanoutRead fixes that
// the fan-out read is refused where it is evaluated, and that the generated
// application does not report a relation-wide answer from it.
func TestTheGeneratedApplicationDoesNotAnswerARelationFromAFanoutRead(t *testing.T) {
	cliBinary, dsn := fanoutFixture(t)
	root := fanoutWorkspace(t)
	const rule = "sales.order.lines.line_number_unique"

	// The view refuses the read rather than deciding over rows that repeat the
	// declared row identity.
	report, got := runRowScopedProductView(t, cliBinary, root, "7301")
	if got.code == 0 && report.OK {
		t.Fatalf("the view accepted a fan-out read and answered: %+v", report.Result)
	}
	if !strings.Contains(got.stdout, "VIEW_EXECUTION_FAILED") {
		t.Fatalf("the view did not report the refused read: %s", got.stdout)
	}

	application := buildNoOverlapApplication(t, root, declarationReaderID, rule)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Get(server.url + "/relations?order_id=7301")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusBadGateway || !strings.Contains(string(body), "repeats a declared detail key") {
		t.Fatalf("the generated application did not refuse the repeated detail identity: HTTP %d: %s", response.StatusCode, body)
	}

	// The same partial query returns two distinct identities for 7302.
	// Their equal line numbers are a real counterexample even on a partial read.
	control := fetchRelationAnswers(t, server, "7302")
	if control.Coverage != "partial" || control.Answers[rule] != "not-satisfied" {
		t.Fatalf("a genuine duplicate line number on distinct details must still decide: %+v", control)
	}
}
