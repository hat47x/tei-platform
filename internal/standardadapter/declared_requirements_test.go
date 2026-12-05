package standardadapter

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/core"
	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// These tests fix that the adapter REFUSES a capability whose declaration asks
// for a guarantee it does not implement.
//
// The reference fixture `reference/model-driven-pattern/workspace` declares:
//
//	capability school.enrollment.save_all {
//	    effect update school.course
//	    detailGuard digest
//	    receipt required
//	}
//
// and the derivation binds three save_collection operations to it. A single-row
// adapter that ignored those two declarations would:
//
//   - overwrite a concurrent change to the detail set, because detailGuard:digest
//     requires the caller's digest to be compared and this adapter reads no
//     detail set;
//   - let a retry resend a write, because receipt:required requires an operation
//     identity and a confirmed-result record that this adapter never writes.
//
// Both are silent data loss, so the refusal is the point of this test.

// loadModelDrivenPattern loads the fixture that declares save_all.
func loadModelDrivenPattern(t *testing.T) ir.World {
	t.Helper()
	root := t.TempDir()
	_ = root
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load model-driven-pattern workspace: %v", err)
	}
	return loaded.World
}

func openSQLite(t *testing.T) *sql.DB {
	t.Helper()
	handle, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { handle.Close() })
	return handle
}

// TestADetailGuardCapabilityIsRefused fixes the first requirement: a capability
// that declares detailGuard cannot be run by this adapter.
func TestADetailGuardCapabilityIsRefused(t *testing.T) {
	world := loadModelDrivenPattern(t)
	adapter, err := New(world, openSQLite(t), sqlitedialect.NewDialect(), "")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	// The expectation is written from the fixture's declaration above: save_all
	// declares detailGuard digest.
	_, err = adapter.Invoke(context.Background(), "school.enrollment.save_all", map[string]any{
		"school.course.course_id": "C-1",
	})
	if err == nil {
		t.Fatal("a capability declaring detailGuard must be refused by a single-row adapter")
	}
	if !contains(err.Error(), "detailGuard") {
		t.Fatalf("the refusal must name the declared guard: %v", err)
	}
	if !contains(err.Error(), "digest") {
		t.Fatalf("the refusal must name the declared digest guard: %v", err)
	}
}

// TestAReceiptCapabilityIsRefused fixes the second requirement independently, so
// removing one guard cannot make the other pass silently.
func TestAReceiptCapabilityIsRefused(t *testing.T) {
	// A hand-built capability that declares ONLY receipt, so the detailGuard
	// branch cannot be what refuses it.
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{{
				ID: "school.course",
				Attributes: []semantic.Attribute{
					{ID: "school.course.course_id", TypeRef: "std.identifier"},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID:      "school.course.save",
				Effect:  &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "school.course"},
				Receipt: semantic.ReceiptRequired,
			}},
		}},
		// A mapping is present so the adapter composes; the refusal this test
		// checks must come from the receipt declaration, not from a missing
		// mapping.
		Persistence: []persistence.Mapping{{
			ID:           "school_core.course",
			Database:     "school_core",
			SemanticData: "school.course",
			Table:        "courses",
			Columns: []persistence.ColumnMapping{
				{Attribute: "school.course.course_id", Column: "course_id", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
			},
			PrimaryKey: []core.CanonicalID{"school.course.course_id"},
		}},
	}
	adapter, err := New(world, openSQLite(t), sqlitedialect.NewDialect(), "")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "school.course.save", map[string]any{
		"school.course.course_id": "C-1",
	})
	if err == nil {
		t.Fatal("a capability declaring receipt must be refused")
	}
	if !contains(err.Error(), "receipt") {
		t.Fatalf("the refusal must name the declared receipt: %v", err)
	}
}

// TestAPlainCapabilityIsStillAccepted fixes the guard does not over-refuse: a
// capability with neither declaration still runs.
func TestAPlainCapabilityIsStillAccepted(t *testing.T) {
	world := ir.World{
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
				ID:     "school.course.register",
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "school.course"},
				// Both words the create path can answer are declared: the adapter
				// now validates them before writing, so a declaration missing one
				// is refused rather than discovered after the row changed.
				Outcomes: []semantic.Outcome{
					{Name: OutcomeCreated, Payload: "school.course"},
					{Name: OutcomeDuplicate, Payload: "school.course"},
				},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "school_core.course",
			Database:     "school_core",
			SemanticData: "school.course",
			Table:        "courses",
			Columns: []persistence.ColumnMapping{
				{Attribute: "school.course.course_id", Column: "course_id", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "school.course.title", Column: "title", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
			},
			PrimaryKey: []core.CanonicalID{"school.course.course_id"},
		}},
	}
	handle := openSQLite(t)
	if _, err := handle.Exec(`CREATE TABLE courses (course_id TEXT PRIMARY KEY, title TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	adapter, err := New(world, handle, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	result, err := adapter.Invoke(context.Background(), "school.course.register", map[string]any{
		"school.course.course_id": "C-1",
		"school.course.title":     "Algebra",
	})
	if err != nil {
		t.Fatalf("a capability with neither declaration must run: %v", err)
	}
	if result.Outcome != OutcomeCreated {
		t.Fatalf("outcome=%q, want created", result.Outcome)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
