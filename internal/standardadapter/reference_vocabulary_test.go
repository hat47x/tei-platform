package standardadapter_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
	"tei/internal/workspace"
)

// These tests fix what the adapter does against the REAL reference workspace, and
// they were rewritten after measurement showed an earlier version asserted
// something the contract does not support.
//
// Measured from `reference/model-driven-pattern/workspace`:
//
//	roster.update.school.student       updateScope derived=TRUE  [school.student.status]
//	courses.update.school.student      updateScope derived=FALSE (no reason to allow)
//	enrollments.update.school.student  updateScope derived=FALSE
//	all three: outcomes = conflict, saved; binding = school.student.save
//
// The capability declares `saved`, not the adapter's default `updated`. That is
// why a Host must configure the vocabulary, and why the adapter refuses an
// undeclared word instead of answering one the contract does not carry.
//
// An earlier version of this file tried to run `sales.order.cancel` in
// reference/standard-crud and expected `cancelled`. Measurement showed that
// operation derives NO writable scope, so the adapter now refuses it before any
// vocabulary is consulted. That test asserted a write the contract does not
// permit; it was replaced by the two tests below.

func referenceModelDrivenRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// openModelDrivenDatabase creates the table the fixture's mapping names. SQLite
// has no schema qualifier, so a file is attached as `public`.
func openModelDrivenDatabase(t *testing.T) (writer, reader *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "school.db")
	publicPath := filepath.Join(dir, "public.db")
	writer, err := sql.Open("sqlite", mainPath)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	if _, err := writer.Exec(`ATTACH DATABASE ? AS public`, publicPath); err != nil {
		t.Fatalf("attach public schema: %v", err)
	}
	// The columns mirror the fixture's persistence mapping for school.student.
	if _, err := writer.Exec(`CREATE TABLE public.school_students (
		student_id bigint PRIMARY KEY,
		class_id bigint,
		full_name text,
		score numeric,
		status text
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	reader, err = sql.Open("sqlite", mainPath)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	if _, err := reader.Exec(`ATTACH DATABASE ? AS public`, publicPath); err != nil {
		t.Fatalf("attach public schema on the reader: %v", err)
	}
	return writer, reader
}

type modelDrivenResolver struct{ adapter *standardadapter.Adapter }

func (r modelDrivenResolver) ResolveAdapter(_ context.Context, _ realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return r.adapter, nil
}

// TestTheReferenceFixtureVocabularyIsHonoured fixes that the adapter answers the
// word the capability DECLARES. `school.student.save` declares `saved`, so a Host
// configured with that word completes, and the row changes.
func TestTheReferenceFixtureVocabularyIsHonoured(t *testing.T) {
	loaded, err := workspace.Load(referenceModelDrivenRoot(t))
	if err != nil {
		t.Fatalf("load reference model-driven-pattern: %v", err)
	}
	writer, reader := openModelDrivenDatabase(t)
	adapter, err := standardadapter.New(loaded.World, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	// The fixture's declared word for a completed update is `saved`.
	adapter.OutcomeWords = standardadapter.Outcomes{
		Created:   "created",
		Updated:   "saved",
		Conflict:  "conflict",
		Duplicate: "duplicate",
	}

	if _, err := writer.Exec(
		`INSERT INTO public.school_students (student_id, full_name, score, status) VALUES (1, 'Ada Lovelace', 91, 'pending')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}

	// The binding the derivation names for roster's update is school.student.save.
	if binding := derivedUpdateBinding(t, "roster"); binding != "school.student.save" {
		t.Fatalf("roster update binding=%q, want school.student.save", binding)
	}

	resolver := driver.NewResolver(loaded.World)
	invocation, err := resolver.InvokeCapability(
		context.Background(), "roster", "school.student.save",
		modelDrivenResolver{adapter: adapter},
		map[string]any{
			"school.student.student_id":      int64(1),
			"school.student.status":          "active",
			"expected:school.student.status": "pending",
		},
	)
	if err != nil {
		t.Fatalf("the fixture's declared vocabulary must be honoured: %v", err)
	}
	if invocation.Result.Outcome != "saved" {
		t.Fatalf("outcome=%q, want the declared word \"saved\"", invocation.Result.Outcome)
	}

	var status sql.NullString
	if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if !status.Valid || status.String != "active" {
		t.Fatalf("status=%v, want active", status)
	}
}

// TestAnUndeclaredWordIsRefused fixes the other direction: the adapter defaults
// to `updated`, which `school.student.save` does NOT declare, so the write is
// refused and the row is unchanged.
func TestAnUndeclaredWordIsRefused(t *testing.T) {
	loaded, err := workspace.Load(referenceModelDrivenRoot(t))
	if err != nil {
		t.Fatalf("load reference model-driven-pattern: %v", err)
	}
	writer, reader := openModelDrivenDatabase(t)
	adapter, err := standardadapter.New(loaded.World, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	if adapter.OutcomeWords.Updated != "" {
		t.Fatalf("this test needs the package default, got %q", adapter.OutcomeWords.Updated)
	}
	if _, err := writer.Exec(
		`INSERT INTO public.school_students (student_id, full_name, score, status) VALUES (1, 'Ada Lovelace', 91, 'pending')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
		"school.student.student_id":      int64(1),
		"school.student.status":          "active",
		"expected:school.student.status": "pending",
	})
	if err == nil {
		t.Fatal("an undeclared outcome word must be refused instead of emitted")
	}
	if !strings.Contains(err.Error(), "does not declare outcome") {
		t.Fatalf("the refusal must name the vocabulary mismatch: %v", err)
	}
	var status sql.NullString
	if err := reader.QueryRow(`SELECT status FROM public.school_students WHERE student_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if !status.Valid || status.String != "pending" {
		t.Fatalf("a refused write changed the row: status=%v, want pending", status)
	}
}

// TestAWriteToADataWithNoWritableContractIsRefused fixes the boundary the scope
// measurement exposed: a capability may exist and declare an update effect while
// no required Contract grants a write of any attribute that the mapping stores.
// The derivation then reports updateScope.derived=false and this adapter must
// refuse, rather than infer a scope from whatever the caller sent.
//
// The world is built by hand so the expectation is stated: the Contract reads the
// Data but writes nothing of it.
func TestAWriteToADataWithNoWritableContractIsRefused(t *testing.T) {
	world := ir.World{
		Applications: []application.Application{{
			ID:           "reader",
			SemanticUses: []core.CanonicalID{"school"},
			Databases: []application.DatabaseRequirement{{
				Alias:          "school",
				TargetDatabase: "school_core",
				Access:         "read-write",
				RequiredContracts: []database.ContractRequirement{{
					ContractID:      "school_core.course",
					CompatibleMajor: 1,
				}},
			}},
		}},
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{{
				ID: "school.course",
				Attributes: []semantic.Attribute{
					{ID: "school.course.course_id", TypeRef: "std.identifier"},
					{ID: "school.course.title", TypeRef: "std.text"},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID:     "school.course.rename",
				Inputs: []semantic.Parameter{{Name: "course", Type: "school.course"}},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.course"},
				Outcomes: []semantic.Outcome{
					{Name: standardadapter.OutcomeUpdated, Payload: "school.course"},
					{Name: standardadapter.OutcomeConflict, Payload: "school.course"},
				},
			}},
		}},
		// The Contract reads the Data and writes NOTHING of it.
		Databases: []database.Database{{
			ID: "school_core",
			Contracts: []database.Contract{{
				ID:      "school_core.course",
				Version: database.ContractVersion{Major: 1},
				Reads:   []core.CanonicalID{"school.course"},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "school_core.course",
			Database:     "school_core",
			SemanticData: "school.course",
			Table:        "courses",
			Columns: []persistence.ColumnMapping{
				{Attribute: "school.course.course_id", Column: "course_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "school.course.title", Column: "title", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
			},
			PrimaryKey: []core.CanonicalID{"school.course.course_id"},
		}},
		Bindings: []realization.CustomGoBinding{{
			Application: "reader",
			Capability:  "school.course.rename",
		}},
	}
	writer, _ := openModelDrivenDatabase(t)
	if _, err := writer.Exec(`CREATE TABLE IF NOT EXISTS public.courses (course_id bigint PRIMARY KEY, title text)`); err != nil {
		t.Fatalf("create courses: %v", err)
	}
	adapter, err := standardadapter.New(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.course.rename", map[string]any{
		"school.course.course_id": int64(1),
		"school.course.title":     "Algebra",
	})
	if err == nil {
		t.Fatal("an update of a Data whose Contract grants no write must be refused")
	}
	if !strings.Contains(err.Error(), "writable scope") {
		t.Fatalf("the refusal must name the missing scope: %v", err)
	}
}

// derivedUpdateBinding reads the binding the derivation named, so the
// expectation comes from the fixture rather than from this test's guess.
func derivedUpdateBinding(t *testing.T, application string) string {
	t.Helper()
	surface, err := operations.SurfaceWorkspace(referenceModelDrivenRoot(t), application)
	if err != nil {
		t.Fatalf("derive surface: %v", err)
	}
	for _, operation := range surface.Operations {
		if operation.ID == application+".update.school.student" {
			return operation.Binding
		}
	}
	t.Fatalf("the fixture no longer derives %s.update.school.student", application)
	return ""
}

var _ = core.CanonicalID("")
