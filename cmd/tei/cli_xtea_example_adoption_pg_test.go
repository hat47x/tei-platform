package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
// `modelled` — the shipped mapping and the database agree. Adding a column the
// declaration does not know turns the classification to `mapped-with-drift`,
// which is the state that tells an author their declaration is stale. This is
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
	for _, table := range []string{"public.xtea_notes", "public.xtea_payments", "public.xtea_customers", "public.xtea_order_lines", "public.xtea_orders"} {
		exec("drop table if exists " + table)
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.xtea_notes", "public.xtea_payments", "public.xtea_customers", "public.xtea_order_lines", "public.xtea_orders"} {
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

	rowOf := func(t *testing.T, plan adoption.Plan, table string) adoption.TableAdoption {
		t.Helper()
		for _, row := range plan.Tables {
			if row.Table == table {
				return row
			}
		}
		t.Fatalf("the plan has no row for %s: %+v", table, plan.Tables)
		return adoption.TableAdoption{}
	}
	stateOf := func(t *testing.T, plan adoption.Plan, table string) adoption.CoverageState {
		t.Helper()
		return rowOf(t, plan, table).State
	}

	plan := introspect(t)
	if got := stateOf(t, plan, "public.xtea_orders"); got != adoption.CoverageModelled {
		t.Fatalf("xtea_orders is %q, want modelled: the shipped mapping and the created table must agree", got)
	}
	if got := stateOf(t, plan, "public.xtea_order_lines"); got != adoption.CoverageModelled {
		t.Fatalf("xtea_order_lines is %q, want modelled", got)
	}

	// A column the declaration does not know is a fact about the table, not
	// drift: #6964 C2 defines drift as a declared column the catalog lacks, and
	// lists an observed column the Mapping does not claim in unmappedInMapping.
	// The plan must record the fact per table without calling the declaration
	// stale.
	exec(`alter table public.xtea_orders add column drift_probe text`)
	plan = introspect(t)
	withExtra := rowOf(t, plan, "public.xtea_orders")
	if withExtra.State != adoption.CoverageModelled {
		t.Fatalf("after an observed column was added, xtea_orders is %q, want modelled (drift is a declared column missing from the catalog)", withExtra.State)
	}
	if len(withExtra.UnmappedInMapping) != 1 || withExtra.UnmappedInMapping[0] != "drift_probe" {
		t.Fatalf("unmappedInMapping=%v, want [drift_probe]", withExtra.UnmappedInMapping)
	}
	if got := stateOf(t, plan, "public.xtea_order_lines"); got != adoption.CoverageModelled {
		t.Fatalf("the untouched table must stay modelled, got %q", got)
	}

	// True drift: a declared column the catalog no longer has. That is the
	// direction the declaration failed to honour, and the plan must say so for
	// the table while leaving the other one alone.
	exec(`alter table public.xtea_orders drop column status`)
	plan = introspect(t)
	missing := rowOf(t, plan, "public.xtea_orders")
	if missing.State != adoption.CoverageMappedWithDrift {
		t.Fatalf("after a declared column was dropped, xtea_orders is %q, want mapped-with-drift", missing.State)
	}
	if len(missing.MissingInCatalog) != 1 || missing.MissingInCatalog[0] != "status" {
		t.Fatalf("missingInCatalog=%v, want [status]", missing.MissingInCatalog)
	}
	if got := stateOf(t, plan, "public.xtea_order_lines"); got != adoption.CoverageModelled {
		t.Fatalf("the untouched table must stay modelled, got %q", got)
	}
}
