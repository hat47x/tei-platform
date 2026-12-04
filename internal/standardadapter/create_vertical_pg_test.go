package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
	"tei/internal/workspace"
)

// This is the CREATE vertical through the real reference workspace and real
// PostgreSQL. An earlier round proved the UPDATE vertical, then measurement
// showed that every bound update derives either a narrow scope or none at all,
// so the genuinely executable write path in the reference is CREATE.
//
// The chain here is the one a Host uses:
//
//	workspace.Load            real reference/model-driven-pattern/workspace
//	driver.Resolver           resolves roster.create.school.student
//	standardadapter (pgx)     writes through the production PostgreSQL dialect
//	independent pgx pool      reads the row back
//
// Opt-in, and it creates and drops public.school_students in the named database.

func referenceModelDrivenRootForPG(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

type pgSingleAdapter struct{ adapter *standardadapter.Adapter }

func (s pgSingleAdapter) ResolveAdapter(_ context.Context, _ realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return s.adapter, nil
}

// TestTheReferenceCreatePathRunsAgainstRealPostgres is the create vertical.
func TestTheReferenceCreatePathRunsAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_CREATE_PG_DSN")
	if dsn == "" {
		t.Skip("create vertical evidence unavailable: TEI_CREATE_PG_DSN unset")
	}
	if os.Getenv("TEI_CREATE_PG_CONFIRM_ISOLATED") != "tei_create_e2e" {
		t.Fatal("refusing to create public.school_students without the explicit disposable database confirmation")
	}

	loaded, err := workspace.Load(referenceModelDrivenRootForPG(t))
	if err != nil {
		t.Fatalf("load reference model-driven-pattern: %v", err)
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	// The independent observation: the adapter never uses this pool.
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })

	ctx := context.Background()
	if _, err := writer.ExecContext(ctx, `DROP TABLE IF EXISTS public.school_students`); err != nil {
		t.Fatalf("drop leftover table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.school_students`)
	})
	// The DDL is written by this test, not generated, so a change to the
	// generator cannot silently change what this test proves. The columns mirror
	// the fixture's persistence mapping for school.student.
	if _, err := writer.ExecContext(ctx, `CREATE TABLE public.school_students (
		student_id bigint PRIMARY KEY,
		class_id bigint,
		full_name text,
		score numeric,
		status text
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	adapter, err := standardadapter.New(loaded.World, writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	// school.student.register declares created/duplicate, which are the adapter
	// defaults; no configuration is needed for this path - unlike the update
	// capabilities, which declare `saved` or `cancelled`.
	if adapter.OutcomeWords.Created != "" || adapter.OutcomeWords.Duplicate != "" {
		t.Fatal("this test needs the package defaults for create")
	}

	// The binding the derivation names for roster's create.
	if binding := derivedCreateBinding(t, "roster"); binding != "school.student.register" {
		t.Fatalf("roster create binding=%q, want school.student.register", binding)
	}

	resolver := driver.NewResolver(loaded.World)
	invocation, err := resolver.InvokeCapability(
		ctx, "roster", "school.student.register",
		pgSingleAdapter{adapter: adapter},
		map[string]any{
			"school.student.student_id": int64(1),
			"school.student.class_id":   int64(3),
			"school.student.full_name":  "Ada Lovelace",
			"school.student.score":      "91.5",
			"school.student.status":     "enrolled",
		},
	)
	if err != nil {
		t.Fatalf("the create must complete against PostgreSQL: %v", err)
	}
	if invocation.Result.Outcome != standardadapter.OutcomeCreated {
		t.Fatalf("outcome=%q, want created", invocation.Result.Outcome)
	}

	// The observation: an independent connection sees the row the chain wrote.
	var fullName, status string
	var classID int64
	var score string
	if err := reader.QueryRowContext(ctx,
		`SELECT class_id, full_name, score::text, status FROM public.school_students WHERE student_id = 1`).
		Scan(&classID, &fullName, &score, &status); err != nil {
		t.Fatalf("independent read after create: %v", err)
	}
	if classID != 3 || fullName != "Ada Lovelace" || status != "enrolled" {
		t.Fatalf("stored row=(%d, %q, %q), want (3, \"Ada Lovelace\", \"enrolled\")", classID, fullName, status)
	}
	// The score is a decimal; comparing its text form keeps this independent of
	// the numeric formatting the driver chooses.
	if score != "91.5" {
		t.Fatalf("score=%q, want \"91.5\"", score)
	}

	// Duplicate through the same chain: a declared business outcome, and the
	// first row is unchanged.
	invocation, err = resolver.InvokeCapability(
		ctx, "roster", "school.student.register",
		pgSingleAdapter{adapter: adapter},
		map[string]any{
			"school.student.student_id": int64(1),
			"school.student.full_name":  "Grace Hopper",
		},
	)
	if err != nil {
		t.Fatalf("a duplicate key must be an outcome, not an execution error: %v", err)
	}
	if invocation.Result.Outcome != standardadapter.OutcomeDuplicate {
		t.Fatalf("duplicate outcome=%q, want duplicate", invocation.Result.Outcome)
	}
	if err := reader.QueryRowContext(ctx,
		`SELECT full_name FROM public.school_students WHERE student_id = 1`).Scan(&fullName); err != nil {
		t.Fatalf("independent read after duplicate: %v", err)
	}
	if fullName != "Ada Lovelace" {
		t.Fatalf("a refused duplicate changed the row: %q", fullName)
	}
}

// derivedCreateBinding reads the binding the derivation named for a create, so the
// expectation comes from the fixture rather than from this test's guess.
func derivedCreateBinding(t *testing.T, application string) string {
	t.Helper()
	surface, err := operations.SurfaceWorkspace(referenceModelDrivenRootForPG(t), application)
	if err != nil {
		t.Fatalf("derive surface: %v", err)
	}
	for _, operation := range surface.Operations {
		if operation.ID == application+".create.school.student" {
			return operation.Binding
		}
	}
	t.Fatalf("the fixture no longer derives %s.create.school.student", application)
	return ""
}
