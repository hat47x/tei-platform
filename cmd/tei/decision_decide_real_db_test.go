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

// The ordered evaluation of `tei decide` and the ordered evaluation of
// `tei view` are two entry points into the same meaning (§85). A business
// expert who reads a row from the database and types its values into
// `tei decide` must get the same answer the `tei view` path computes for that
// row. This test reads the quantity of each line of order 1001 from a real,
// disposable PostgreSQL database, runs `tei decide` with that value, and
// compares the answers with the ones the `tei view` test (§89) asserts.
//
// The expected answers are hand-written from the seed and the two tables, not
// read back from the CLI output.
//
//	order 1001 lines: quantity 2 (line 1), 0 (line 2), 5 (line 3)
//	quantity_band: 0..<4 → band 1
//	final_rate: band 1 → 10, band 2 → 20 (after quantity_band takes band)

func TestOrderedDecideOnValuesReadFromRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the ordered decision real PostgreSQL read was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != "tei_browse_read_e2e" {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != "tei_browse_read_e2e" {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspaceRoot := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspaceRoot)
	writeOrderedDecisionSources(t, workspaceRoot)

	binary := buildCLIForLifecycle(t)
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspaceRoot,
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
		content, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}

	// Read the quantity of each line of order 1001 from the database, in the
	// order the seed wrote them. The values are what a business expert would
	// type into `tei decide` after reading the row.
	rows, err := db.Query("select quantity from public.order_lines where order_id = 1001 order by order_line_id")
	if err != nil {
		t.Fatalf("cannot read the lines: %v", err)
	}
	defer rows.Close()
	var quantities []string
	for rows.Next() {
		var quantity sql.NullString
		if err := rows.Scan(&quantity); err != nil {
			t.Fatal(err)
		}
		if !quantity.Valid {
			t.Fatal("the seed does not write a null quantity; the null case is the §90 test")
		}
		quantities = append(quantities, quantity.String)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(quantities) != 3 {
		t.Fatalf("quantities = %v, want the three lines of order 1001", quantities)
	}

	// The expected answers, hand-written from the tables and the seed:
	// quantity 2 is in 0..<4, so band 1 answers 10; quantity 0 is in 0..<4,
	// so band 1 answers 10; quantity 5 is not in 0..<4, so the earlier decision
	// does not answer and the later decision is undecided.
	want := []struct {
		name    string
		outcome string
		answer  string
	}{
		{"quantity 2 is in 0..<4, so band 1 answers 10", "matched", "10"},
		{"quantity 0 is in 0..<4, so band 1 answers 10", "matched", "10"},
		{"quantity 5 is not in 0..<4, so the later decision is undecided", "undecided", ""},
	}
	for i, tc := range want {
		got := runCLIProcessWithStreams(t, binary,
			"decide", "-workspace", workspaceRoot,
			"-operator", "sales.final_rate",
			"-values", "quantity="+quantities[i],
			"-format", "json",
		)
		if got.code != 0 {
			t.Fatalf("%s: decide failed: code=%d stdout=%s stderr=%s", tc.name, got.code, got.stdout, got.stderr)
		}
		var envelope struct {
			Result struct {
				Outcome string `json:"outcome"`
				Answer  string `json:"answer"`
				Row     int    `json:"row"`
			} `json:"result"`
		}

		trimmed := strings.TrimSpace(got.stdout)
		if err := json.Unmarshal([]byte(trimmed), &envelope); err != nil {
			t.Fatalf("%s: cannot read the decide report: %v %s", tc.name, err, got.stdout)
		}
		if envelope.Result.Outcome != tc.outcome {
			t.Fatalf("%s: outcome=%q, want %q", tc.name, envelope.Result.Outcome, tc.outcome)
		}
		if tc.outcome == "matched" && envelope.Result.Answer != tc.answer {
			t.Fatalf("%s: answer=%q, want %q", tc.name, envelope.Result.Answer, tc.answer)
		}
		if tc.outcome == "undecided" && envelope.Result.Answer != "" {
			t.Fatalf("%s: answer=%q, want no answer for an undecided record", tc.name, envelope.Result.Answer)
		}
	}

	// The batch path (§70) gives the same answers for the same values, asked as
	// a set of records rather than one at a time.
	var recordsJSON strings.Builder
	recordsJSON.WriteString("[")
	for i, q := range quantities {
		if i != 0 {
			recordsJSON.WriteString(",")
		}
		recordsJSON.WriteString(`{"quantity":"` + q + `"}`)
	}
	recordsJSON.WriteString("]")
	recordsPath := filepath.Join(t.TempDir(), "records.json")
	if err := os.WriteFile(recordsPath, []byte(recordsJSON.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	batch := runCLIProcessWithStreams(t, binary,
		"decide", "-workspace", workspaceRoot,
		"-operator", "sales.final_rate",
		"-records", recordsPath,
		"-format", "json",
	)
	if batch.code != 0 {
		t.Fatalf("the batch decide failed: code=%d stdout=%s stderr=%s", batch.code, batch.stdout, batch.stderr)
	}
	var batchEnvelope struct {
		Result struct {
			Records []struct {
				Index   int    `json:"index"`
				Outcome string `json:"outcome"`
				Answer  string `json:"answer"`
			} `json:"records"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(batch.stdout), &batchEnvelope); err != nil {
		t.Fatalf("cannot read the batch report: %v %s", err, batch.stdout)
	}
	if len(batchEnvelope.Result.Records) != 3 {
		t.Fatalf("batch records = %d, want 3", len(batchEnvelope.Result.Records))
	}
	for i, tc := range want {
		got := batchEnvelope.Result.Records[i]
		if got.Index != i {
			t.Fatalf("%s: batch index = %d, want %d", tc.name, got.Index, i)
		}
		if got.Outcome != tc.outcome {
			t.Fatalf("%s: batch outcome=%q, want %q", tc.name, got.Outcome, tc.outcome)
		}
		if tc.outcome == "matched" && got.Answer != tc.answer {
			t.Fatalf("%s: batch answer=%q, want %q", tc.name, got.Answer, tc.answer)
		}
	}
}

var _ = strings.Contains
