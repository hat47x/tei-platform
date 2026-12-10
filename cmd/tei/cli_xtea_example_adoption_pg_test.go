package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database/provider"
	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
	"tei/internal/workspace"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Adoption, demonstrated on the shipped example: the tables TEI's DDL created
// are observed back from the catalog, and the accepted World classifies them as
// `modelled` — the shipped mapping and the database agree. An extra catalog
// column is reported as unmapped, while a missing mapped column is drift. This is
// the starting point of an existing-database migration: the same plan is what
// an adopter sees for tables TEI did not create.
func TestTheShippedExampleAdoptsItsOwnTablesFromTheDatabase(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ADOPTION_EXAMPLE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADOPTION_EXAMPLE_PG_DSN unset")
	}
	if os.Getenv("TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the adoption tables without the explicit disposable "+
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
	exampleRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "examples", "xtea-lowcode"))
	workspaceRoot := filepath.Join(t.TempDir(), "xtea-lowcode")
	if err := os.CopyFS(workspaceRoot, os.DirFS(exampleRoot)); err != nil {
		t.Fatalf("copy the shipped example: %v", err)
	}

	// The DDL comes from TEI rendering the shipped mapping (the same statements
	// the end-to-end demonstration applies).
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
	for _, table := range []string{"public.xtea_notes", "public.xtea_order_lines", "public.xtea_orders", "public.xtea_customers"} {
		exec("drop table if exists " + table)
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.xtea_notes", "public.xtea_order_lines", "public.xtea_orders", "public.xtea_customers"} {
			_, _ = db.ExecContext(context.Background(), "drop table if exists "+table)
		}
	})
	for _, statement := range strings.Split(out, ";\n") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		exec(statement + ";")
	}

	// The accepted World is the shipped workspace, loaded as-is.
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		t.Fatalf("load the shipped example: %v", err)
	}

	introspect := func(t *testing.T) adoption.Plan {
		t.Helper()
		instance := environment.DatabaseInstance{
			ID:         core.MustCanonicalID("sales_core"),
			Definition: core.MustCanonicalID("sales_core"),
			Provider:   environment.ProviderPostgres,
		}
		p := postgres.Provider{Catalog: postgres.SQLCatalogReader{DB: db}}
		snapshot, err := provider.Introspect(ctx, p, instance)
		if err != nil {
			t.Fatalf("introspect: %v", err)
		}
		return adoption.Build(loaded.World, snapshot)
	}

	coverageOf := func(t *testing.T, plan adoption.Plan, table string) adoption.TableAdoption {
		t.Helper()
		for _, row := range plan.Tables {
			if row.Table == table {
				return row
			}
		}
		t.Fatalf("the plan has no row for %s: %+v", table, plan.Tables)
		return adoption.TableAdoption{}
	}

	plan := introspect(t)
	if got := coverageOf(t, plan, "public.xtea_orders").State; got != adoption.CoverageModelled {
		t.Fatalf("xtea_orders is %q, want modelled: the shipped mapping and the created table must agree", got)
	}
	if got := coverageOf(t, plan, "public.xtea_order_lines").State; got != adoption.CoverageModelled {
		t.Fatalf("xtea_order_lines is %q, want modelled", got)
	}

	exec(`alter table public.xtea_orders add column extra_note text`)
	plan = introspect(t)
	orders := coverageOf(t, plan, "public.xtea_orders")
	if orders.State != adoption.CoverageModelled || !slices.Equal(orders.UnmappedInMapping, []string{"extra_note"}) || len(orders.MissingInCatalog) != 0 {
		t.Fatalf("extra catalog column: state=%q unmapped=%v missing=%v", orders.State, orders.UnmappedInMapping, orders.MissingInCatalog)
	}
	exec(`alter table public.xtea_orders rename column order_date to imported_order_date`)
	plan = introspect(t)
	orders = coverageOf(t, plan, "public.xtea_orders")
	if orders.State != adoption.CoverageMappedWithDrift || !slices.Equal(orders.MissingInCatalog, []string{"order_date"}) {
		t.Fatalf("missing mapped column: state=%q missing=%v", orders.State, orders.MissingInCatalog)
	}
	if got := coverageOf(t, plan, "public.xtea_order_lines").State; got != adoption.CoverageModelled {
		t.Fatalf("the untouched table must stay modelled, got %q", got)
	}
}
