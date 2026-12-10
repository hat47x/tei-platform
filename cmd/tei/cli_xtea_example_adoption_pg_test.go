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

	stateOf := func(t *testing.T, plan adoption.Plan, table string) adoption.CoverageState {
		t.Helper()
		for _, row := range plan.Tables {
			if row.Table == table {
				return row.State
			}
		}
		t.Fatalf("the plan has no row for %s: %+v", table, plan.Tables)
		return ""
	}

	plan := introspect(t)
	if got := stateOf(t, plan, "public.xtea_orders"); got != adoption.CoverageModelled {
		t.Fatalf("xtea_orders is %q, want modelled: the shipped mapping and the created table must agree", got)
	}
	if got := stateOf(t, plan, "public.xtea_order_lines"); got != adoption.CoverageModelled {
		t.Fatalf("xtea_order_lines is %q, want modelled", got)
	}

	// An observed column the declaration does not map is NOT drift: the
	// declaration says what this meaning uses, and a column it leaves out is
	// a fact about the table (UnmappedInMapping), not a claim the declaration
	// failed to honour. The plan stays "modelled" and name the extra column.
	exec(`alter table public.xtea_orders add column drift_probe text`)
	plan = introspect(t)
	orderRow := adoptionRowOf(t, plan, "public.xtea_orders")
	if orderRow.State != adoption.CoverageModelled {
		t.Fatalf("after an extra column appeared, xtea_orders is %q, want modelled: an unmapped observed column is not drift (reasons=%v)",
			orderRow.State, orderRow.Reasons)
	}
	if !adoptionContains(orderRow.UnmappedInMapping, "drift_probe") {
		t.Fatalf("xtea_orders unmappedInMapping=%v does not name the extra column", orderRow.UnmappedInMapping)
	}
	if len(orderRow.MissingInCatalog) != 0 {
		t.Fatalf("xtea_orders missingInCatalog=%v, want none: the declaration still names columns the catalog has", orderRow.MissingInCatalog)
	}

	// True drift is the other direction: a column the declaration names that
	// the catalog no longer has. The plan must say so, and the untouched table
	// must stay modelled.
	exec(`alter table public.xtea_orders rename column status to status_moved`)
	plan = introspect(t)
	driftedRow := adoptionRowOf(t, plan, "public.xtea_orders")
	if driftedRow.State != adoption.CoverageMappedWithDrift {
		t.Fatalf("after a declared column disappeared, xtea_orders is %q, want mapped-with-drift (reasons=%v)",
			driftedRow.State, driftedRow.Reasons)
	}
	if !adoptionContains(driftedRow.MissingInCatalog, "status") {
		t.Fatalf("xtea_orders missingInCatalog=%v does not name the renamed column", driftedRow.MissingInCatalog)
	}
	if got := stateOf(t, plan, "public.xtea_order_lines"); got != adoption.CoverageModelled {
		t.Fatalf("the untouched table must stay modelled, got %q", got)
	}
}

// rowOf returns the plan row for one table, failing when the plan has none.
func adoptionRowOf(t *testing.T, plan adoption.Plan, table string) adoption.TableAdoption {
	t.Helper()
	for _, row := range plan.Tables {
		if row.Table == table {
			return row
		}
	}
	t.Fatalf("the plan has no row for %s: %+v", table, plan.Tables)
	return adoption.TableAdoption{}
}

// containsString reports whether values holds want.
func adoptionContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
