package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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

// The observation routes below were chosen for these exact fixture steps.
// Changing a target, action kind or expectation requires reconsidering the
// evidence mapping, not reusing a successful observation by step ID alone.
func checkManualObservationFixture(reading opsmanual.Reading) error {
	if len(reading.Diagnostics) != 0 || len(reading.Manuals) != 1 {
		return fmt.Errorf("manual fixture: want one manual without diagnostics, got %d manuals and %d diagnostics", len(reading.Manuals), len(reading.Diagnostics))
	}
	manual := reading.Manuals[0]
	if manual.ID != "order-entry-operations" || manual.Application != "order_entry" {
		return fmt.Errorf("manual fixture: unexpected identity %q / %q", manual.ID, manual.Application)
	}
	type stepContract struct {
		id, procedure, action, expect string
	}
	want := []stepContract{
		{"receive", "受注の受付", "operation:order_entry.create.sales.order", "ok"},
		{"cancel", "受注の受付", "operation:order_entry.update.sales.order", "ok"},
		{"read-order", "受注の照会", "operation:order_entry.read.sales.order", "ok"},
		{"list-orders", "受注の照会", "operation:order_entry.list.sales.order", "ok"},
		{"browse-orders", "受注の照会", "query:order_entry.recent_orders", "-"},
		{"check-quantity", "受注の照会", "rule:sales.order_line.quantity_positive", "-"},
		{"cancel-after-close", "取消と帳票", "operation:order_entry.update.sales.order", "outcome:completed"},
		{"print-slip", "取消と帳票", "manual:print-order-slip", "-"},
		{"submit-order", "取消と帳票", "operation:order_entry.submit.sales.order", "ok"},
		{"typo-rule", "取消と帳票", "rule:sales.order_line.line_nuber_positive", "-"},
		{"typo-query", "取消と帳票", "query:order_entry.recent_order", "-"},
	}
	if len(manual.Steps) != len(want) {
		return fmt.Errorf("manual fixture: got %d steps, want %d", len(manual.Steps), len(want))
	}
	for i, step := range manual.Steps {
		got := stepContract{step.ID, step.Procedure, step.Action.String(), step.Expect}
		if got != want[i] || step.Line <= 0 {
			return fmt.Errorf("manual fixture step %d: got %+v at line %d, want %+v", i+1, got, step.Line, want[i])
		}
	}
	return nil
}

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
	reading, err := opsmanual.Read(manualRoot, opsmanual.DefaultOptions())
	if err != nil {
		t.Fatalf("cannot read the manual: %v", err)
	}
	if err := checkManualObservationFixture(reading); err != nil {
		t.Fatalf("reconsider the fixture observation mapping before executing the CLI: %v", err)
	}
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

	// The read-order step opens one order by number. The application's declared
	// route for that observation is the order's header-detail read
	// (order_entry.order_lines): the record pattern order_entry.order_record
	// declares data but no query, so a record-pattern row read has no route
	// through -environment. The independent expectations are hand-written from
	// seed.sql: order 1001 has lines 1 (A-100, qty 2), 2 (B-200, qty 0) and
	// 3 (C-300, qty 5), and the Seed deliberately repeats line_number 2, so
	// the Workspace's per-relation uniqueness rule answers not-satisfied.
	recordRead := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "order_entry",
		"-pattern", "order_entry.order_lines",
		"-environment", "development",
		"-input", "order_id=1001",
		"-format", "json",
	)
	if recordRead.code != 0 {
		t.Fatalf("order read failed: code=%d stdout=%s stderr=%s", recordRead.code, recordRead.stdout, recordRead.stderr)
	}
	if strings.Contains(recordRead.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	var orderRead struct {
		OK     bool `json:"ok"`
		Result struct {
			Pattern     string                       `json:"pattern"`
			Coverage    string                       `json:"coverage"`
			Rows        []json.RawMessage            `json:"rows"`
			PerRow      map[string]map[string]string `json:"perRow"`
			PerRelation map[string]string            `json:"perRelation"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(recordRead.stdout), &orderRead); err != nil {
		t.Fatalf("invalid order-read JSON: %v (%s)", err, recordRead.stdout)
	}
	if !orderRead.OK {
		t.Fatalf("the order read did not succeed: %s", recordRead.stdout)
	}
	if orderRead.Result.Pattern != "order_entry.order_lines" || orderRead.Result.Coverage != "complete" {
		t.Fatalf("the order read answered another pattern or coverage: %+v", orderRead.Result)
	}
	// fieldText renders a JSON cell value the way the Seed states it, so the
	// comparison does not depend on how the CLI spells numbers.
	fieldText := func(v any) string {
		switch n := v.(type) {
		case nil:
			return "<null>"
		case string:
			return n
		case float64:
			return strconv.FormatFloat(n, 'f', -1, 64)
		case json.Number:
			return string(n)
		default:
			return fmt.Sprintf("%v", n)
		}
	}
	wantLineItems := map[string]string{"1": "A-100", "2": "B-200", "3": "C-300"}
	wantLineQty := map[string]string{"1": "2", "2": "0", "3": "5"}
	wantLineNo := map[string]string{"1": "1", "2": "2", "3": "2"}
	wantQtyRule := map[string]string{"1": "satisfied", "2": "not-satisfied", "3": "satisfied"}
	lineKeys := make([]string, 0, len(orderRead.Result.Rows))
	for _, row := range orderRead.Result.Rows {
		var decoded struct {
			Key    string `json:"key"`
			Fields map[string]struct {
				Value any `json:"value"`
			} `json:"fields"`
		}
		if err := json.Unmarshal(row, &decoded); err != nil {
			t.Fatalf("cannot read an order row: %v (%s)", err, string(row))
		}
		lineKeys = append(lineKeys, decoded.Key)
		if decoded.Fields["sales.order_line.item_code"].Value != wantLineItems[decoded.Key] {
			t.Fatalf("line %s item_code = %v, want %s", decoded.Key,
				decoded.Fields["sales.order_line.item_code"].Value, wantLineItems[decoded.Key])
		}
		if fieldText(decoded.Fields["sales.order_line.quantity"].Value) != wantLineQty[decoded.Key] {
			t.Fatalf("line %s quantity = %v, want %s", decoded.Key,
				decoded.Fields["sales.order_line.quantity"].Value, wantLineQty[decoded.Key])
		}
		if fieldText(decoded.Fields["sales.order_line.line_number"].Value) != wantLineNo[decoded.Key] {
			t.Fatalf("line %s line_number = %v, want %s", decoded.Key,
				decoded.Fields["sales.order_line.line_number"].Value, wantLineNo[decoded.Key])
		}
	}
	sort.Strings(lineKeys)
	if strings.Join(lineKeys, ",") != "1,2,3" {
		t.Fatalf("order 1001 lines = %v, want 1,2,3 (the Seed fixes this)", lineKeys)
	}
	for _, lineKey := range lineKeys {
		if got := orderRead.Result.PerRow[lineKey]["sales.order_line.quantity_positive"]; got != wantQtyRule[lineKey] {
			t.Fatalf("quantity_positive for line %s = %q, want %q (the Seed's quantity fixes this)", lineKey, got, wantQtyRule[lineKey])
		}
	}
	if got := orderRead.Result.PerRelation["sales.order.lines.line_number_unique"]; got != "not-satisfied" {
		t.Fatalf("line_number_unique = %q, want not-satisfied (the Seed deliberately repeats line_number 2)", got)
	}

	// Only the prechecked fixture tuples can be associated with these reads.
	// A test PASS is not a PASS of every manual expectation.
	type stepResult struct {
		StepID     string `json:"stepId"`
		Procedure  string `json:"procedure"`
		Action     string `json:"action"`
		Line       int    `json:"line"`
		Expected   string `json:"expected"`
		Observed   string `json:"observed"`
		Difference string `json:"difference,omitempty"`
	}
	results := make([]stepResult, 0, len(reading.Manuals[0].Steps))
	for _, step := range reading.Manuals[0].Steps {
		result := stepResult{
			StepID: step.ID, Procedure: step.Procedure, Action: step.Action.String(),
			Line: step.Line, Expected: step.Expect,
		}
		switch {
		case step.ID == "list-orders":
			result.Observed = "browse read returned the three seeded orders newest first; every row carried its status and total"
			if len(observed) != len(wantOrders) || report.Result.Rows == nil {
				result.Difference = "the list step's expectation was not met by the observed rows"
			}
		case step.ID == "browse-orders":
			// The step names the query the browse read literally ran; it
			// carries no expectation ("-"), so the record states the
			// observation without a pass claim.
			result.Observed = "the named query's pattern (order_entry.recent_orders) was read against the real database and returned the three seeded orders newest first"
		case step.ID == "read-order":
			// The step's expectation (open one order by number) is observed in
			// the scope the application declares for it: the order's
			// header-detail read. The order's own record fields have no
			// row-read route, and that limit stays in the record.
			result.Observed = "opened order 1001 by number through the order's header-detail read (order_entry.order_lines): the three seeded lines with complete coverage; the order's own record fields have no row-read route"
			result.Difference = "the parent record fields were not observed; complete line coverage is not complete observation of the manual step"
		case step.ID == "check-quantity":
			// The step names the rule and carries no expectation ("-"), so the
			// observation records the rule's answers on real rows without
			// calling them a pass or a defect.
			result.Observed = "the named rule sales.order_line.quantity_positive was answered on the opened order's real rows: line 2 not-satisfied (quantity 0), lines 1 and 3 satisfied; the Workspace's per-relation line_number_unique also answered not-satisfied, a fact the manual does not name"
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
	// The observed steps must carry a scoped observation, and every other step
	// must be recorded as not observed, with a difference reason, so a reader
	// cannot mistake silence for a satisfied expectation.
	observedSteps := map[string]bool{"list-orders": true, "browse-orders": true, "read-order": true, "check-quantity": true}
	for _, result := range results {
		if observedSteps[result.StepID] {
			if result.Observed == "" {
				t.Fatalf("observed step %s carries no observation: %+v", result.StepID, result)
			}
			continue
		}
		if !strings.Contains(result.Observed, "not observed") || result.Difference == "" {
			t.Fatalf("step %s was not recorded as unobserved with a difference: %+v", result.StepID, result)
		}
	}
	// Stable ordering makes the record readable and comparable between runs.
	sort.Slice(results, func(i, j int) bool { return results[i].StepID < results[j].StepID })
	t.Logf("manual expectation vs real PostgreSQL: %+v", results)
	record, err := json.Marshal(struct {
		Manual         string       `json:"manual"`
		ManualRevision string       `json:"manualRevision"`
		ArtifactDigest string       `json:"artifactDigest"`
		Results        []stepResult `json:"results"`
	}{
		Manual: reading.Manuals[0].ID, ManualRevision: reading.Revision,
		ArtifactDigest: reading.Manuals[0].Digest, Results: results,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("manual-observation-json: %s", record)
}

func TestManualObservationFixtureRejectsChangedEvidenceBinding(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "operations-manual", "order-entry")
	read := func(t *testing.T) opsmanual.Reading {
		t.Helper()
		reading, err := opsmanual.Read(root, opsmanual.DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		return reading
	}
	if err := checkManualObservationFixture(read(t)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*opsmanual.Manual)
	}{
		{"different application", func(m *opsmanual.Manual) { m.Application = "another_app" }},
		{"different action", func(m *opsmanual.Manual) { m.Steps[3].Action = m.Steps[2].Action }},
		{"different expectation", func(m *opsmanual.Manual) { m.Steps[3].Expect = "-" }},
		{"different procedure", func(m *opsmanual.Manual) { m.Steps[3].Procedure = "取消と帳票" }},
		{"missing step", func(m *opsmanual.Manual) { m.Steps = m.Steps[:10] }},
		{"duplicate step", func(m *opsmanual.Manual) { m.Steps[4] = m.Steps[3] }},
		{"missing source position", func(m *opsmanual.Manual) { m.Steps[3].Line = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reading := read(t)
			tc.change(&reading.Manuals[0])
			if err := checkManualObservationFixture(reading); err == nil {
				t.Fatal("changed fixture reused the old observation mapping")
			}
		})
	}
}
