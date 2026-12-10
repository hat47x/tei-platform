package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/opsmanual"
)

// This test compares the manual's expectation with what a real, disposable
// PostgreSQL database makes the product CLI do. The manual is read as a
// knowledge asset; the rows the browse Pattern returns are observed through the
// product CLI, not through a synthetic fixture.
//
// The expected rows are hand-written from testdata/destination-order-change/
// (the Seed fixes order_id 1001, 1002, 1003 and the Query's ORDER BY ordered_at
// DESC fixes the order). They are not copied from the CLI output.
//
// A missing DSN skips the test. A skip is not a pass: the workflow that runs
// this file rejects a skip that names the DSN.

func TestManualExpectationsOnRealPostgresRowsRecordWhatWasObserved(t *testing.T) {
	const databaseName = "tei_manual_expectation_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the manual real PostgreSQL read was not run")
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
	manualRoot := filepath.Join("..", "..", "testdata", "operations-manual", "order-entry")
	binary := buildCLIForLifecycle(t)

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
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
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspace); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// The independent expected values, hand-written from the Seed.
	wantOrders := []string{"1001", "1002", "1003"}
	wantStatus := map[string]string{"1001": "draft", "1002": "draft", "1003": "draft"}
	wantTotal := map[string]string{"1001": "12500.00", "1002": "8300.00", "1003": "6200.00"}

	read := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.recent_orders",
		"-environment", "development",
		"-input", "from=2026-01-01T00:00:00Z",
		"-format", "json",
	)
	if read.code != 0 {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", read.code, read.stdout, read.stderr)
	}
	if strings.Contains(read.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Application string                       `json:"application"`
			Pattern     string                       `json:"pattern"`
			Environment string                       `json:"environment"`
			Rows        []json.RawMessage            `json:"rows"`
			PerRow      map[string]map[string]string `json:"perRow"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(read.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, read.stdout)
	}
	if !report.OK {
		t.Fatalf("the browse read did not succeed: %s", read.stdout)
	}
	if report.Result.Application != "order_entry" || report.Result.Pattern != "order_entry.recent_orders" {
		t.Fatalf("the read answered another pattern: %+v", report.Result)
	}

	observed := make([]string, 0, len(report.Result.Rows))
	for _, row := range report.Result.Rows {
		// A browse row is the persistence key the Query selected plus the
		// declared fields; the key is the order id for this pattern.
		var decoded struct {
			Key    string `json:"key"`
			Fields map[string]struct {
				Value any `json:"value"`
			} `json:"fields"`
		}
		if err := json.Unmarshal(row, &decoded); err != nil {
			t.Fatalf("cannot read a row: %v (%s)", err, string(row))
		}
		observed = append(observed, decoded.Key)
		if decoded.Fields["sales.order.status"].Value != wantStatus[decoded.Key] {
			t.Fatalf("row %s status = %v, want %s", decoded.Key,
				decoded.Fields["sales.order.status"].Value, wantStatus[decoded.Key])
		}
		if decoded.Fields["sales.order.total"].Value != wantTotal[decoded.Key] {
			t.Fatalf("row %s total = %v, want %s", decoded.Key,
				decoded.Fields["sales.order.total"].Value, wantTotal[decoded.Key])
		}
	}
	if strings.Join(observed, ",") != strings.Join(wantOrders, ",") {
		t.Fatalf("real rows = %v, want %v (the Seed and the Query's ORDER BY ordered_at DESC fix this)", observed, wantOrders)
	}

	// The manual is read as a knowledge asset. Each step's expectation is
	// compared with what this path observed: the list step is exercised, every
	// other step is explicitly recorded as not observed rather than treated as
	// satisfied.
	reading, err := opsmanual.Read(manualRoot, opsmanual.DefaultOptions())
	if err != nil {
		t.Fatalf("cannot read the manual: %v", err)
	}
	if len(reading.Manuals) != 1 {
		t.Fatalf("manuals read = %d", len(reading.Manuals))
	}
	type stepResult struct {
		StepID     string `json:"stepId"`
		Expected   string `json:"expected"`
		Observed   string `json:"observed"`
		Difference string `json:"difference,omitempty"`
	}
	results := make([]stepResult, 0, len(reading.Manuals[0].Steps))
	for _, step := range reading.Manuals[0].Steps {
		result := stepResult{StepID: step.ID, Expected: step.Expect}
		switch {
		case step.ID == "list-orders":
			result.Observed = "browse read returned the three seeded orders newest first; every row carried its status and total"
			if len(observed) != len(wantOrders) || report.Result.Rows == nil {
				result.Difference = "the list step's expectation was not met by the observed rows"
			}
		default:
			result.Observed = "not observed in this read-only browse path"
			result.Difference = "the step's expectation was not exercised; this is not a pass"
		}
		results = append(results, result)
	}
	var listResult stepResult
	for _, result := range results {
		if result.StepID == "list-orders" {
			listResult = result
		}
	}
	if listResult.Expected != "ok" || listResult.Difference != "" {
		t.Fatalf("the manual's list step vs observed behavior: %+v (all %+v)", listResult, results)
	}
	// Every other step must be recorded as not observed, with a difference
	// reason, so a reader cannot mistake silence for a satisfied expectation.
	for _, result := range results {
		if result.StepID == "list-orders" {
			continue
		}
		if !strings.Contains(result.Observed, "not observed") || result.Difference == "" {
			t.Fatalf("step %s was not recorded as unobserved with a difference: %+v", result.StepID, result)
		}
	}
	// Stable ordering makes the record readable and comparable between runs.
	sort.Slice(results, func(i, j int) bool { return results[i].StepID < results[j].StepID })
	t.Logf("manual expectation vs real PostgreSQL: %+v", results)
}
