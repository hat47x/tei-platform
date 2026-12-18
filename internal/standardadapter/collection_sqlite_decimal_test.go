package standardadapter_test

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
	"tei/internal/standardadapter"
)

// TestASQLiteDetailSetWithADecimalIsReadable asks the SQLite half of the same
// question the PostgreSQL all-storage test asks. The adapter reads a value the
// canonical form wants as text by casting the column, and the cast it writes is
// PostgreSQL syntax; SQLite spells the same cast differently. A detail set that
// declares a decimal must still be readable on SQLite, because the adapter is
// composed with a SQLite dialect by callers (see the #8095 SQLite tests).
// decimalCollectionWorld is the collection fixture with one decimal attribute
// added to the detail Data, mapped onto a SQLite table that keeps the value as
// exact text.
func decimalCollectionWorld() ir.World {
	world := collectionWorld()
	for i := range world.Persistence {
		if world.Persistence[i].SemanticData != "school.enrollment" {
			continue
		}
		world.Persistence[i].Table = "decimal_enrollments"
		world.Persistence[i].Columns = append(world.Persistence[i].Columns,
			persistence.ColumnMapping{Attribute: "school.enrollment.score", Column: "score", Storage: persistence.StorageDecimal, Nullability: persistence.Required})
	}
	for i := range world.Semantics {
		for j := range world.Semantics[i].Data {
			if world.Semantics[i].Data[j].ID != "school.enrollment" {
				continue
			}
			world.Semantics[i].Data[j].Attributes = append(world.Semantics[i].Data[j].Attributes,
				semantic.Attribute{ID: core.CanonicalID("school.enrollment.score"), TypeRef: "std.decimal"})
		}
	}
	return world
}

func TestASQLiteDetailSetWithADecimalIsReadable(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/sqlite_decimal.db"
	dsn := "file:" + path + "?_pragma=foreign_keys(1)"
	writer, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	writer.SetMaxOpenConns(1)
	t.Cleanup(func() { writer.Close() })
	if _, err := writer.ExecContext(ctx, `
		CREATE TABLE courses (course_id INTEGER PRIMARY KEY, course_name TEXT);
		CREATE TABLE decimal_enrollments (
			enrollment_id INTEGER PRIMARY KEY,
			course_id INTEGER NOT NULL,
			student_id INTEGER NOT NULL,
			status TEXT NOT NULL,
			-- SQLite keeps a decimal's exact text, which is what the canonical
			-- form takes.
			score TEXT NOT NULL
		);
		INSERT INTO courses (course_id, course_name) VALUES (1, 'Algebra');
		INSERT INTO decimal_enrollments VALUES (10, 1, 500, 'enrolled', '7.50');
	`); err != nil {
		t.Fatalf("create the SQLite fixture: %v", err)
	}

	world := decimalCollectionWorld()
	adapter, err := standardadapter.NewCollection(world, writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the SQLite collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}

	digest, err := adapter.StoredDigest(ctx, "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("a SQLite detail set declaring a decimal could not be digested: %v", err)
	}
	if digest == "" {
		t.Fatalf("empty digest")
	}
	t.Logf("a SQLite detail set declaring a decimal was digested: %s", digest)
}
