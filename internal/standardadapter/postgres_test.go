package standardadapter_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
)

// This is the REAL PostgreSQL half of the adapter's acceptance. The SQLite test
// in adapter_test.go proves the write logic; this proves the same adapter
// against the provider the product actually ships, using the production
// PostgreSQL dialect rather than a stand-in.
//
// It is opt-in and requires a disposable database the caller names explicitly.
// Never point it at a live database: it creates and drops public.adapter_students.
//
//	CREATE DATABASE tei_adapter_e2e;
//	TEI_ADAPTER_PG_DSN='postgres://.../tei_adapter_e2e?sslmode=disable' \
//	  TEI_ADAPTER_PG_CONFIRM_ISOLATED=tei_adapter_e2e \
//	  go test ./internal/standardadapter -run TestTheAdapterWritesAgainstRealPostgres -v
func TestTheAdapterWritesAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_ADAPTER_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADAPTER_PG_DSN unset")
	}
	if os.Getenv("TEI_ADAPTER_PG_CONFIRM_ISOLATED") != "tei_adapter_e2e" {
		t.Fatal("refusing to create public.adapter_students without the explicit disposable database confirmation")
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	// The read that proves the write is a second connection pool, so it does not
	// share the adapter's session or its transaction.
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })

	ctx := context.Background()
	if _, err := writer.ExecContext(ctx, `DROP TABLE IF EXISTS public.adapter_students`); err != nil {
		t.Fatalf("drop leftover table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.adapter_students`)
	})
	// The DDL is written by this test, not generated, so a change to the
	// generator cannot silently change what this test proves. The columns and
	// their nullability mirror the mapping below.
	if _, err := writer.ExecContext(ctx, `CREATE TABLE public.adapter_students (
		student_id bigint PRIMARY KEY,
		full_name text NOT NULL,
		score bigint
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	adapter, err := standardadapter.New(pgTestWorld(), writer, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}

	// create: the declared outcome, and an independent read sees the values.
	result, err := adapter.Invoke(ctx, "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
		"school.student.score":      int64(91),
	})
	if err != nil {
		t.Fatalf("create must complete against PostgreSQL: %v", err)
	}
	if result.Mode != capabilityinvoke.ResultOutcome || result.Outcome != standardadapter.OutcomeCreated {
		t.Fatalf("create outcome=%s/%s, want outcome/created", result.Mode, result.Outcome)
	}
	var fullName string
	var score int64
	if err := reader.QueryRowContext(ctx,
		`SELECT full_name, score FROM public.adapter_students WHERE student_id = 1`).
		Scan(&fullName, &score); err != nil {
		t.Fatalf("independent read after create: %v", err)
	}
	if fullName != "Ada Lovelace" || score != 91 {
		t.Fatalf("stored row=(%q, %d), want (\"Ada Lovelace\", 91)", fullName, score)
	}

	// duplicate: a unique violation is the declared `duplicate` outcome, and the
	// first row is unchanged. This is the PostgreSQL error path, which reports a
	// violation differently from SQLite - that difference is why the dialect
	// owns IsUniqueViolation.
	result, err = adapter.Invoke(ctx, "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Grace Hopper",
		"school.student.score":      int64(88),
	})
	if err != nil {
		t.Fatalf("a duplicate key must be an outcome, not an execution error: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeDuplicate {
		t.Fatalf("duplicate outcome=%s, want duplicate", result.Outcome)
	}
	if err := reader.QueryRowContext(ctx,
		`SELECT full_name FROM public.adapter_students WHERE student_id = 1`).Scan(&fullName); err != nil {
		t.Fatalf("independent read after duplicate: %v", err)
	}
	if fullName != "Ada Lovelace" {
		t.Fatalf("a refused duplicate changed the row: %q", fullName)
	}

	// A stated version this mapping cannot compare is refused before any
	// statement: xmin shows that the row was not even rewritten.
	var before, after string
	const rowState = `SELECT concat_ws('/', xmin, full_name, score) FROM public.adapter_students WHERE student_id = 1`
	if err := reader.QueryRowContext(ctx, rowState).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.Invoke(ctx, "school.student.save", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.score":      int64(97),
		"expectedVersion":           "3",
	}); err == nil || !strings.Contains(err.Error(), "declares no version") {
		t.Fatalf("a version that is not compared was accepted: %v", err)
	}
	if err := reader.QueryRowContext(ctx, rowState).Scan(&after); err != nil || after != before {
		t.Fatalf("the refused update changed the row: %q -> %q (%v)", before, after, err)
	}

	// update with expected state: a stale caller is refused and the row keeps the
	// other writer's value; a matching caller is applied.
	if _, err := adapter.Invoke(ctx, "school.student.save", map[string]any{
		"school.student.student_id":     int64(1),
		"school.student.score":          int64(97),
		"expected:school.student.score": int64(91),
	}); err != nil {
		t.Fatalf("second writer: %v", err)
	}
	result, err = adapter.Invoke(ctx, "school.student.save", map[string]any{
		"school.student.student_id":     int64(1),
		"school.student.score":          int64(80),
		"expected:school.student.score": int64(91),
	})
	if err != nil {
		t.Fatalf("a stale expectation is an outcome, not an execution error: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeConflict {
		t.Fatalf("stale update outcome=%s, want conflict", result.Outcome)
	}
	if err := reader.QueryRowContext(ctx,
		`SELECT score FROM public.adapter_students WHERE student_id = 1`).Scan(&score); err != nil {
		t.Fatalf("independent read after stale update: %v", err)
	}
	if score != 97 {
		t.Fatalf("a refused stale update changed the row: score=%d, want 97", score)
	}

	result, err = adapter.Invoke(ctx, "school.student.save", map[string]any{
		"school.student.student_id":     int64(1),
		"school.student.score":          int64(80),
		"expected:school.student.score": int64(97),
	})
	if err != nil {
		t.Fatalf("matching expectation: %v", err)
	}
	if result.Outcome != standardadapter.OutcomeUpdated {
		t.Fatalf("matching expected state outcome=%s, want updated", result.Outcome)
	}
	if err := reader.QueryRowContext(ctx,
		`SELECT score FROM public.adapter_students WHERE student_id = 1`).Scan(&score); err != nil {
		t.Fatalf("independent read after matching update: %v", err)
	}
	if score != 80 {
		t.Fatalf("matching expected state was not applied: score=%d, want 80", score)
	}
}

// pgTestWorld declares the same shape the SQLite test uses, with the outcome
// vocabulary the adapter answers. It is written by hand so the expectation is
// stated rather than inherited from a fixture.
func pgTestWorld() ir.World {
	// The Application, its required Contract, and the binding are what the
	// operation-contract derivation needs: the update's writable scope comes
	// from the Contract's `write` declaration (score, which is what this test
	// changes), and the surface binds a capability only when it names the Data
	// in an input. Without these the scope derives false and every update is
	// refused - the state the reference workspace's courses/enrollments are in.
	return ir.World{
		Applications: []application.Application{{
			ID:           "school",
			SemanticUses: []core.CanonicalID{"school"},
			Databases: []application.DatabaseRequirement{{
				Alias:          "school",
				TargetDatabase: "school_core",
				Access:         "read-write",
				RequiredContracts: []database.ContractRequirement{{
					ContractID:      "school_core.student",
					CompatibleMajor: 1,
				}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{{
				ID: "school.student",
				Attributes: []semantic.Attribute{
					{ID: "school.student.student_id", TypeRef: "std.identifier"},
					{ID: "school.student.full_name", TypeRef: "std.text"},
					{ID: "school.student.score", TypeRef: "std.integer"},
				},
			}},
			Capabilities: []semantic.Capability{
				{
					ID:     "school.student.register",
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "school.student"},
					Inputs: []semantic.Parameter{{Name: "student", Type: "school.student"}},
					Outcomes: []semantic.Outcome{
						{Name: standardadapter.OutcomeCreated, Payload: "school.student"},
						{Name: standardadapter.OutcomeDuplicate, Payload: "school.student"},
					},
				},
				{
					ID:     "school.student.save",
					Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.student"},
					Inputs: []semantic.Parameter{{Name: "student", Type: "school.student"}},
					Outcomes: []semantic.Outcome{
						{Name: standardadapter.OutcomeUpdated, Payload: "school.student"},
						{Name: standardadapter.OutcomeConflict, Payload: "school.student"},
					},
				},
			},
		}},
		Databases: []database.Database{{
			ID: "school_core",
			Contracts: []database.Contract{{
				ID:      "school_core.student",
				Version: database.ContractVersion{Major: 1},
				Reads:   []core.CanonicalID{"school.student"},
				Writes:  []core.CanonicalID{"school.student.score"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "school_core.student",
			Database:     "school_core",
			SemanticData: "school.student",
			Table:        "public.adapter_students",
			Columns: []persistence.ColumnMapping{
				{Attribute: "school.student.student_id", Column: "student_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "school.student.full_name", Column: "full_name", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "school.student.score", Column: "score", Storage: persistence.StorageInt64, Nullability: persistence.Optional},
			},
			PrimaryKey: []core.CanonicalID{"school.student.student_id"},
		}},
		Bindings: []realization.CustomGoBinding{{
			Application: "school",
			Capability:  "school.student.save",
		}},
	}
}
