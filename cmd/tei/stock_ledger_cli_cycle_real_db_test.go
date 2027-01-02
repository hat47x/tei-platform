package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestStockLedgerSixStageCycleThroughTheProductCLI runs the six stages of the
// SIer loop from issue #7154 on a second, independent business application
// (examples/stock-ledger), using only the shipped `tei` command and a real,
// disposable PostgreSQL database:
//
//  1. design: the Workspace copy is authored for this run (the model already
//     declares the business; this run adds a rule and a migration declaration).
//  2. inspect: `validate` accepts the copy and `view` reads the declared rows.
//  3. migrate: `db-introspect` + `plan-migration -write-version` write the
//     migration declaration, and `migration-apply` applies it to an empty DB.
//  4. generate: `target -build` lowers the rules and builds the application.
//  5. run: the generated binary's `-serve` answers over HTTP from the same DB.
//  6. change + regenerate: a new rule is authored, `validate` and `view` accept
//     it, and the regenerated application answers the new rule too. Two
//     declared comparison Operators then add an at-most and an at-least rule,
//     whose two values and answers the screen must carry as well.
//  7. the Query Source, not just the rules: changing the declared reader SQL
//     changes the generated reader and the row order the application serves.
//  8. a change that also changes the database: adding the reorder point is
//     planned as migration version 2 from the non-empty database, applied,
//     observed in information_schema, read through the declared Query, and
//     answered by a new at-least rule whose NULL limit stays undecided.
//
// The expected answers are hand-written from testdata/stock-ledger/seed.sql and
// the rule meanings; they are never copied out of a CLI result. A missing DSN
// skips the test and the skip is not a pass. The database name must be
// confirmed as disposable before any statement runs.
func TestStockLedgerSixStageCycleThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_stock_ledger_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the stock ledger CLI cycle was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	// The connection string is handed to the child in the environment where the
	// provider resolves the password, so it never appears on the command line
	// or in this test's failure output.
	argvDSN, passwordEnv := connectionWithoutPassword(t, dsn)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	reset := func() error {
		for _, object := range []string{
			"public.stock_reservations", "public.stock_counts",
			"public.stock_movements", "public.stock_items", "public.stock_warehouses",
			"public.tei_migration_history",
		} {
			if _, err := db.Exec("drop table if exists " + object + " cascade"); err != nil {
				return fmt.Errorf("reset %s: %w", object, err)
			}
		}
		// The migration plan is built from the observed database. Any remaining
		// user table would enter the plan and could turn a statement into a
		// DROP, so the empty starting schema is required before plan-migration.
		var tables int
		if err := db.QueryRow("select count(*) from information_schema.tables where table_schema = 'public'").Scan(&tables); err != nil {
			return fmt.Errorf("confirm the empty starting schema: %w", err)
		}
		if tables != 0 {
			return fmt.Errorf("the disposable database is not empty: %d tables remain in public", tables)
		}
		return nil
	}
	if err := reset(); err != nil {
		t.Fatalf("cannot prepare the disposable database: %v", err)
	}
	t.Cleanup(func() {
		if err := reset(); err != nil {
			t.Errorf("cannot clean the disposable database: %v", err)
		}
	})

	repository := filepath.Join("..", "..")
	fixtures := filepath.Join(repository, "testdata", "stock-ledger")
	cli := buildCLIForLifecycle(t)

	// Stage 1 (design): only the copy may be edited. The repository's example
	// Workspace is never modified, so the CI worktree stays clean.
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := copyTree(filepath.Join(repository, "examples", "stock-ledger"), workspace); err != nil {
		t.Fatalf("cannot copy the stock ledger Workspace: %v", err)
	}
	if err := writeFile(filepath.Join(workspace, "environments", "development", "environment.tei"),
		environmentWithMigrationCredential); err != nil {
		t.Fatalf("cannot declare the migration credential resource: %v", err)
	}

	t.Run("inspect accepts the authored Workspace", func(t *testing.T) {
		validated := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace)
		if validated.code != 0 {
			t.Fatalf("validate failed: code=%d stdout=%s stderr=%s", validated.code, validated.stdout, validated.stderr)
		}
		if !strings.Contains(validated.stdout, "ok") {
			t.Fatalf("validate did not report ok: %s%s", validated.stdout, validated.stderr)
		}
	})

	t.Run("migrate creates the schema from the declared migration", func(t *testing.T) {
		version := "20261213_001"
		observed := filepath.Join(t.TempDir(), "observed.json")
		// The connection string is handed to the child in the environment where
		// the provider resolves the password, so it never appears on the
		// command line or in this test's failure output.
		introspected := runCLIWithEnv(t, cli, passwordEnv,
			"db-introspect", "-provider", "postgres", "-dsn", argvDSN,
			"-database", "stock_core", "-snapshot-out", observed,
		)
		if introspected.code != 0 {
			t.Fatalf("db-introspect failed: code=%d stdout=%s stderr=%s", introspected.code, introspected.stdout, introspected.stderr)
		}
		planned := runCLIWithEnv(t, cli, nil,
			"plan-migration", "-workspace", workspace,
			"-database", "stock_core", "-provider", "postgres",
			"-actual", observed, "-version", version, "-write-version",
		)
		if planned.code != 0 {
			t.Fatalf("plan-migration failed: code=%d stdout=%s stderr=%s", planned.code, planned.stdout, planned.stderr)
		}
		declaration := filepath.Join(workspace, "databases", "stock-core", "migrations", version, "migration.tei")
		if _, err := os.Stat(declaration); err != nil {
			t.Fatalf("plan-migration -write-version wrote no migration declaration: %v", err)
		}
		// The plan from an empty observation is additive, but the provider
		// classifies ALTER statements as destructive; the statement list is
		// inspected before the ID is allowed, exactly as the command requires.
		credential := []string{"TEI_DATABASE_CREDENTIAL=" + dsn}
		dryRun := runCLIWithEnv(t, cli, credential,
			"migration-apply", "-workspace", workspace,
			"-version", version, "-instance", "stock_core.dev",
			"-allow-destructive", version,
		)
		if dryRun.code != 0 {
			t.Fatalf("the migration dry run failed: code=%d stdout=%s stderr=%s", dryRun.code, dryRun.stdout, dryRun.stderr)
		}
		var dryReport struct {
			OK     bool `json:"ok"`
			Result struct {
				Statements []string `json:"statements"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(dryRun.stdout), &dryReport); err != nil {
			t.Fatalf("the migration dry run did not answer JSON: %v (%s)", err, dryRun.stdout)
		}
		if !dryReport.OK || len(dryReport.Result.Statements) == 0 {
			t.Fatalf("the migration dry run planned no statements: %s", dryRun.stdout)
		}
		// The test authorizes the statements before the ID is allowed: every
		// planned statement must create or alter one of the five declared
		// tables, and none may remove or overwrite data. The provider's own
		// classification is coarser (it flags every ALTER), which is why the
		// statement text is read here instead of trusted.
		for _, statement := range dryReport.Result.Statements {
			upper := strings.ToUpper(statement)
			for _, forbidden := range []string{"DROP ", "TRUNCATE ", "DELETE ", "UPDATE "} {
				if strings.Contains(upper, forbidden) {
					t.Fatalf("the planned migration carries a statement that removes or overwrites data (%s):\n%s", strings.TrimSpace(forbidden), statement)
				}
			}
			if !strings.Contains(upper, "CREATE TABLE") && !strings.Contains(upper, "ADD COLUMN") &&
				!strings.Contains(upper, "ADD PRIMARY KEY") && !strings.Contains(upper, "ADD CONSTRAINT") {
				t.Fatalf("the planned migration carries a statement outside the declared additive set:\n%s", statement)
			}
		}
		// The dry run must not create anything: the tables the plan names are
		// still absent when the apply has not run yet.
		var created int
		if err := db.QueryRow("select count(*) from information_schema.tables where table_schema = 'public' and table_name in ('stock_items','stock_warehouses','stock_movements','stock_counts','stock_reservations')").Scan(&created); err != nil {
			t.Fatalf("cannot observe the database after the dry run: %v", err)
		}
		if created != 0 {
			t.Fatalf("the dry run created %d of the five declared tables", created)
		}
		applied := runCLIWithEnv(t, cli, credential,
			"migration-apply", "-workspace", workspace,
			"-version", version, "-instance", "stock_core.dev",
			"-allow-destructive", version, "-apply",
		)
		if applied.code != 0 {
			t.Fatalf("migration-apply failed: code=%d stdout=%s stderr=%s", applied.code, applied.stdout, applied.stderr)
		}
		var appliedReport struct {
			OK     bool `json:"ok"`
			Result struct {
				Applied bool `json:"applied"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(applied.stdout), &appliedReport); err != nil {
			t.Fatalf("migration-apply did not answer JSON: %v (%s)", err, applied.stdout)
		}
		if !appliedReport.OK || !appliedReport.Result.Applied {
			t.Fatalf("migration-apply did not apply the declaration: %s", applied.stdout)
		}
		// An independent observation of the database, not the command's report:
		// the five declared tables exist and the history records the version.
		var tables int
		if err := db.QueryRow("select count(*) from information_schema.tables where table_schema = 'public' and table_name in ('stock_items','stock_warehouses','stock_movements','stock_counts','stock_reservations')").Scan(&tables); err != nil {
			t.Fatalf("cannot observe the migrated schema: %v", err)
		}
		if tables != 5 {
			t.Fatalf("the migrated schema has %d of the five declared tables", tables)
		}
		var history int
		if err := db.QueryRow("select count(*) from public.tei_migration_history where id = $1", version).Scan(&history); err != nil {
			t.Fatalf("cannot read the migration history: %v", err)
		}
		if history != 1 {
			t.Fatalf("the migration history holds %d rows for %s", history, version)
		}
	})

	// The Seed is the test's input, not the development path: it is inserted
	// directly so the rows the rules read are the independently known ones.
	seed, err := os.ReadFile(filepath.Join(fixtures, "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatalf("cannot seed the stock ledger: %v", err)
	}

	t.Run("inspect reads the declared rows from the migrated database", func(t *testing.T) {
		view := runCLIWithEnv(t, cli, nil,
			"view", "-workspace", workspace,
			"-application", "stock_ledger",
			"-pattern", "stock_ledger.warehouse_stock",
			"-environment", "development",
			"-input", "warehouse_id=1", "-format", "json",
		)
		if view.code != 0 {
			t.Fatalf("view failed: code=%d stdout=%s stderr=%s", view.code, view.stdout, view.stderr)
		}
		report := decodeView(t, view.stdout)
		if !report.OK || report.Result.Coverage != "complete" {
			t.Fatalf("the read was not complete: %s", view.stdout)
		}
		if len(report.Result.Rows) != 3 {
			t.Fatalf("warehouse 1 returned %d rows, the Seed holds 3", len(report.Result.Rows))
		}
		// Hand-written from the Seed: SKU-A 120, SKU-B 0, SKU-C -15 (ORDER BY sku).
		want := map[string]string{"11": "satisfied", "12": "satisfied", "13": "not-satisfied"}
		for key, answer := range want {
			if got := report.Result.PerRow[key]["stock.stock_item.on_hand_non_negative"]; got != answer {
				t.Fatalf("stock item %s on_hand_non_negative=%q, expected %q", key, got, answer)
			}
		}
		// The Seed has one SKU per warehouse, so the relation-wide claim holds.
		if got := report.Result.PerRelation["stock.warehouse.stock.sku_unique"]; got != "satisfied" {
			t.Fatalf("sku_unique=%q, expected satisfied", got)
		}
	})

	// Stage 4 (generate) and stage 5 (run): the generated binary, not a tools/
	// executable, serves the same rows and answers.
	first := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "first"), "example.com/stockcycle",
		"stock.stock_item.on_hand_non_negative")
	firstServer := startGeneratedServer(t, first.binary, dsn)
	firstAnswers := decodeReadAnswers(t, firstServer.get(t, "/read?warehouse_id=1"))
	// The hand-written expectation of the one lowered rule, in SKU order.
	wantFirst := []map[string]string{
		{"stock.stock_item.on_hand_non_negative": "satisfied"},
		{"stock.stock_item.on_hand_non_negative": "satisfied"},
		{"stock.stock_item.on_hand_non_negative": "not-satisfied"},
	}
	if !reflect.DeepEqual(firstAnswers, wantFirst) {
		t.Fatalf("the generated answers are %v, hand-written %v", firstAnswers, wantFirst)
	}
	// The screen must show the row values and the answers in their own cells,
	// not merely mention the rule: a swapped answer cell would pass a name-only
	// check.
	firstPage := firstServer.get(t, "/?warehouse_id=1")
	if !strings.Contains(firstPage, "coverage: complete") {
		t.Fatalf("the declared, matched reader did not qualify its read as complete:\n%s", firstPage)
	}
	if !strings.Contains(firstPage, "public.stock_items") {
		t.Fatalf("the complete coverage does not say which table the SQL was matched to:\n%s", firstPage)
	}
	if !strings.Contains(firstPage, "does not claim") {
		t.Fatalf("the screen does not leave the open claims open:\n%s", firstPage)
	}
	firstHeaders, firstRows := screenTable(t, firstPage)
	if !reflect.DeepEqual(firstHeaders, []string{
		"stock.stock_item.stock_item_id", "row number", "stock.stock_item.on_hand", "stock.stock_item.on_hand_non_negative",
	}) {
		t.Fatalf("the first screen's columns are %v", firstHeaders)
	}
	if !reflect.DeepEqual(firstRows, [][]string{
		{"11", "1", "120", "satisfied"},
		{"12", "2", "0", "satisfied"},
		{"13", "3", "-15", "not-satisfied"},
	}) {
		t.Fatalf("the first screen's rows are %v", firstRows)
	}
	// The runtime check must keep a row-level-security table partial even when
	// this session can still read its rows: the generated reader cannot claim
	// that every relation row was read. The flag is set and cleared around one
	// request; the owner bypasses RLS, so the rows stay visible, but the
	// coverage must not.
	if _, err := db.Exec("alter table public.stock_items enable row level security"); err != nil {
		t.Fatalf("cannot enable row level security for the runtime coverage check: %v", err)
	}
	rlsPage := firstServer.get(t, "/?warehouse_id=1")
	if _, err := db.Exec("alter table public.stock_items disable row level security"); err != nil {
		t.Fatalf("cannot disable row level security after the runtime coverage check: %v", err)
	}
	if !strings.Contains(rlsPage, "coverage: partial") {
		t.Fatalf("a row-level-security table was still qualified complete:\n%s", rlsPage)
	}
	if !strings.Contains(rlsPage, "row-level security") {
		t.Fatalf("the partial coverage does not say why:\n%s", rlsPage)
	}
	firstServer.stop()

	// Stage 6 (change + regenerate): one rule is added to the copy, the
	// Application registers it, and both `validate` and `view` accept it before
	// the application is generated again.
	if err := writeFile(filepath.Join(workspace, "semantic", "stock", "reserved-rules.tei.md"), reservedRuleDocument); err != nil {
		t.Fatalf("cannot author the new rule: %v", err)
	}
	applicationPath := filepath.Join(workspace, "applications", "stock-ledger", "application.tei")
	application, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(application),
		"    uses validation stock.stock_item.on_hand_non_negative\n",
		"    uses validation stock.stock_item.on_hand_non_negative\n    uses validation stock.stock_item.reserved_non_negative\n", 1)
	if updated == string(application) {
		t.Fatal("the Application did not carry the registration point the change adds to")
	}
	if err := writeFile(applicationPath, updated); err != nil {
		t.Fatalf("cannot register the new rule: %v", err)
	}
	// The added rule needs a counterexample: the Seed's reserved values are all
	// non-negative. This is a test-input data change, separate from the design
	// change above, so a rule implementation that always answers satisfied is
	// caught at runtime.
	if _, err := db.Exec("update public.stock_items set reserved = -5 where stock_item_id = 12"); err != nil {
		t.Fatalf("cannot give the added rule a counterexample: %v", err)
	}

	validatedAfter := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace)
	if validatedAfter.code != 0 {
		t.Fatalf("the changed Workspace did not validate: code=%d stdout=%s stderr=%s", validatedAfter.code, validatedAfter.stdout, validatedAfter.stderr)
	}
	viewAfter := runCLIWithEnv(t, cli, nil,
		"view", "-workspace", workspace,
		"-application", "stock_ledger",
		"-pattern", "stock_ledger.warehouse_stock",
		"-environment", "development",
		"-input", "warehouse_id=1", "-format", "json",
	)
	if viewAfter.code != 0 {
		t.Fatalf("view after the change failed: code=%d stdout=%s stderr=%s", viewAfter.code, viewAfter.stdout, viewAfter.stderr)
	}
	afterReport := decodeView(t, viewAfter.stdout)
	// Stock item 12 now holds reserved = -5, so the added rule is the only one
	// whose answer changes for it; on_hand_non_negative keeps the first answer.
	wantAfterReserved := map[string]string{"11": "satisfied", "12": "not-satisfied", "13": "satisfied"}
	for key, answer := range wantAfterReserved {
		if got := afterReport.Result.PerRow[key]["stock.stock_item.reserved_non_negative"]; got != answer {
			t.Fatalf("stock item %s reserved_non_negative=%q, expected %q", key, got, answer)
		}
		if got := afterReport.Result.PerRow[key]["stock.stock_item.on_hand_non_negative"]; got != map[string]string{"11": "satisfied", "12": "satisfied", "13": "not-satisfied"}[key] {
			t.Fatalf("stock item %s on_hand_non_negative changed with the added rule: %q", key, got)
		}
	}

	second := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "second"), "example.com/stockcycle",
		"stock.stock_item.on_hand_non_negative", "stock.stock_item.reserved_non_negative")
	secondServer := startGeneratedServer(t, second.binary, dsn)
	secondAnswers := decodeReadAnswers(t, secondServer.get(t, "/read?warehouse_id=1"))
	wantSecond := []map[string]string{
		{
			"stock.stock_item.on_hand_non_negative":  "satisfied",
			"stock.stock_item.reserved_non_negative": "satisfied",
		},
		{
			"stock.stock_item.on_hand_non_negative":  "satisfied",
			"stock.stock_item.reserved_non_negative": "not-satisfied",
		},
		{
			"stock.stock_item.on_hand_non_negative":  "not-satisfied",
			"stock.stock_item.reserved_non_negative": "satisfied",
		},
	}
	if !reflect.DeepEqual(secondAnswers, wantSecond) {
		t.Fatalf("the regenerated answers are %v, hand-written %v", secondAnswers, wantSecond)
	}
	secondHeaders, secondRows := screenTable(t, secondServer.get(t, "/?warehouse_id=1"))
	if !reflect.DeepEqual(secondHeaders, []string{
		"stock.stock_item.stock_item_id", "row number", "stock.stock_item.on_hand", "stock.stock_item.reserved",
		"stock.stock_item.on_hand_non_negative", "stock.stock_item.reserved_non_negative",
	}) {
		t.Fatalf("the regenerated screen's columns are %v", secondHeaders)
	}
	// The regenerated screen must show every answer in its own rule's cell:
	// row 2 carries the only not-satisfied answer, and it is the added rule's.
	if !reflect.DeepEqual(secondRows, [][]string{
		{"11", "1", "120", "20", "satisfied", "satisfied"},
		{"12", "2", "0", "-5", "satisfied", "not-satisfied"},
		{"13", "3", "-15", "0", "not-satisfied", "satisfied"},
	}) {
		t.Fatalf("the regenerated screen's rows are %v", secondRows)
	}
	secondServer.stop()

	// A business comparison, not only a sign rule: the reserved quantity is at
	// most the stock on hand. The operator and the implementation selection are
	// authored in the copy, as a user adds a declared Operator; the generated
	// screen must then answer the comparison beside the two values it reads.
	if err := writeFile(filepath.Join(workspace, "semantic", "stock", "at-most-rules.tei.md"), atMostRuleDocument); err != nil {
		t.Fatalf("cannot author the comparison rule: %v", err)
	}
	manifestPath := filepath.Join(workspace, "tei.workspace.yaml")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("cannot read the Workspace manifest: %v", err)
	}
	if !strings.Contains(string(manifest), "use: tei.number.non-negative") {
		t.Fatalf("the Workspace manifest does not carry the implementation list this step extends:\n%s", manifest)
	}
	if err := writeFile(manifestPath, string(manifest)+"  - operator: stock.at_most_on_hand\n    use: tei.number.at-most\n"); err != nil {
		t.Fatalf("cannot select the at-most implementation: %v", err)
	}
	atMostApplication, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	atMostRegistered := strings.Replace(string(atMostApplication),
		"    uses validation stock.stock_item.reserved_non_negative\n",
		"    uses validation stock.stock_item.reserved_non_negative\n    uses validation stock.stock_item.reserved_at_most_on_hand\n", 1)
	if atMostRegistered == string(atMostApplication) {
		t.Fatal("the Application did not carry the registration point the comparison rule adds to")
	}
	if err := writeFile(applicationPath, atMostRegistered); err != nil {
		t.Fatalf("cannot register the comparison rule: %v", err)
	}

	validatedAtMost := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace)
	if validatedAtMost.code != 0 {
		t.Fatalf("the Workspace with the comparison rule did not validate: code=%d stdout=%s stderr=%s", validatedAtMost.code, validatedAtMost.stdout, validatedAtMost.stderr)
	}
	viewAtMost := runCLIWithEnv(t, cli, nil,
		"view", "-workspace", workspace,
		"-application", "stock_ledger",
		"-pattern", "stock_ledger.warehouse_stock",
		"-environment", "development",
		"-input", "warehouse_id=1", "-format", "json",
	)
	if viewAtMost.code != 0 {
		t.Fatalf("view with the comparison rule failed: code=%d stdout=%s stderr=%s", viewAtMost.code, viewAtMost.stdout, viewAtMost.stderr)
	}
	atMostReport := decodeView(t, viewAtMost.stdout)
	// reserved <= on_hand, from the Seed and the test-input change: 20<=120,
	// -5<=0, 0<=-15 (the last one is the counterexample).
	wantAtMost := map[string]string{"11": "satisfied", "12": "satisfied", "13": "not-satisfied"}
	for key, answer := range wantAtMost {
		if got := atMostReport.Result.PerRow[key]["stock.stock_item.reserved_at_most_on_hand"]; got != answer {
			t.Fatalf("stock item %s reserved_at_most_on_hand=%q, expected %q", key, got, answer)
		}
	}

	atMost := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "at-most"), "example.com/stockcycle",
		"stock.stock_item.on_hand_non_negative", "stock.stock_item.reserved_non_negative",
		"stock.stock_item.reserved_at_most_on_hand")
	atMostServer := startGeneratedServer(t, atMost.binary, dsn)
	atMostAnswers := decodeReadAnswers(t, atMostServer.get(t, "/read?warehouse_id=1"))
	wantAtMostAnswers := []map[string]string{
		{
			"stock.stock_item.on_hand_non_negative":     "satisfied",
			"stock.stock_item.reserved_non_negative":    "satisfied",
			"stock.stock_item.reserved_at_most_on_hand": "satisfied",
		},
		{
			"stock.stock_item.on_hand_non_negative":     "satisfied",
			"stock.stock_item.reserved_non_negative":    "not-satisfied",
			"stock.stock_item.reserved_at_most_on_hand": "satisfied",
		},
		{
			"stock.stock_item.on_hand_non_negative":     "not-satisfied",
			"stock.stock_item.reserved_non_negative":    "satisfied",
			"stock.stock_item.reserved_at_most_on_hand": "not-satisfied",
		},
	}
	if !reflect.DeepEqual(atMostAnswers, wantAtMostAnswers) {
		t.Fatalf("the comparison rule's answers are %v, hand-written %v", atMostAnswers, wantAtMostAnswers)
	}
	atMostHeaders, atMostRows := screenTable(t, atMostServer.get(t, "/?warehouse_id=1"))
	if !reflect.DeepEqual(atMostHeaders, []string{
		"stock.stock_item.stock_item_id", "row number", "stock.stock_item.on_hand", "stock.stock_item.reserved",
		"stock.stock_item.on_hand_non_negative", "stock.stock_item.reserved_at_most_on_hand",
		"stock.stock_item.reserved_non_negative",
	}) {
		t.Fatalf("the comparison screen's columns are %v", atMostHeaders)
	}
	// Both sides of the comparison are printed as values: row 3 shows the
	// counterexample (0 is not at most -15) in the comparison rule's own cell.
	// The rule columns follow the generation's rule order (sorted by ID).
	if !reflect.DeepEqual(atMostRows, [][]string{
		{"11", "1", "120", "20", "satisfied", "satisfied", "satisfied"},
		{"12", "2", "0", "-5", "satisfied", "satisfied", "not-satisfied"},
		{"13", "3", "-15", "0", "not-satisfied", "not-satisfied", "satisfied"},
	}) {
		t.Fatalf("the comparison screen's rows are %v", atMostRows)
	}
	atMostServer.stop()

	// The other direction of the same comparison: on hand is at least the
	// reserved quantity. This is a second declared Operator with its own
	// implementation selection; the screen must carry both values and the
	// answer beside the at-most rule's.
	if err := writeFile(filepath.Join(workspace, "semantic", "stock", "at-least-rules.tei.md"), atLeastRuleDocument); err != nil {
		t.Fatalf("cannot author the at-least rule: %v", err)
	}
	atLeastManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("cannot read the Workspace manifest: %v", err)
	}
	if !strings.Contains(string(atLeastManifest), "use: tei.number.at-most") {
		t.Fatalf("the Workspace manifest does not carry the implementation list this step extends:\n%s", atLeastManifest)
	}
	if err := writeFile(manifestPath, string(atLeastManifest)+"  - operator: stock.at_least_reserved\n    use: tei.number.at-least\n"); err != nil {
		t.Fatalf("cannot select the at-least implementation: %v", err)
	}
	atLeastApplication, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	atLeastRegistered := strings.Replace(string(atLeastApplication),
		"    uses validation stock.stock_item.reserved_at_most_on_hand\n",
		"    uses validation stock.stock_item.reserved_at_most_on_hand\n    uses validation stock.stock_item.on_hand_at_least_reserved\n", 1)
	if atLeastRegistered == string(atLeastApplication) {
		t.Fatal("the Application did not carry the registration point the at-least rule adds to")
	}
	if err := writeFile(applicationPath, atLeastRegistered); err != nil {
		t.Fatalf("cannot register the at-least rule: %v", err)
	}

	validatedAtLeast := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace)
	if validatedAtLeast.code != 0 {
		t.Fatalf("the Workspace with the at-least rule did not validate: code=%d stdout=%s stderr=%s", validatedAtLeast.code, validatedAtLeast.stdout, validatedAtLeast.stderr)
	}
	viewAtLeast := runCLIWithEnv(t, cli, nil,
		"view", "-workspace", workspace,
		"-application", "stock_ledger",
		"-pattern", "stock_ledger.warehouse_stock",
		"-environment", "development",
		"-input", "warehouse_id=1", "-format", "json",
	)
	if viewAtLeast.code != 0 {
		t.Fatalf("view with the at-least rule failed: code=%d stdout=%s stderr=%s", viewAtLeast.code, viewAtLeast.stdout, viewAtLeast.stderr)
	}
	atLeastReport := decodeView(t, viewAtLeast.stdout)
	// on_hand >= reserved: 120>=20, 0>=-5, and -15>=0 is the counterexample.
	wantAtLeast := map[string]string{"11": "satisfied", "12": "satisfied", "13": "not-satisfied"}
	for key, answer := range wantAtLeast {
		if got := atLeastReport.Result.PerRow[key]["stock.stock_item.on_hand_at_least_reserved"]; got != answer {
			t.Fatalf("stock item %s on_hand_at_least_reserved=%q, expected %q", key, got, answer)
		}
	}

	atLeast := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "at-least"), "example.com/stockcycle",
		"stock.stock_item.on_hand_non_negative", "stock.stock_item.reserved_non_negative",
		"stock.stock_item.reserved_at_most_on_hand", "stock.stock_item.on_hand_at_least_reserved")
	atLeastServer := startGeneratedServer(t, atLeast.binary, dsn)
	atLeastAnswers := decodeReadAnswers(t, atLeastServer.get(t, "/read?warehouse_id=1"))
	wantAtLeastAnswers := []map[string]string{
		{
			"stock.stock_item.on_hand_non_negative":      "satisfied",
			"stock.stock_item.reserved_non_negative":     "satisfied",
			"stock.stock_item.reserved_at_most_on_hand":  "satisfied",
			"stock.stock_item.on_hand_at_least_reserved": "satisfied",
		},
		{
			"stock.stock_item.on_hand_non_negative":      "satisfied",
			"stock.stock_item.reserved_non_negative":     "not-satisfied",
			"stock.stock_item.reserved_at_most_on_hand":  "satisfied",
			"stock.stock_item.on_hand_at_least_reserved": "satisfied",
		},
		{
			"stock.stock_item.on_hand_non_negative":      "not-satisfied",
			"stock.stock_item.reserved_non_negative":     "satisfied",
			"stock.stock_item.reserved_at_most_on_hand":  "not-satisfied",
			"stock.stock_item.on_hand_at_least_reserved": "not-satisfied",
		},
	}
	if !reflect.DeepEqual(atLeastAnswers, wantAtLeastAnswers) {
		t.Fatalf("the at-least rule's answers are %v, hand-written %v", atLeastAnswers, wantAtLeastAnswers)
	}
	atLeastHeaders, atLeastRows := screenTable(t, atLeastServer.get(t, "/?warehouse_id=1"))
	// The rule columns follow the generation's rule order (sorted by ID):
	// on_hand_at_least_reserved < on_hand_non_negative < reserved_at_most_on_hand
	// < reserved_non_negative.
	if !reflect.DeepEqual(atLeastHeaders, []string{
		"stock.stock_item.stock_item_id", "row number", "stock.stock_item.on_hand", "stock.stock_item.reserved",
		"stock.stock_item.on_hand_at_least_reserved", "stock.stock_item.on_hand_non_negative",
		"stock.stock_item.reserved_at_most_on_hand", "stock.stock_item.reserved_non_negative",
	}) {
		t.Fatalf("the at-least screen's columns are %v", atLeastHeaders)
	}
	if !reflect.DeepEqual(atLeastRows, [][]string{
		{"11", "1", "120", "20", "satisfied", "satisfied", "satisfied", "satisfied"},
		{"12", "2", "0", "-5", "satisfied", "satisfied", "satisfied", "not-satisfied"},
		{"13", "3", "-15", "0", "not-satisfied", "not-satisfied", "not-satisfied", "satisfied"},
	}) {
		t.Fatalf("the at-least screen's rows are %v", atLeastRows)
	}
	atLeastServer.stop()

	// The loop's generate stage depends on the Query Source, not only on the
	// rules: changing one declared Query realization must change the generated
	// reader and the rows the served application reads.
	querySQL := filepath.Join(workspace, "databases", "stock-core", "query-realizations", "stock-item-find-by-warehouse.sql")
	querySource, err := os.ReadFile(querySQL)
	if err != nil {
		t.Fatalf("cannot read the declared Query SQL: %v", err)
	}
	if strings.Count(string(querySource), "ORDER BY sku") != 1 {
		t.Fatalf("the declared Query does not carry the one ordering clause this step changes:\n%s", querySource)
	}
	changedQuery := strings.Replace(string(querySource), "ORDER BY sku", "ORDER BY sku DESC", 1)
	if err := writeFile(querySQL, changedQuery); err != nil {
		t.Fatalf("cannot change the declared Query SQL: %v", err)
	}
	validatedQuery := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace)
	if validatedQuery.code != 0 {
		t.Fatalf("the Workspace with the changed Query did not validate: code=%d stdout=%s stderr=%s", validatedQuery.code, validatedQuery.stdout, validatedQuery.stderr)
	}

	third := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "third"), "example.com/stockcycle",
		"stock.stock_item.on_hand_non_negative", "stock.stock_item.reserved_non_negative")
	// The generated reader embeds the declared SQL, so the changed ordering
	// clause must appear in the regenerated reader and must not be in the
	// previous generation's.
	thirdReader, err := os.ReadFile(filepath.Join(third.dir, "reader.go"))
	if err != nil {
		t.Fatalf("cannot read the regenerated reader: %v", err)
	}
	secondReader, err := os.ReadFile(filepath.Join(second.dir, "reader.go"))
	if err != nil {
		t.Fatalf("cannot read the earlier reader: %v", err)
	}
	if !strings.Contains(string(thirdReader), "ORDER BY sku DESC") {
		t.Fatalf("the regenerated reader does not embed the changed Query SQL:\n%s", thirdReader)
	}
	if strings.Contains(string(secondReader), "ORDER BY sku DESC") {
		t.Fatal("the earlier reader already carries the change; the generations are not distinct")
	}
	if string(thirdReader) == string(secondReader) {
		t.Fatal("the regenerated reader is identical after the Query change")
	}
	thirdServer := startGeneratedServer(t, third.binary, dsn)
	thirdAnswers := decodeReadAnswers(t, thirdServer.get(t, "/read?warehouse_id=1"))
	// The ordering is now descending by SKU: item 13 (SKU-C), then 12, then 11.
	wantThird := make([]map[string]string, len(wantSecond))
	copy(wantThird, wantSecond)
	for left, right := 0, len(wantThird)-1; left < right; left, right = left+1, right-1 {
		wantThird[left], wantThird[right] = wantThird[right], wantThird[left]
	}
	if !reflect.DeepEqual(thirdAnswers, wantThird) {
		t.Fatalf("the answers after the Query change are %v, hand-written %v", thirdAnswers, wantThird)
	}
	thirdHeaders, thirdRows := screenTable(t, thirdServer.get(t, "/?warehouse_id=1"))
	if !reflect.DeepEqual(thirdHeaders, secondHeaders) {
		t.Fatalf("the Query change altered the screen's columns: %v", thirdHeaders)
	}
	if !reflect.DeepEqual(thirdRows, [][]string{
		{"13", "1", "-15", "0", "not-satisfied", "satisfied"},
		{"12", "2", "0", "-5", "satisfied", "not-satisfied"},
		{"11", "3", "120", "20", "satisfied", "satisfied"},
	}) {
		t.Fatalf("the screen after the Query change shows %v", thirdRows)
	}
	thirdServer.stop()

	// A business change that also changes the database: the reorder point is
	// added to the stock item (migration version 2 on a non-empty database),
	// the declared reader selects it, and a new at-least rule decides "on hand
	// is at least the reorder point". Every step below uses only the shipped
	// `tei` command and the test's own SQL for its input data.
	if err := writeFile(filepath.Join(workspace, "semantic", "stock", "reorder-rule.tei.md"), reorderRuleDocument); err != nil {
		t.Fatalf("cannot author the reorder point rule: %v", err)
	}
	modelPath := filepath.Join(workspace, "semantic", "stock", "stock.tei")
	model, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	const lastMovement = "    attribute lastMovementOn type std.date\n"
	if strings.Count(string(model), lastMovement) != 1 {
		t.Fatalf("the model does not carry the one Attribute this change extends:\n%s", model)
	}
	modelChange := strings.Replace(string(model), lastMovement,
		lastMovement+"    // 発注点。値を持たない在庫行は発注点を決めていない。\n    attribute reorderPoint type std.decimal\n", 1)
	if err := writeFile(modelPath, modelChange); err != nil {
		t.Fatalf("cannot add the reorder point Attribute: %v", err)
	}
	persistencePath := filepath.Join(workspace, "databases", "stock-core", "persistence", "stock-item.tei")
	persistence, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	const lastMovementColumn = "    column stock.stock_item.last_movement_on -> last_movement_on storage date optional\n"
	if strings.Count(string(persistence), lastMovementColumn) != 1 {
		t.Fatalf("the persistence mapping does not carry the one column this change extends:\n%s", persistence)
	}
	persistenceChange := strings.Replace(string(persistence), lastMovementColumn,
		lastMovementColumn+"    column stock.stock_item.reorder_point -> reorder_point storage decimal optional\n", 1)
	if err := writeFile(persistencePath, persistenceChange); err != nil {
		t.Fatalf("cannot add the reorder point column: %v", err)
	}
	queryPath := filepath.Join(workspace, "databases", "stock-core", "query-realizations", "stock-item-find-by-warehouse.sql")
	queryV2, err := os.ReadFile(queryPath)
	if err != nil {
		t.Fatal(err)
	}
	const reserveColumn = "    reserved\nFROM public.stock_items"
	if strings.Count(string(queryV2), reserveColumn) != 1 {
		t.Fatalf("the declared Query does not carry the one select list this change extends:\n%s", queryV2)
	}
	if err := writeFile(queryPath, strings.Replace(string(queryV2), reserveColumn, "    reserved,\n    reorder_point\nFROM public.stock_items", 1)); err != nil {
		t.Fatalf("cannot select the reorder point: %v", err)
	}
	queryRealizationPath := filepath.Join(workspace, "databases", "stock-core", "query-realizations", "stock-item-find-by-warehouse.tei")
	realization, err := os.ReadFile(queryRealizationPath)
	if err != nil {
		t.Fatal(err)
	}
	const reserveMapping = "        column reserved -> stock.stock_item.reserved\n"
	if strings.Count(string(realization), reserveMapping) != 1 {
		t.Fatalf("the Query realization does not carry the one result mapping this change extends:\n%s", realization)
	}
	if err := writeFile(queryRealizationPath, strings.Replace(string(realization), reserveMapping,
		reserveMapping+"        column reorder_point -> stock.stock_item.reorder_point\n", 1)); err != nil {
		t.Fatalf("cannot map the reorder point column: %v", err)
	}
	reorderManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reorderManifest), "use: tei.number.at-least") {
		t.Fatalf("the Workspace manifest does not carry the implementation list this step extends:\n%s", reorderManifest)
	}
	if err := writeFile(manifestPath, string(reorderManifest)+"  - operator: stock.at_least_reorder_point\n    use: tei.number.at-least\n"); err != nil {
		t.Fatalf("cannot select the reorder point implementation: %v", err)
	}
	reorderApplication, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	reorderRegistered := strings.Replace(string(reorderApplication),
		"    uses validation stock.stock_item.on_hand_at_least_reserved\n",
		"    uses validation stock.stock_item.on_hand_at_least_reserved\n    uses validation stock.stock_item.on_hand_at_least_reorder_point\n", 1)
	if reorderRegistered == string(reorderApplication) {
		t.Fatal("the Application did not carry the registration point the reorder point rule adds to")
	}
	if err := writeFile(applicationPath, reorderRegistered); err != nil {
		t.Fatalf("cannot register the reorder point rule: %v", err)
	}

	validatedReorder := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace)
	if validatedReorder.code != 0 {
		t.Fatalf("the Workspace with the reorder point did not validate: code=%d stdout=%s stderr=%s", validatedReorder.code, validatedReorder.stdout, validatedReorder.stderr)
	}

	// Version 2 is planned from the observed, non-empty database: the
	// declaration is written to Source, inspected, and applied, and the new
	// column and the history row are observed independently afterwards.
	const version2 = "20261213_002"
	observed2 := filepath.Join(t.TempDir(), "observed-2.json")
	introspected2 := runCLIWithEnv(t, cli, passwordEnv,
		"db-introspect", "-provider", "postgres", "-dsn", argvDSN,
		"-database", "stock_core", "-snapshot-out", observed2,
	)
	if introspected2.code != 0 {
		t.Fatalf("db-introspect for version 2 failed: code=%d stdout=%s stderr=%s", introspected2.code, introspected2.stdout, introspected2.stderr)
	}
	planned2 := runCLIWithEnv(t, cli, nil,
		"plan-migration", "-workspace", workspace,
		"-database", "stock_core", "-provider", "postgres",
		"-actual", observed2, "-version", version2, "-write-version",
	)
	if planned2.code != 0 {
		t.Fatalf("plan-migration for version 2 failed: code=%d stdout=%s stderr=%s", planned2.code, planned2.stdout, planned2.stderr)
	}
	declaration2 := filepath.Join(workspace, "databases", "stock-core", "migrations", version2, "migration.tei")
	if _, err := os.Stat(declaration2); err != nil {
		t.Fatalf("plan-migration -write-version wrote no version 2 declaration: %v", err)
	}
	credential2 := []string{"TEI_DATABASE_CREDENTIAL=" + dsn}
	dryRun2 := runCLIWithEnv(t, cli, credential2,
		"migration-apply", "-workspace", workspace,
		"-version", version2, "-instance", "stock_core.dev",
		"-allow-destructive", version2,
	)
	if dryRun2.code != 0 {
		t.Fatalf("the version 2 dry run failed: code=%d stdout=%s stderr=%s", dryRun2.code, dryRun2.stdout, dryRun2.stderr)
	}
	var dryReport2 struct {
		OK     bool `json:"ok"`
		Result struct {
			Statements []string `json:"statements"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(dryRun2.stdout), &dryReport2); err != nil {
		t.Fatalf("the version 2 dry run did not answer JSON: %v (%s)", err, dryRun2.stdout)
	}
	if !dryReport2.OK || len(dryReport2.Result.Statements) != 1 ||
		!strings.Contains(strings.ToUpper(dryReport2.Result.Statements[0]), "ADD COLUMN") ||
		!strings.Contains(dryReport2.Result.Statements[0], "reorder_point") {
		t.Fatalf("the version 2 plan is not the one additive statement this change expected: %s", dryRun2.stdout)
	}
	if strings.Contains(strings.ToUpper(dryReport2.Result.Statements[0]), "DROP ") {
		t.Fatalf("the version 2 plan removes data: %s", dryRun2.stdout)
	}
	applied2 := runCLIWithEnv(t, cli, credential2,
		"migration-apply", "-workspace", workspace,
		"-version", version2, "-instance", "stock_core.dev",
		"-allow-destructive", version2, "-apply",
	)
	if applied2.code != 0 {
		t.Fatalf("migration-apply for version 2 failed: code=%d stdout=%s stderr=%s", applied2.code, applied2.stdout, applied2.stderr)
	}
	var appliedReport2 struct {
		OK     bool `json:"ok"`
		Result struct {
			Applied bool `json:"applied"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(applied2.stdout), &appliedReport2); err != nil {
		t.Fatalf("migration-apply for version 2 did not answer JSON: %v (%s)", err, applied2.stdout)
	}
	if !appliedReport2.OK || !appliedReport2.Result.Applied {
		t.Fatalf("migration-apply did not apply version 2: %s", applied2.stdout)
	}
	var nullable, dataType string
	if err := db.QueryRow("select is_nullable, data_type from information_schema.columns where table_schema='public' and table_name='stock_items' and column_name='reorder_point'").Scan(&nullable, &dataType); err != nil {
		t.Fatalf("version 2 did not create the reorder_point column: %v", err)
	}
	if nullable != "YES" || dataType != "numeric" {
		t.Fatalf("the reorder_point column is nullable=%q type=%q, expected a nullable numeric", nullable, dataType)
	}
	var history2 int
	if err := db.QueryRow("select count(*) from public.tei_migration_history where id in ('20261213_001','20261213_002')").Scan(&history2); err != nil {
		t.Fatalf("cannot read the migration history after version 2: %v", err)
	}
	if history2 != 2 {
		t.Fatalf("the migration history holds %d of the two applied versions", history2)
	}

	// The reorder points are test input, like the reserved value above.
	if _, err := db.Exec("update public.stock_items set reorder_point = 10 where stock_item_id = 11"); err != nil {
		t.Fatalf("cannot give stock item 11 a reorder point: %v", err)
	}
	if _, err := db.Exec("update public.stock_items set reorder_point = -20 where stock_item_id = 13"); err != nil {
		t.Fatalf("cannot give stock item 13 a reorder point: %v", err)
	}

	viewReorder := runCLIWithEnv(t, cli, nil,
		"view", "-workspace", workspace,
		"-application", "stock_ledger",
		"-pattern", "stock_ledger.warehouse_stock",
		"-environment", "development",
		"-input", "warehouse_id=1", "-format", "json",
	)
	if viewReorder.code != 0 {
		t.Fatalf("view with the reorder point failed: code=%d stdout=%s stderr=%s", viewReorder.code, viewReorder.stdout, viewReorder.stderr)
	}
	reorderReport := decodeView(t, viewReorder.stdout)
	// 120 >= 10, 0 >= NULL is undecidable, -15 >= -20 holds.
	wantReorder := map[string]string{"11": "satisfied", "12": "undecided", "13": "satisfied"}
	for key, answer := range wantReorder {
		if got := reorderReport.Result.PerRow[key]["stock.stock_item.on_hand_at_least_reorder_point"]; got != answer {
			t.Fatalf("stock item %s on_hand_at_least_reorder_point=%q, expected %q", key, got, answer)
		}
	}
	// The undecided row states why, and the sentence names the attribute the
	// comparison could not read. Item 12 holds NULL for reorder_point, which is
	// a value that is absent rather than one that was never fetched.
	const wantReorderReason = "value-null (attribute stock.stock_item.reorder_point)"
	if got := reorderReport.Result.PerRowUndecided["12"]["stock.stock_item.on_hand_at_least_reorder_point"]; got != wantReorderReason {
		t.Fatalf("the view's row reason is %q, expected %q", got, wantReorderReason)
	}

	reorder := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "reorder"), "example.com/stockcycle",
		"stock.stock_item.on_hand_non_negative", "stock.stock_item.on_hand_at_least_reorder_point")
	reorderServer := startGeneratedServer(t, reorder.binary, dsn)
	reorderAnswers := decodeReadAnswers(t, reorderServer.get(t, "/read?warehouse_id=1"))
	// The Query is still ordered descending by SKU: item 13, then 12, then 11.
	wantReorderAnswers := []map[string]string{
		{
			"stock.stock_item.on_hand_non_negative":           "not-satisfied",
			"stock.stock_item.on_hand_at_least_reorder_point": "satisfied",
		},
		{
			"stock.stock_item.on_hand_non_negative":           "satisfied",
			"stock.stock_item.on_hand_at_least_reorder_point": "undecided",
		},
		{
			"stock.stock_item.on_hand_non_negative":           "satisfied",
			"stock.stock_item.on_hand_at_least_reorder_point": "satisfied",
		},
	}
	if !reflect.DeepEqual(reorderAnswers, wantReorderAnswers) {
		t.Fatalf("the reorder point answers are %v, hand-written %v", reorderAnswers, wantReorderAnswers)
	}
	// The generated application reports the same reason for the same row. The
	// answers array keeps its shape for callers that only need the answer;
	// `reasons=1` adds the reasons beside them.
	var reorderDetail struct {
		Coverage string              `json:"coverage"`
		Answers  []map[string]string `json:"answers"`
		Reasons  []map[string]string `json:"reasons"`
	}
	if err := json.Unmarshal([]byte(reorderServer.get(t, "/read?warehouse_id=1&reasons=1")), &reorderDetail); err != nil {
		t.Fatalf("the generated reason response is not JSON: %v", err)
	}
	if reorderDetail.Coverage != "complete" {
		t.Fatalf("the generated read is %q, expected complete", reorderDetail.Coverage)
	}
	if !reflect.DeepEqual(reorderDetail.Answers, wantReorderAnswers) {
		t.Fatalf("the generated reason response answers are %v, hand-written %v", reorderDetail.Answers, wantReorderAnswers)
	}
	if got := reorderDetail.Reasons[1]["stock.stock_item.on_hand_at_least_reorder_point"]; got != wantReorderReason {
		t.Fatalf("the generated row reason is %q, expected %q", got, wantReorderReason)
	}
	for _, row := range []int{0, 2} {
		for rule, reason := range reorderDetail.Reasons[row] {
			if reason != "" {
				t.Fatalf("decided row %d carries the reason %q for %s", row, reason, rule)
			}
		}
	}
	reorderHeaders, reorderRows := screenTable(t, reorderServer.get(t, "/?warehouse_id=1"))
	if !reflect.DeepEqual(reorderHeaders, []string{
		"stock.stock_item.stock_item_id", "row number", "stock.stock_item.on_hand", "stock.stock_item.reorder_point",
		"stock.stock_item.on_hand_at_least_reorder_point", "stock.stock_item.on_hand_non_negative",
	}) {
		t.Fatalf("the reorder point screen's columns are %v", reorderHeaders)
	}
	// A value that the database returned as NULL is shown as NULL and makes
	// the comparison undecided; it is not read as zero.
	if !reflect.DeepEqual(reorderRows, [][]string{
		{"13", "1", "-15", "-20", "satisfied", "not-satisfied"},
		{"12", "2", "0", "NULL", "undecided", "satisfied"},
		{"11", "3", "120", "10", "satisfied", "satisfied"},
	}) {
		t.Fatalf("the reorder point screen's rows are %v", reorderRows)
	}
	reorderPage := reorderServer.get(t, "/?warehouse_id=1")
	if !strings.Contains(reorderPage, `<td class="reason">`+wantReorderReason+`</td>`) {
		t.Fatalf("the screen does not state the undecided row's reason:\n%s", reorderPage)
	}
	reorderServer.stop()

	// The relation as a whole: the warehouse's SKU uniqueness is a
	// relation-unique rule, and the generated application answers it from the
	// rows of the one declared read. The reader's coverage was qualified at
	// generation and re-checked in the read transaction, so the answer is not
	// taken from a page of rows.
	relation := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "relation"), "example.com/stockcycle",
		"stock.warehouse.stock.sku_unique", "stock.stock_item.on_hand_non_negative")
	relationServer := startGeneratedServer(t, relation.binary, dsn)
	var relationBody struct {
		Coverage string            `json:"coverage"`
		Why      string            `json:"why"`
		Answers  map[string]string `json:"answers"`
		Reasons  map[string]string `json:"reasons"`
	}
	rawRelation := relationServer.get(t, "/relations?warehouse_id=1")
	if err := json.Unmarshal([]byte(rawRelation), &relationBody); err != nil {
		t.Fatalf("/relations did not answer JSON: %v (%s)", err, rawRelation)
	}
	if relationBody.Coverage != "complete" {
		t.Fatalf("the relation read is %q, expected complete: %s", relationBody.Coverage, relationBody.Why)
	}
	// The Seed holds one SKU per warehouse, so no two rows share the key.
	if got := relationBody.Answers["stock.warehouse.stock.sku_unique"]; got != "satisfied" {
		t.Fatalf("sku_unique=%q, expected satisfied", got)
	}
	if len(relationBody.Reasons) != 0 {
		t.Fatalf("a decided relation answer carries reasons: %v", relationBody.Reasons)
	}
	// The screen carries the relation answer as its own row and cell.
	relationPage := relationServer.get(t, "/?warehouse_id=1")
	if !strings.Contains(relationPage, "Rules about the relation as a whole") {
		t.Fatalf("the screen has no relation section:\n%s", relationPage)
	}
	if !strings.Contains(relationPage, `<td>stock.warehouse.stock.sku_unique</td><td class="answer-satisfied">satisfied</td>`) {
		t.Fatalf("the screen does not show the relation answer in its own cell:\n%s", relationPage)
	}

	// A duplicate SKU inside the same warehouse is a counterexample the rule
	// forbids. The physical unique constraint would reject the row before the
	// rule ever reads it, so the constraint is lifted for this one read: the
	// semantic rule answers from the rows, not from the constraint. The
	// constraint definition is read back from the catalog and restored exactly.
	var constraintDef string
	if err := db.QueryRow(`select pg_get_constraintdef(oid) from pg_constraint
		where conname = 'stock_items_warehouse_sku_key'`).Scan(&constraintDef); err != nil {
		t.Fatalf("cannot read the physical unique constraint: %v", err)
	}
	if _, err := db.Exec(`alter table public.stock_items drop constraint stock_items_warehouse_sku_key`); err != nil {
		t.Fatalf("cannot lift the physical unique constraint: %v", err)
	}
	t.Cleanup(func() {
		var held int
		if err := db.QueryRow(`select count(*) from pg_constraint where conname = 'stock_items_warehouse_sku_key'`).Scan(&held); err == nil && held == 0 {
			_, _ = db.Exec(`delete from public.stock_items where stock_item_id = 14`)
			_, _ = db.Exec(`alter table public.stock_items add constraint stock_items_warehouse_sku_key ` + constraintDef)
		}
	})
	if _, err := db.Exec(`insert into public.stock_items
		(stock_item_id, sku, on_hand, reserved, warehouse_id) values (14, 'SKU-A', 5, 0, 1)`); err != nil {
		t.Fatalf("cannot insert the duplicate SKU row: %v", err)
	}
	var duplicateBody struct {
		Coverage string            `json:"coverage"`
		Answers  map[string]string `json:"answers"`
		Reasons  map[string]string `json:"reasons"`
	}
	rawDuplicate := relationServer.get(t, "/relations?warehouse_id=1")
	if err := json.Unmarshal([]byte(rawDuplicate), &duplicateBody); err != nil {
		t.Fatalf("/relations did not answer JSON for the duplicate: %v (%s)", err, rawDuplicate)
	}
	if duplicateBody.Coverage != "complete" ||
		duplicateBody.Answers["stock.warehouse.stock.sku_unique"] != "not-satisfied" ||
		len(duplicateBody.Reasons) != 0 {
		t.Fatalf("a duplicate SKU did not refute the relation rule: %s", rawDuplicate)
	}
	duplicatePage := relationServer.get(t, "/?warehouse_id=1")
	if !strings.Contains(duplicatePage, `<td>stock.warehouse.stock.sku_unique</td><td class="answer-not-satisfied">not-satisfied</td>`) {
		t.Fatalf("the screen does not show the refuted relation answer in its own cell:\n%s", duplicatePage)
	}
	if _, err := db.Exec(`delete from public.stock_items where stock_item_id = 14`); err != nil {
		t.Fatalf("cannot remove the duplicate SKU row: %v", err)
	}
	if _, err := db.Exec(`alter table public.stock_items add constraint stock_items_warehouse_sku_key ` + constraintDef); err != nil {
		t.Fatalf("cannot restore the physical unique constraint: %v", err)
	}

	// A relation read only in part cannot say "no two rows share a key": the
	// answer is undecided with the reason, and the screen shows both in cells.
	// Row-level security is the same physical condition the reader re-checks.
	if _, err := db.Exec("alter table public.stock_items enable row level security"); err != nil {
		t.Fatalf("cannot enable row level security for the relation read: %v", err)
	}
	rawPartial := relationServer.get(t, "/relations?warehouse_id=1")
	partialPage := relationServer.get(t, "/?warehouse_id=1")
	if _, err := db.Exec("alter table public.stock_items disable row level security"); err != nil {
		t.Fatalf("cannot disable row level security after the relation read: %v", err)
	}
	var partialBody struct {
		Coverage string            `json:"coverage"`
		Answers  map[string]string `json:"answers"`
		Reasons  map[string]string `json:"reasons"`
	}
	if err := json.Unmarshal([]byte(rawPartial), &partialBody); err != nil {
		t.Fatalf("/relations did not answer JSON for the partial read: %v (%s)", err, rawPartial)
	}
	if partialBody.Coverage != "partial" ||
		partialBody.Answers["stock.warehouse.stock.sku_unique"] != "undecided" ||
		partialBody.Reasons["stock.warehouse.stock.sku_unique"] != "relation-partially-read (relation stock.warehouse.stock / attribute stock.stock_item.sku)" {
		t.Fatalf("a partly read relation did not stay undecided with its reason: %s", rawPartial)
	}
	if !strings.Contains(partialPage, `<td>stock.warehouse.stock.sku_unique</td><td class="answer-undecided">undecided</td><td>relation-partially-read (relation stock.warehouse.stock / attribute stock.stock_item.sku)</td>`) {
		t.Fatalf("the screen does not show the undecided relation answer and its reason in cells:\n%s", partialPage)
	}
	relationServer.stop()

	// The default selection with the same named reader: the relation rule is
	// now included, not skipped, because the reader is resolved first and its
	// declared binding covers stock.warehouse.stock. Rules the reader cannot
	// fill stay in skippedRules with their reasons.
	readersFirst := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "reader-first"), "example.com/stockcycle")
	containsRule := func(ids []string, want string) bool {
		for _, id := range ids {
			if id == want {
				return true
			}
		}
		return false
	}
	if !containsRule(readersFirst.rules, "stock.warehouse.stock.sku_unique") {
		t.Fatalf("the reader-first default selection did not lower the relation rule; rules=%v skipped=%v",
			readersFirst.rules, readersFirst.skipped)
	}
	if containsRule(readersFirst.skipped, "stock.warehouse.stock.sku_unique") {
		t.Fatalf("the reader-first default selection still skipped the relation rule: %v", readersFirst.skipped)
	}
	readerFirstServer := startGeneratedServer(t, readersFirst.binary, dsn)
	var readerFirstBody struct {
		Coverage string            `json:"coverage"`
		Answers  map[string]string `json:"answers"`
		Reasons  map[string]string `json:"reasons"`
	}
	rawReaderFirst := readerFirstServer.get(t, "/relations?warehouse_id=1")
	if err := json.Unmarshal([]byte(rawReaderFirst), &readerFirstBody); err != nil {
		t.Fatalf("/relations did not answer JSON: %v (%s)", err, rawReaderFirst)
	}
	if readerFirstBody.Coverage != "complete" ||
		readerFirstBody.Answers["stock.warehouse.stock.sku_unique"] != "satisfied" ||
		len(readerFirstBody.Reasons) != 0 {
		t.Fatalf("unexpected reader-first relation answer: %s", rawReaderFirst)
	}
	readerFirstServer.stop()

	// The generation's own plan and execution-verification entry points. A plan
	// is read-only: it names the stages it did not run instead of dropping them,
	// and it publishes nothing. Verification asks the executable this run built
	// with the caller's own records and hand-written expectations.
	planOut := filepath.Join(t.TempDir(), "plan")
	planned := runCLIWithEnv(t, cli, nil,
		"target", "-workspace", workspace, "-out", planOut,
		"-module", "example.com/stockcycle", "-no-checkout", "-plan",
		"-reader", "stock_core/stock_core.stock_item/find_by_warehouse/sql/postgres",
		"-rule", "stock.warehouse.stock.sku_unique",
		"-rule", "stock.stock_item.on_hand_non_negative")
	if planned.code != 0 {
		t.Fatalf("target -plan failed: code=%d stdout=%s stderr=%s", planned.code, planned.stdout, planned.stderr)
	}
	var planReport struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath    string `json:"binaryPath"`
			ClosureStatus string `json:"closureStatus"`
			Plan          struct {
				ReadOnly bool `json:"readOnly"`
				Stages   []struct {
					Name   string `json:"name"`
					Status string `json:"status"`
				} `json:"stages"`
			} `json:"plan"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(planned.stdout), &planReport); err != nil {
		t.Fatalf("target -plan did not answer JSON: %v (%s)", err, planned.stdout)
	}
	if !planReport.OK || !planReport.Result.Plan.ReadOnly {
		t.Fatalf("the plan is not a read-only success: %s", planned.stdout)
	}
	if planReport.Result.BinaryPath != "" || planReport.Result.ClosureStatus != "not-built" {
		t.Fatalf("a plan built or published something: %s", planned.stdout)
	}
	stageStatus := map[string]string{}
	for _, stage := range planReport.Result.Plan.Stages {
		stageStatus[stage.Name] = stage.Status
	}
	for _, name := range []string{"workspace-read", "rule-lowering", "record-and-manifest", "publication-diff"} {
		if stageStatus[name] != "done" {
			t.Fatalf("plan stage %s=%q, want done: %s", name, stageStatus[name], planned.stdout)
		}
	}
	for _, name := range []string{"build", "execution-verification"} {
		if stageStatus[name] != "not-run" {
			t.Fatalf("plan stage %s=%q, want not-run (a plan must name what it did not do): %s",
				name, stageStatus[name], planned.stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(planOut, "codegen-manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("the plan wrote a manifest into %s (err=%v)", planOut, err)
	}

	// The expectations below are written from the Seed, not from the run:
	// on_hand 120 and 0 are non-negative, -15 is not.
	caseFile := filepath.Join(t.TempDir(), "cases.json")
	const cases = `{
  "schemaVersion": "tei.cli.target-verification/v0",
  "cases": [
    {"name": "on hand 120", "record": {"stock.stock_item.on_hand": "120"},
     "expect": {"stock.stock_item.on_hand_non_negative": "satisfied"}},
    {"name": "on hand 0", "record": {"stock.stock_item.on_hand": "0"},
     "expect": {"stock.stock_item.on_hand_non_negative": "satisfied"}},
    {"name": "on hand -15", "record": {"stock.stock_item.on_hand": "-15"},
     "expect": {"stock.stock_item.on_hand_non_negative": "not-satisfied"}}
  ]
}`
	if err := os.WriteFile(caseFile, []byte(cases), 0o600); err != nil {
		t.Fatal(err)
	}
	verified := runCLIWithEnv(t, cli, nil,
		"target", "-workspace", workspace, "-out", filepath.Join(t.TempDir(), "verified"),
		"-module", "example.com/stockcycle", "-no-checkout", "-build",
		"-reader", "stock_core/stock_core.stock_item/find_by_warehouse/sql/postgres",
		"-rule", "stock.stock_item.on_hand_non_negative",
		"-verify", caseFile)
	if verified.code != 0 {
		t.Fatalf("target -build -verify failed: code=%d stdout=%s stderr=%s",
			verified.code, verified.stdout, verified.stderr)
	}
	var verifyReport struct {
		OK     bool `json:"ok"`
		Result struct {
			Verification struct {
				Agreeing    int `json:"agreeing"`
				NotAgreeing int `json:"notAgreeing"`
				Cases       []struct {
					Name   string `json:"name"`
					Agrees bool   `json:"agrees"`
				} `json:"cases"`
			} `json:"verification"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(verified.stdout), &verifyReport); err != nil {
		t.Fatalf("target -verify did not answer JSON: %v (%s)", err, verified.stdout)
	}
	if !verifyReport.OK || verifyReport.Result.Verification.Agreeing != 3 ||
		verifyReport.Result.Verification.NotAgreeing != 0 {
		t.Fatalf("the built application did not answer all three hand-written cases: %s", verified.stdout)
	}
	for _, one := range verifyReport.Result.Verification.Cases {
		if !one.Agrees {
			t.Fatalf("verification case %q did not agree: %s", one.Name, verified.stdout)
		}
	}

	// The row-set comparison: every stock item's on_hand is at most 100, and
	// some stock item's on_hand is above 100. Both are relation-wide answers
	// over the same declared read, so the view and the generated application
	// must agree on the Seed's warehouses: warehouse 1 holds 120, 0 and -15,
	// warehouse 2 holds 40 and 75.
	if err := writeFile(filepath.Join(workspace, "semantic", "stock", "row-set-rules.tei.md"), rowSetRuleDocument); err != nil {
		t.Fatalf("cannot author the row-set rules: %v", err)
	}
	application, err = os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	registered := strings.Replace(string(application),
		"    uses validation stock.warehouse.stock.sku_unique\n",
		"    uses validation stock.warehouse.stock.sku_unique\n"+
			"    uses validation stock.warehouse.stock.each_on_hand_at_most_100\n"+
			"    uses validation stock.warehouse.stock.some_on_hand_above_100\n", 1)
	if registered == string(application) {
		t.Fatal("the Application did not carry the registration point the row-set rules extend")
	}
	if err := writeFile(applicationPath, registered); err != nil {
		t.Fatalf("cannot register the row-set rules: %v", err)
	}
	rowSetManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFile(manifestPath, string(rowSetManifest)+
		"  - operator: stock.every_on_hand_at_most\n    use: tei.number.every-at-most\n"+
		"  - operator: stock.some_on_hand_above\n    use: tei.number.some-above\n"); err != nil {
		t.Fatalf("cannot select the row-set implementations: %v", err)
	}
	if validated := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace); validated.code != 0 {
		t.Fatalf("the Workspace carrying the row-set rules did not validate: code=%d stdout=%s stderr=%s",
			validated.code, validated.stdout, validated.stderr)
	}

	const (
		everyRule = "stock.warehouse.stock.each_on_hand_at_most_100"
		someRule  = "stock.warehouse.stock.some_on_hand_above_100"
	)
	for _, want := range []struct {
		warehouse, every, some string
	}{
		{"1", "not-satisfied", "satisfied"},
		{"2", "satisfied", "not-satisfied"},
	} {
		viewOut := runCLIWithEnv(t, cli, nil,
			"view", "-workspace", workspace,
			"-application", "stock_ledger",
			"-pattern", "stock_ledger.warehouse_stock",
			"-environment", "development",
			"-input", "warehouse_id="+want.warehouse, "-format", "json",
		)
		if viewOut.code != 0 {
			t.Fatalf("view of warehouse %s failed: code=%d stdout=%s stderr=%s",
				want.warehouse, viewOut.code, viewOut.stdout, viewOut.stderr)
		}
		report := decodeView(t, viewOut.stdout)
		if report.Result.Coverage != "complete" {
			t.Fatalf("warehouse %s view coverage=%q, want complete", want.warehouse, report.Result.Coverage)
		}
		if got := report.Result.PerRelation[everyRule]; got != want.every {
			t.Fatalf("warehouse %s view %s=%q, independently expected %q",
				want.warehouse, everyRule, got, want.every)
		}
		if got := report.Result.PerRelation[someRule]; got != want.some {
			t.Fatalf("warehouse %s view %s=%q, independently expected %q",
				want.warehouse, someRule, got, want.some)
		}
		// A relation-wide rule is not answered row by row.
		for key, answers := range report.Result.PerRow {
			for _, rule := range []string{everyRule, someRule} {
				if _, present := answers[rule]; present {
					t.Fatalf("warehouse %s answered the relation rule %s for row %s", want.warehouse, rule, key)
				}
			}
		}
	}

	rowSet := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "row-set"), "example.com/stockcycle",
		everyRule, someRule)
	rowSetServer := startGeneratedServer(t, rowSet.binary, dsn)
	for _, want := range []struct {
		warehouse, every, some string
	}{
		{"1", "not-satisfied", "satisfied"},
		{"2", "satisfied", "not-satisfied"},
	} {
		raw := rowSetServer.get(t, "/relations?warehouse_id="+want.warehouse)
		var body struct {
			Coverage string            `json:"coverage"`
			Answers  map[string]string `json:"answers"`
			Reasons  map[string]string `json:"reasons"`
		}
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("/relations of warehouse %s did not answer JSON: %v (%s)", want.warehouse, err, raw)
		}
		if body.Coverage != "complete" {
			t.Fatalf("warehouse %s generated coverage=%q, want complete", want.warehouse, body.Coverage)
		}
		if body.Answers[everyRule] != want.every {
			t.Fatalf("warehouse %s generated %s=%q, independently expected %q (%s)",
				want.warehouse, everyRule, body.Answers[everyRule], want.every, raw)
		}
		if body.Answers[someRule] != want.some {
			t.Fatalf("warehouse %s generated %s=%q, independently expected %q (%s)",
				want.warehouse, someRule, body.Answers[someRule], want.some, raw)
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("warehouse %s decided answers carry reasons: %v", want.warehouse, body.Reasons)
		}
	}
	rowSetPage := rowSetServer.get(t, "/?warehouse_id=1")
	if !strings.Contains(rowSetPage, `<td>stock.warehouse.stock.each_on_hand_at_most_100</td><td class="answer-not-satisfied">not-satisfied</td>`) {
		t.Fatalf("the screen does not show the every-row answer in its own cell:\n%s", rowSetPage)
	}
	if !strings.Contains(rowSetPage, `<td>stock.warehouse.stock.some_on_hand_above_100</td><td class="answer-satisfied">satisfied</td>`) {
		t.Fatalf("the screen does not show the some-row answer in its own cell:\n%s", rowSetPage)
	}
	rowSetServer.stop()

	// A relation whose storage is not declared: nothing says how the rows are
	// stored, so the read is `unestablished` rather than `partial`. The
	// relation-unique rule is withdrawn with the declaration (the evaluator
	// refuses a relation-unique answer whose coverage it cannot establish),
	// and the row-set comparisons stay: they answer from the rows that were
	// read and report the same word the view does.
	storagePath := filepath.Join(workspace, "databases", "stock-core", "relation-storage", "warehouse-stock.tei")
	if err := os.Remove(storagePath); err != nil {
		t.Fatalf("cannot remove the relation storage declaration: %v", err)
	}
	unestablishedApplication, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	unregistered := strings.Replace(string(unestablishedApplication),
		"    uses validation stock.warehouse.stock.sku_unique\n", "", 1)
	if unregistered == string(unestablishedApplication) {
		t.Fatal("the Application did not carry the relation-unique registration the unestablished read withdraws")
	}
	if err := writeFile(applicationPath, unregistered); err != nil {
		t.Fatal(err)
	}
	if validated := runCLIWithEnv(t, cli, nil, "validate", "-workspace", workspace); validated.code != 0 {
		t.Fatalf("the Workspace without a storage declaration did not validate: code=%d stdout=%s stderr=%s",
			validated.code, validated.stdout, validated.stderr)
	}
	unestablishedView := runCLIWithEnv(t, cli, nil,
		"view", "-workspace", workspace,
		"-application", "stock_ledger",
		"-pattern", "stock_ledger.warehouse_stock",
		"-environment", "development",
		"-input", "warehouse_id=1", "-format", "json",
	)
	if unestablishedView.code != 0 {
		t.Fatalf("view without a storage declaration failed: code=%d stdout=%s stderr=%s",
			unestablishedView.code, unestablishedView.stdout, unestablishedView.stderr)
	}
	unestablishedReport := decodeView(t, unestablishedView.stdout)
	if unestablishedReport.Result.Coverage != "unestablished" {
		t.Fatalf("the view's coverage is %q, expected unestablished (nothing says how the relation is stored)",
			unestablishedReport.Result.Coverage)
	}
	if !strings.Contains(unestablishedView.stdout, "does not say how") {
		t.Fatalf("the view's reason does not name the missing storage:\n%s", unestablishedView.stdout)
	}
	// Warehouse 1 holds 120, 0 and -15: the every-row comparison is refuted and
	// the some-row comparison has a witness, however much else is unknown.
	for _, want := range []struct{ rule, answer string }{
		{everyRule, "not-satisfied"},
		{someRule, "satisfied"},
	} {
		if got := unestablishedReport.Result.PerRelation[want.rule]; got != want.answer {
			t.Fatalf("the view without storage answered %s=%q, expected %q", want.rule, got, want.answer)
		}
		if reason, held := unestablishedReport.Result.PerRelationUndecided[want.rule]; held {
			t.Fatalf("the view without storage left %s undecided (%q) beside a settled answer", want.rule, reason)
		}
	}

	unestablishedTarget := generateTarget(t, cli, workspace, filepath.Join(t.TempDir(), "unestablished"),
		"example.com/stockcycle", everyRule, someRule)
	unestablishedServer := startGeneratedServer(t, unestablishedTarget.binary, dsn)
	rawUnestablished := unestablishedServer.get(t, "/relations?warehouse_id=1")
	var unestablishedBody struct {
		Coverage string            `json:"coverage"`
		Why      string            `json:"why"`
		Answers  map[string]string `json:"answers"`
	}
	if err := json.Unmarshal([]byte(rawUnestablished), &unestablishedBody); err != nil {
		t.Fatalf("/relations did not answer JSON for the unestablished read: %v (%s)", err, rawUnestablished)
	}
	if unestablishedBody.Coverage != unestablishedReport.Result.Coverage {
		t.Fatalf("the generated coverage is %q, the view reports %q",
			unestablishedBody.Coverage, unestablishedReport.Result.Coverage)
	}
	if !strings.Contains(unestablishedBody.Why, "does not say how") {
		t.Fatalf("the generated reason does not name the missing storage: %q", unestablishedBody.Why)
	}
	for _, want := range []struct{ rule, answer string }{
		{everyRule, "not-satisfied"},
		{someRule, "satisfied"},
	} {
		if got := unestablishedBody.Answers[want.rule]; got != want.answer {
			t.Fatalf("the generated read answered %s=%q, expected %q (%s)", want.rule, got, want.answer, rawUnestablished)
		}
	}
	unestablishedPage := unestablishedServer.get(t, "/?warehouse_id=1")
	if !strings.Contains(unestablishedPage, "coverage: unestablished") {
		t.Fatalf("the generated screen does not state the unestablished coverage:\n%s", unestablishedPage)
	}
	unestablishedServer.stop()
}

// environmentWithMigrationCredential is the example environment plus the secret
// the declared migration path resolves. The value is injected from the
// environment the caller sets; it is never written into the Workspace copy.
const environmentWithMigrationCredential = `environment development {
    bundle tei.reference.providers ^1

    database-instance stock_core.dev {
        definition stock_core
        provider postgres
    }

    bind stock_ledger.stock -> stock_core.dev

    resource secret database-credential -> development.stock_core.migration_credential inject environment "TEI_DATABASE_CREDENTIAL" refresh live
}
`

// reservedRuleDocument is the rule the change adds, with the example the
// validator checks against the rule's meaning: the reserved quantity is not
// negative. The reserved values in the Seed are 20, 0 and 0.
const reservedRuleDocument = `# The reserved quantity is not negative

## Rule

` + "```tei" + `
namespace stock

rule stock.stock_item.reserved_non_negative:
  stock.stock_item.reserved is stock.non_negative
` + "```" + `

<!-- tei: example of stock.stock_item -->
| reserved | stock.stock_item.reserved_non_negative |
| --- | --- |
| 20 | satisfied |
| 0 | satisfied |
| -5 | not-satisfied |
`

// rowSetRuleDocument is the two declared row-set Operators and their
// relation-wide rules the acceptance adds last. The meaning is written once
// here and read from the Seed's rows: every stock item's on_hand is at most
// 100, and some stock item's on_hand is above 100. The examples the validator
// checks against those meanings are the empty relation, a warehouse that holds
// both a value above and a value below the limit, and one that holds neither.
const rowSetRuleDocument = `# Row-set comparisons over the warehouse's stock

## Rule

` + "```tei" + `
namespace stock

operator stock.every_on_hand_at_most:
  takes value: number of each row
  takes limit: number
  refutes on some rows

operator stock.some_on_hand_above:
  takes value: number of each row
  takes limit: number
  confirms on some rows

rule stock.warehouse.stock.each_on_hand_at_most_100:
  stock.stock_item.on_hand is stock.every_on_hand_at_most limit: 100 per stock.warehouse.stock

rule stock.warehouse.stock.some_on_hand_above_100:
  stock.stock_item.on_hand is stock.some_on_hand_above limit: 100 per stock.warehouse.stock
` + "```" + `

<!-- tei: cases of stock.every_on_hand_at_most expecting satisfied -->
| value | limit |
| --- | --- |
| 40 | 100 |
| 100 | 100 |

<!-- tei: cases of stock.every_on_hand_at_most expecting not-satisfied -->
| value | limit |
| --- | --- |
| 120 | 100 |
| -15 | 100 |

<!-- tei: cases of stock.every_on_hand_at_most expecting satisfied over no rows -->
| value | limit |
| --- | --- |

<!-- tei: cases of stock.some_on_hand_above expecting satisfied -->
| value | limit |
| --- | --- |
| 120 | 100 |
| -15 | 100 |

<!-- tei: cases of stock.some_on_hand_above expecting not-satisfied -->
| value | limit |
| --- | --- |
| 40 | 100 |
| 100 | 100 |
`

// atMostRuleDocument is the declared Operator and the comparison rule the
// acceptance adds after the two sign rules. The example uses the attribute
// item names the record carries, and states the counterexample the Seed has.
const atMostRuleDocument = `# The reserved quantity is at most the stock on hand

## Rule

` + "```tei" + `
namespace stock

operator stock.at_most_on_hand:
  takes value: number
  takes limit: number

rule stock.stock_item.reserved_at_most_on_hand:
  stock.stock_item.reserved is stock.at_most_on_hand limit: stock.stock_item.on_hand
` + "```" + `

<!-- tei: example of stock.stock_item -->
| reserved | onHand | stock.stock_item.reserved_at_most_on_hand |
| --- | --- | --- |
| 20 | 120 | satisfied |
| 0 | -15 | not-satisfied |
`

// atLeastRuleDocument is the second declared Operator and the lower-bound
// comparison the acceptance adds: on hand is at least the reserved quantity.
const atLeastRuleDocument = `# The on hand quantity is at least the reserved quantity

## Rule

` + "```tei" + `
namespace stock

operator stock.at_least_reserved:
  takes value: number
  takes floor: number

rule stock.stock_item.on_hand_at_least_reserved:
  stock.stock_item.on_hand is stock.at_least_reserved floor: stock.stock_item.reserved
` + "```" + `

<!-- tei: example of stock.stock_item -->
| onHand | reserved | stock.stock_item.on_hand_at_least_reserved |
| --- | --- | --- |
| 120 | 20 | satisfied |
| -15 | 0 | not-satisfied |
`

// reorderRuleDocument is the declared Operator and rule the schema change
// adds: on hand is at least the reorder point (a value the stock item may not
// have decided yet, which the evaluator leaves undecided).
const reorderRuleDocument = `# The on hand quantity is at least the reorder point

## Rule

` + "```tei" + `
namespace stock

operator stock.at_least_reorder_point:
  takes value: number
  takes floor: number

rule stock.stock_item.on_hand_at_least_reorder_point:
  stock.stock_item.on_hand is stock.at_least_reorder_point floor: stock.stock_item.reorder_point
` + "```" + `

<!-- tei: example of stock.stock_item -->
| onHand | reorderPoint | stock.stock_item.on_hand_at_least_reorder_point |
| --- | --- | --- |
| 120 | 10 | satisfied |
| 5 | 10 | not-satisfied |
`

// generatedTarget is what a `tei target -build` produced for this run.
type generatedTarget struct {
	binary  string
	dir     string
	rules   []string
	skipped []string
}

// generateTarget runs the shipped generation and build stage and returns the
// built binary. It is chosen by the reader the test hands the command and by
// the rules the caller names; the command is asked to lower exactly those.
func generateTarget(t *testing.T, cli, workspace, out, module string, rules ...string) generatedTarget {
	t.Helper()
	args := []string{
		"target", "-workspace", workspace, "-out", out,
		"-module", module, "-build", "-no-checkout",
		"-reader", "stock_core/stock_core.stock_item/find_by_warehouse/sql/postgres",
	}
	for _, rule := range rules {
		args = append(args, "-rule", rule)
	}
	got := runCLIWithEnv(t, cli, nil, args...)
	if got.code != 0 {
		t.Fatalf("target failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath   string `json:"binaryPath"`
			SkippedRules []struct {
				ID     string `json:"id"`
				Reason string `json:"reason"`
			} `json:"skippedRules"`
			Rules []struct {
				ID string `json:"id"`
			} `json:"rules"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("target did not answer JSON: %v (%s)", err, got.stdout)
	}
	if len(rules) != 0 && len(report.Result.SkippedRules) != 0 {
		// A named rule that cannot be lowered is an error; a reported skip
		// means the selection did not honour the naming.
		t.Fatalf("a generation that names its rules reported skipped rules: %+v", report.Result.SkippedRules)
	}
	if !report.OK || report.Result.BinaryPath == "" {
		t.Fatalf("target built no binary: %s", got.stdout)
	}
	var lowered, skipped []string
	for _, rule := range report.Result.Rules {
		lowered = append(lowered, rule.ID)
	}
	for _, rule := range report.Result.SkippedRules {
		skipped = append(skipped, rule.ID)
	}
	binary := filepath.Join(out, report.Result.BinaryPath)
	info, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("the built binary the command named is absent: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		// A user who follows the guide starts the published binary as it is;
		// a non-executable file would need a chmod the guide does not mention.
		t.Fatalf("the published binary is not executable: mode=%v", info.Mode())
	}
	generated := generatedTarget{binary: binary, dir: out, rules: lowered, skipped: skipped}
	if len(rules) != 0 && len(generated.rules) != len(rules) {
		t.Fatalf("target lowered %d rules, the caller named %d", len(generated.rules), len(rules))
	}
	return generated
}

// generatedServer is the generated application running as a development server.
// Exactly one owner waits for the process: the goroutine that called Wait closes
// done, and stop kills the process and waits for that goroutine.
type generatedServer struct {
	process  *exec.Cmd
	url      string
	errFile  string
	done     chan struct{}
	stopOnce sync.Once
}

func startGeneratedServer(t *testing.T, binary, dsn string) *generatedServer {
	t.Helper()
	binary = runnableCopy(t, binary)
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		addr := freeLoopbackAddr(t)
		errFile := filepath.Join(t.TempDir(), fmt.Sprintf("server-%d.err", attempt))
		errOut, err := os.Create(errFile)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command(binary, "-serve")
		command.Env = append(os.Environ(),
			"TEI_TARGET_ADDR="+addr,
			"TEI_TARGET_PG_DSN="+dsn,
		)
		command.Stderr = errOut
		if err := command.Start(); err != nil {
			_ = errOut.Close()
			t.Fatalf("cannot start the generated server: %v", err)
		}
		// The child holds its own handle; the parent closes its copy so the test
		// directory can be removed after the process is killed.
		_ = errOut.Close()
		server := &generatedServer{process: command, url: "http://" + addr, errFile: errFile, done: make(chan struct{})}
		go func() {
			_ = command.Wait()
			close(server.done)
		}()
		t.Cleanup(server.stop)
		readiness := checkGeneratedServerReady(t, server, errFile)
		if readiness == nil {
			return server
		}
		lastErr = readiness
		server.stop()
		// The child exited before answering. If it exited because the ephemeral
		// port was taken between reserving and binding, another address can work;
		// any other failure is reported with the child's own log.
		if !strings.Contains(readiness.Error(), "address already in use") &&
			!strings.Contains(readiness.Error(), "bind") {
			break
		}
	}
	t.Fatalf("the generated server did not answer /healthz: %v", lastErr)
	return nil
}

// checkGeneratedServerReady polls /healthz until the server answers, and also
// notices a child that exited early so a bind failure does not wait for the
// whole timeout. It returns nil when the server is ready.
func checkGeneratedServerReady(t *testing.T, server *generatedServer, errFile string) error {
	t.Helper()
	client := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-server.done:
			message, _ := os.ReadFile(errFile)
			return fmt.Errorf("the generated server exited before answering /healthz: %s", message)
		default:
		}
		response, err := client.Get(server.url + "/healthz")
		if err == nil {
			body, readErr := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if readErr == nil && response.StatusCode == http.StatusOK && strings.TrimSpace(string(body)) == "ok" {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	message, _ := os.ReadFile(errFile)
	return fmt.Errorf("the generated server did not answer /healthz: %s", message)
}

func (s *generatedServer) stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		if s.process != nil && s.process.Process != nil {
			_ = s.process.Process.Kill()
		}
		<-s.done
	})
}

func (s *generatedServer) get(t *testing.T, path string) string {
	t.Helper()
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Get(s.url + path)
	if err != nil {
		t.Fatalf("GET %s failed: %v", path, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		errorBody, _ := io.ReadAll(response.Body)
		t.Fatalf("GET %s answered %d: %s", path, response.StatusCode, errorBody)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("GET %s body: %v", path, err)
	}
	return string(body)
}

// decodeReadAnswers reads the /read JSON: one map of Rule answers per row, in
// the order the declared SQL returns the rows (ORDER BY sku).
func decodeReadAnswers(t *testing.T, body string) []map[string]string {
	t.Helper()
	var answers []map[string]string
	if err := json.Unmarshal([]byte(body), &answers); err != nil {
		t.Fatalf("the generated /read did not answer a JSON answer list: %v (%s)", err, body)
	}
	return answers
}

// screenTable reads the screen's header and body cells. A cell keeps only its
// text, so a swapped answer cell shows here as a wrong row value; checking the
// rule names somewhere on the page would not catch that.
func screenTable(t *testing.T, screen string) ([]string, [][]string) {
	t.Helper()
	// The page may carry a second table (the undecided reasons). This helper
	// reads the first table, the one with a row per read row.
	if start := strings.Index(screen, "<table>"); start >= 0 {
		if end := strings.Index(screen[start:], "</table>"); end >= 0 {
			screen = screen[start : start+end]
		}
	}
	rowExpression := regexp.MustCompile(`(?s)<tr>(.*?)</tr>`)
	cellExpression := regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	rows := rowExpression.FindAllStringSubmatch(screen, -1)
	if len(rows) < 2 {
		t.Fatalf("the screen has no table: %s", screen)
	}
	var headers []string
	// A header may carry a class (the generated key column does), so the
	// pattern must accept attributes; matching a bare <th> would silently drop
	// the key header while keeping its cell.
	for _, match := range regexp.MustCompile(`(?s)<th[^>]*>(.*?)</th>`).FindAllStringSubmatch(rows[0][1], -1) {
		headers = append(headers, cellText(match[1]))
	}
	var body [][]string
	for _, row := range rows[1:] {
		var cells []string
		for _, match := range cellExpression.FindAllStringSubmatch(row[1], -1) {
			cells = append(cells, cellText(match[1]))
		}
		if len(cells) == 0 {
			continue
		}
		body = append(body, cells)
	}
	return headers, body
}

func cellText(raw string) string {
	expression := regexp.MustCompile(`<[^>]+>`)
	return strings.TrimSpace(html.UnescapeString(expression.ReplaceAllString(raw, "")))
}

// connectionWithoutPassword hands the provider a URL without the password and
// the password in PGPASSWORD. The connection string never appears on the
// generated command line or in a failure message.
func connectionWithoutPassword(t *testing.T, dsn string) (string, []string) {
	t.Helper()
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.User == nil {
		t.Fatalf("cannot split the connection string into a password-free URL: %v", err)
	}
	password, ok := parsed.User.Password()
	if !ok {
		return dsn, nil
	}
	parsed.User = url.User(parsed.User.Username())
	return parsed.String(), []string{"PGPASSWORD=" + password}
}

// redactDSNs replaces a password inside a URL argument before a failure message
// prints the argv it ran.
func redactDSNs(args []string) []string {
	redacted := make([]string, len(args))
	copy(redacted, args)
	for index, argument := range redacted {
		if !strings.Contains(argument, "://") {
			continue
		}
		parsed, err := url.Parse(argument)
		if err != nil || parsed.User == nil {
			continue
		}
		if _, ok := parsed.User.Password(); !ok {
			continue
		}
		parsed.User = url.User(parsed.User.Username())
		redacted[index] = parsed.String()
	}
	return redacted
}

// viewReport is the subset of `tei view -format json` the cycle checks.
type viewReport struct {
	OK     bool `json:"ok"`
	Result struct {
		Coverage             string                       `json:"coverage"`
		Rows                 []json.RawMessage            `json:"rows"`
		PerRow               map[string]map[string]string `json:"perRow"`
		PerRowUndecided      map[string]map[string]string `json:"perRowUndecided"`
		PerRelation          map[string]string            `json:"perRelation"`
		PerRelationUndecided map[string]string            `json:"perRelationUndecided"`
	} `json:"result"`
}

func decodeView(t *testing.T, body string) viewReport {
	t.Helper()
	var report viewReport
	if err := json.Unmarshal([]byte(body), &report); err != nil {
		t.Fatalf("view did not answer JSON: %v (%s)", err, body)
	}
	return report
}

// runCLIWithEnv runs the built CLI with extra environment entries and keeps
// stdout and stderr apart.
func runCLIWithEnv(t *testing.T, binary string, env []string, args ...string) cliProcessStreams {
	t.Helper()
	command := exec.Command(binary, args...)
	if len(env) != 0 {
		command.Env = append(os.Environ(), env...)
	}
	var stdout, stderr strings.Builder
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("argv=%q: CLI execution: %v", redactDSNs(args), err)
		}
		code = exit.ExitCode()
	}
	return cliProcessStreams{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// runnableCopy returns a path os/exec can start. The Go application target
// writes a file named target-app without a platform suffix; Windows CreateProcess
// needs the .exe suffix, and PowerShell resolves it while os/exec does not. The
// copy is written beside the generated file and leaves it unchanged.
func runnableCopy(t *testing.T, binary string) string {
	t.Helper()
	if runtime.GOOS != "windows" || filepath.Ext(binary) == ".exe" {
		return binary
	}
	executable := binary + ".exe"
	content, err := os.ReadFile(binary)
	if err != nil {
		t.Fatalf("cannot read the generated binary: %v", err)
	}
	if err := os.WriteFile(executable, content, 0o755); err != nil {
		t.Fatalf("cannot write the executable copy: %v", err)
	}
	return executable
}

// freeLoopbackAddr takes an ephemeral loopback port the test then hands to the
// generated server. The server binds it; a late collision shows up as a failed
// /healthz poll rather than a silently wrong port.
func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("cannot reserve a loopback port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("cannot release the loopback port: %v", err)
	}
	return addr
}

// copyTree copies a Workspace tree without following symbolic links. The
// repository's example Workspace is the source and is never touched.
func copyTree(source, destination string) error {
	return filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, info.Mode().Perm())
	})
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}
