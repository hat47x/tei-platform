package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Derived plan (b): the coverage claim for `covers sales.order.lines` and the
// row check's judgement of the relation's own rows consume the SAME declared
// relation storage. The coverage half (the executed query matched against the
// declared storage) is accepted in main on the reference workspace; this test
// pins the row-check half through the CLI, on the same shipped declarations:
// `-persist` of the reference database directory now reads the declarations
// from their subdirectories, attaches the relation storage to the mapping, and
// the row check reads the relation's own rows from the real table. A pair
// pointing at a parent the source does not have is violated, naming the row.
func TestTheReferenceWorkspaceRelationStorageJudgesTheRelationsOwnRows(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ADOPTION_EXAMPLE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADOPTION_EXAMPLE_PG_DSN unset")
	}
	if os.Getenv("TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the reference tables without the explicit disposable "+
			"database confirmation (want TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test file")
	}
	referenceRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "reference", "workspace"))
	workspaceRoot := filepath.Join(t.TempDir(), "workspace")
	if err := os.CopyFS(workspaceRoot, os.DirFS(referenceRoot)); err != nil {
		t.Fatalf("copy the reference workspace: %v", err)
	}
	persistRoot := filepath.Join(workspaceRoot, "databases", "sales-core")

	binary := buildCLIForLifecycle(t)
	run := func(t *testing.T, args ...string) (int, string) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Env = os.Environ()
		var stdout, stderr strings.Builder
		command.Stdout, command.Stderr = &stdout, &stderr
		runErr := command.Run()
		code := 0
		if runErr != nil {
			exit, isExit := runErr.(*exec.ExitError)
			if !isExit {
				t.Fatalf("run %v: %v", args, runErr)
			}
			code = exit.ExitCode()
		}
		return code, stdout.String() + stderr.String()
	}

	code, out := run(t, "desired-schema", "-workspace", workspaceRoot,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql")
	if code != 0 {
		t.Fatalf("desired-schema failed: code=%d out=%s", code, out)
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	for _, table := range []string{"public.order_lines", "public.orders", "public.customers"} {
		exec("drop table if exists " + table + " cascade")
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.order_lines", "public.orders", "public.customers"} {
			_, _ = db.ExecContext(context.Background(), "drop table if exists "+table+" cascade")
		}
	})
	for _, statement := range strings.Split(out, ";\n") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		exec(statement + ";")
	}

	// Parent 1 with two valid lines, and one line pointing at a parent the
	// source does not have (the relation storage's table enforces nothing).
	exec(`insert into public.orders (order_id, customer_id, ordered_at, status, total_amount)
	      values (1, 7, '2026-12-01 10:00+09', 'open', 500)`)
	exec(`insert into public.order_lines (order_line_id, line_number, item_code, quantity, unit_price, shipped_on, order_id)
	      values (11, 1, 'A-1', 2, 100, null, 1), (12, 2, 'B-2', 1, 200, null, 1),
	             (13, 3, 'C-3', 3, 300, null, 9999)`)

	modelPath := filepath.Join(t.TempDir(), "reference-model.json")
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "sales-core",
  "name": "Sales core",
  "dataElements": [
    {"id": "sales.order", "name": "Order", "attributes": [
      {"id": "sales.order.order_id", "name": "Order ID", "type": "number"}
    ], "relations": [
      {"id": "sales.order.lines", "targetId": "sales.order_line", "kind": "one-to-many"}
    ]},
    {"id": "sales.order_line", "name": "Order line", "attributes": [
      {"id": "sales.order_line.order_line_id", "name": "Line ID", "type": "number"},
      {"id": "sales.order_line.line_number", "name": "Line number", "type": "number"},
      {"id": "sales.order_line.item_code", "name": "Item code", "type": "text"},
      {"id": "sales.order_line.quantity", "name": "Quantity", "type": "number"},
      {"id": "sales.order_line.unit_price", "name": "Unit price", "type": "number"}
    ]}
  ]
}`
	if err := os.WriteFile(modelPath, []byte(model), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	checkRows := func(t *testing.T) map[string]any {
		t.Helper()
		code, out := run(t, "three-element", "check-rows", "-model", modelPath,
			"-persist", persistRoot, "-rows-dsn", dsn, "-db-limit", "0")
		if code != 0 {
			t.Fatalf("check-rows failed: code=%d out=%s", code, out)
		}
		var envelope struct {
			OK     bool           `json:"ok"`
			Result map[string]any `json:"result"`
		}
		if err := json.Unmarshal([]byte(out), &envelope); err != nil {
			t.Fatalf("invalid check-rows JSON: %v (%s)", err, out)
		}
		if !envelope.OK {
			t.Fatalf("check-rows reported not ok: %s", out)
		}
		return envelope.Result
	}

	// The dangling pair is judged from the relation's own storage table.
	result := checkRows(t)
	if violated, _ := result["violated"].(float64); violated != 1 {
		t.Fatalf("violated = %v, want the dangling pair reported: %+v", result["violated"], result["described"])
	}
	named := false
	for _, line := range asStringSlice(t, result["described"]) {
		if strings.Contains(line, "declared-relation-storage-resolves") &&
			strings.Contains(line, "9999") {
			named = true
		}
	}
	if !named {
		t.Fatalf("the described lines do not name the dangling pair: %v", result["described"])
	}

	// The declaration's removal of the dangling row settles the relation: the
	// remaining pairs all point at real parents, and the obligation is satisfied.
	exec(`delete from public.order_lines where order_line_id = 13`)
	result = checkRows(t)
	if violated, _ := result["violated"].(float64); violated != 0 {
		t.Fatalf("after removing the dangling row, violated = %v: %+v", result["violated"], result["described"])
	}
	satisfied := false
	for _, line := range asStringSlice(t, result["described"]) {
		if strings.Contains(line, "declared-relation-storage-resolves") &&
			strings.Contains(line, "satisfied") {
			satisfied = true
		}
	}
	if !satisfied {
		t.Fatalf("the relation storage obligation is not satisfied after the fix: %v", result["described"])
	}
}

// asStringSlice decodes a JSON string array from the parsed envelope.
func asStringSlice(t *testing.T, value any) []string {
	t.Helper()
	items, ok := value.([]any)
	if !ok {
		t.Fatalf("not a JSON array: %v (%T)", value, value)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			t.Fatalf("not a JSON string: %v (%T)", item, item)
		}
		out = append(out, text)
	}
	return out
}
