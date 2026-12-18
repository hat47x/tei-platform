package standardadapter_test

import (
	"context"
	"errors"
	"testing"

	"tei/internal/core"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/failure"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

func requireUnsupported(t *testing.T, err error) {
	t.Helper()
	var refusal failure.Failure
	if !errors.As(err, &refusal) || refusal.FailureCode() != "unsupported" {
		t.Fatalf("err=%v, want an unsupported refusal", err)
	}
}

// A contract key that is not the physical primary key, and several candidate
// keys, are refused instead of writing by the primary key (#8563).
func TestUpdateIsRefusedWhenTheContractKeyIsNotThePrimaryKey(t *testing.T) {
	name := semantic.CandidateKey{ID: "school.student.by_name", Attributes: []core.CanonicalID{"school.student.full_name"}}
	// Neither is the physical primary key (student_id), so the two are ambiguous.
	id := semantic.CandidateKey{ID: "school.student.by_score", Attributes: []core.CanonicalID{"school.student.score"}}
	for _, keys := range [][]semantic.CandidateKey{{name}, {id, name}} {
		writer, reader, _ := openTestDatabase(t)
		if _, err := writer.Exec(`INSERT INTO students (student_id, full_name, status) VALUES (1, 'Ada', 'active')`); err != nil {
			t.Fatalf("seed: %v", err)
		}
		world := testWorld()
		world.Semantics[0].Data[0].CandidateKeys = keys
		adapter, err := standardadapter.New(world, writer, sqlitedialect.NewDialect(), "school_core")
		if err != nil {
			t.Fatalf("compose adapter: %v", err)
		}
		_, err = adapter.Invoke(context.Background(), "school.student.save", map[string]any{
			"school.student.student_id": int64(1),
			"school.student.full_name":  "Ada",
			"school.student.status":     "archived",
		})
		requireUnsupported(t, err)
		var status string
		if err := reader.QueryRow(`SELECT status FROM students WHERE student_id = 1`).Scan(&status); err != nil || status != "active" {
			t.Fatalf("status=%q err=%v, want the row unchanged", status, err)
		}
	}
}

// The collection save names the parent by its primary key, so a parent the
// contract identifies otherwise is refused (#8563).
func TestCollectionSaveIsRefusedWhenTheParentContractKeyIsNotThePrimaryKey(t *testing.T) {
	writer, _ := openCollectionDatabase(t)
	world := collectionWorld()
	world.Semantics[0].Data[0].CandidateKeys = []semantic.CandidateKey{
		{ID: "school.course.by_name", Attributes: []core.CanonicalID{"school.course.course_name"}},
	}
	adapter, err := standardadapter.NewCollection(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	_, err = adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	requireUnsupported(t, err)
}

// A create under a contract key other than the primary key is refused too; it
// must not insert a row the adapter cannot address by that key (#8563).
func TestCreateIsRefusedWhenTheContractKeyIsNotThePrimaryKey(t *testing.T) {
	name := semantic.CandidateKey{ID: "school.student.by_name", Attributes: []core.CanonicalID{"school.student.full_name"}}
	// Neither is the physical primary key (student_id), so the two are ambiguous.
	id := semantic.CandidateKey{ID: "school.student.by_score", Attributes: []core.CanonicalID{"school.student.score"}}
	for _, keys := range [][]semantic.CandidateKey{{name}, {id, name}} {
		writer, reader, _ := openTestDatabase(t)
		world := testWorld()
		world.Semantics[0].Data[0].CandidateKeys = keys
		adapter, err := standardadapter.New(world, writer, sqlitedialect.NewDialect(), "school_core")
		if err != nil {
			t.Fatalf("compose adapter: %v", err)
		}
		_, err = adapter.Invoke(context.Background(), "school.student.register", map[string]any{
			"school.student.student_id": int64(1),
			"school.student.full_name":  "Ada",
		})
		requireUnsupported(t, err)
		var n int
		if err := reader.QueryRow(`SELECT COUNT(*) FROM students`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("rows=%d err=%v, want none inserted", n, err)
		}
	}
}
