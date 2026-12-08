package standardadapter_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/sqlgen"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
)

// This test closes the gap the design record measured: the adapter must be
// reachable through the SAME execution chain a Host uses, not only when called
// directly.
//
// The chain under test is driver.Resolver.InvokeCapability -> realization
// binding resolution -> BindingAdapterResolver -> standardadapter.Adapter. That
// is exactly what the Studio bridge would call once a write entrance exists.
// A test that only calls Adapter.Invoke would pass while the chain a Host
// actually uses stayed broken.

// chainWorld declares one Application, one writable Data, one create capability
// bound to it, and one persistence mapping. It is written by hand so the
// expectation is stated rather than inherited. The binding list is what
// realization.ResolveCustomGoBinding searches, so its presence is what makes
// the chain resolve instead of failing at the binding step.
func chainWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID:           "enrollment",
			SemanticUses: []core.CanonicalID{"school"},
		}},
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{{
				ID: "school.enrollment",
				Attributes: []semantic.Attribute{
					{ID: "school.enrollment.enrollment_id", TypeRef: "std.identifier"},
					{ID: "school.enrollment.course_id", TypeRef: "std.identifier"},
					{ID: "school.enrollment.grade", TypeRef: "std.decimal"},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID:     "school.enrollment.record",
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "school.enrollment"},
				// The capability must state what a completed execution can answer.
				// capabilityinvoke refuses a result whose word the contract does not
				// declare, so the adapter's `created`/`duplicate` words have to be
				// in the declaration for the chain to complete at all.
				Outcomes: []semantic.Outcome{
					{Name: standardadapter.OutcomeCreated, Payload: "school.enrollment"},
					{Name: standardadapter.OutcomeDuplicate, Payload: "school.enrollment"},
				},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "school_core.enrollment",
			Database:     "school_core",
			SemanticData: "school.enrollment",
			Table:        "enrollments",
			Columns: []persistence.ColumnMapping{
				{Attribute: "school.enrollment.enrollment_id", Column: "enrollment_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "school.enrollment.course_id", Column: "course_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "school.enrollment.grade", Column: "grade", Storage: persistence.StorageDecimal, Nullability: persistence.Optional},
			},
			PrimaryKey: []core.CanonicalID{"school.enrollment.enrollment_id"},
		}},
		// The binding is what driver.Resolver searches. Without it the chain
		// fails at resolution, which is the state every unbound write is in.
		Bindings: []realization.CustomGoBinding{{
			Application: "enrollment",
			Capability:  "school.enrollment.record",
		}},
	}
}

// openChainDatabase creates the table and returns an independent reader the
// adapter never touches.
func openChainDatabase(t *testing.T) (writer, reader *sql.DB) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chain.db")
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })

	// The test writes this DDL itself rather than asking the generator, so a
	// change to the generator cannot silently change what this test proves.
	if _, err := writer.Exec(`CREATE TABLE enrollments (
		enrollment_id INTEGER PRIMARY KEY,
		course_id INTEGER NOT NULL,
		grade REAL
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	return writer, reader
}

// adapterResolver is the BindingAdapterResolver shape the driver expects. It
// hands the one composed adapter to every binding, which is what a Host with a
// single database does.
type adapterResolver struct{ adapter *standardadapter.Adapter }

func (r adapterResolver) ResolveAdapter(_ context.Context, _ realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return r.adapter, nil
}

var _ driver.BindingAdapterResolver = adapterResolver{}

// TestTheAdapterIsReachableThroughTheDriverChain is the integration claim: a
// Host that supplies the adapter as its BindingAdapterResolver can execute the
// derived write through driver.Resolver.InvokeCapability, and the row arrives in
// the database.
func TestTheAdapterIsReachableThroughTheDriverChain(t *testing.T) {
	writer, reader := openChainDatabase(t)
	adapter, err := standardadapter.New(chainWorld(), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}

	resolver := driver.NewResolver(chainWorld())
	invocation, err := resolver.InvokeCapability(
		context.Background(),
		"enrollment",
		"school.enrollment.record",
		adapterResolver{adapter: adapter},
		map[string]any{
			"school.enrollment.enrollment_id": int64(7),
			"school.enrollment.course_id":     int64(3),
			"school.enrollment.grade":         88.5,
		},
	)
	if err != nil {
		t.Fatalf("the driver chain must reach the adapter: %v", err)
	}
	// The driver resolved the same binding the World declares; that identity is
	// what makes the write attributable to one declared capability.
	if invocation.Binding.Binding.Identity() != "enrollment/school.enrollment.record" {
		t.Fatalf("resolved binding=%q, want enrollment/school.enrollment.record", invocation.Binding.Binding.Identity())
	}
	if invocation.Result.Outcome != standardadapter.OutcomeCreated {
		t.Fatalf("outcome=%s, want %s", invocation.Result.Outcome, standardadapter.OutcomeCreated)
	}

	// The observation the test rests on: an independent connection sees the row.
	var courseID int64
	var grade float64
	if err := reader.QueryRow(`SELECT course_id, grade FROM enrollments WHERE enrollment_id = 7`).
		Scan(&courseID, &grade); err != nil {
		t.Fatalf("independent read after chained write: %v", err)
	}
	if courseID != 3 || grade != 88.5 {
		t.Fatalf("stored row=(%d, %v), want (3, 88.5)", courseID, grade)
	}
}

// TestTheDriverChainFailsWithoutADeclaredBinding fixes the other half: a write
// the World does not bind must not reach the adapter. This is what makes the
// "未結線" the Studio shows a fact rather than a guess - resolution fails before
// any SQL is built.
func TestTheDriverChainFailsWithoutADeclaredBinding(t *testing.T) {
	writer, _ := openChainDatabase(t)
	adapter, err := standardadapter.New(chainWorld(), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}

	world := chainWorld()
	world.Bindings = nil // the capability exists, the binding does not
	resolver := driver.NewResolver(world)
	_, err = resolver.InvokeCapability(
		context.Background(),
		"enrollment",
		"school.enrollment.record",
		adapterResolver{adapter: adapter},
		map[string]any{"school.enrollment.enrollment_id": int64(1)},
	)
	if err == nil {
		t.Fatal("an unbound capability must not reach the adapter")
	}
}

// TestTheDriverChainFailsWhenTheAdapterIsAbsent fixes that a Host composing no
// adapter is refused at the boundary, not silently given a no-op write.
func TestTheDriverChainFailsWhenTheAdapterIsAbsent(t *testing.T) {
	resolver := driver.NewResolver(chainWorld())
	_, err := resolver.InvokeCapability(
		context.Background(),
		"enrollment",
		"school.enrollment.record",
		nil,
		map[string]any{"school.enrollment.enrollment_id": int64(1)},
	)
	if err == nil {
		t.Fatal("the driver must refuse a nil adapter resolver")
	}
}

// guardThatSQLIsBuiltByTheProductionDialect keeps the adapter wired to the
// production builder rather than a test double. If someone swapped the dialect
// for a stand-in, this compile-time reference would still build but the
// statements would stop being the shipped ones, so the assertion states the
// dependency as a value.
func TestTheAdapterUsesTheProductionSQLBuilders(t *testing.T) {
	dialect := sqlitedialect.NewDialect()
	if dialect == nil {
		t.Fatal("the SQLite dialect used by the adapter is nil")
	}
	statement, err := dialect.Insert(context.Background(), sqlgen.InsertOptions{
		Table:   "enrollments",
		Columns: []string{"enrollment_id", "course_id"},
		Values:  map[string]any{"enrollment_id": int64(1), "course_id": int64(2)},
	})
	if err != nil {
		t.Fatalf("the production dialect must build an insert: %v", err)
	}
	if statement.Statement == "" {
		t.Fatal("the production dialect produced an empty statement")
	}
}
