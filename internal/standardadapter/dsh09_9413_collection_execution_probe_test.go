package standardadapter_test

import (
	"context"
	"database/sql"
	"testing"

	sqlitedialect "tei/internal/database/sqlgen/sqlite"
)

// DSH-09 #9413 finding 3: the surface can derive a save_collection for a
// detail Data with no writer or a writer in another database. The actual
// collection execution boundary must refuse before writing any row.
func TestDSH09ProbeCollectionExecutionContextRefusesWithoutDML(t *testing.T) {
	for _, mode := range []string{"detail-writer-0", "detail-writer-other-db"} {
		t.Run(mode, func(t *testing.T) {
			world := collectionWorld()
			detail := -1
			for i := range world.Persistence {
				if world.Persistence[i].SemanticData == "school.enrollment" {
					detail = i
				}
			}
			if detail < 0 {
				t.Fatal("fixture has no enrollment mapping")
			}
			if mode == "detail-writer-0" {
				world.Persistence = append(world.Persistence[:detail], world.Persistence[detail+1:]...)
			} else {
				world.Persistence[detail].Database = "school_detail_core"
			}
			writer, reader := openCollectionDatabase(t)
			adapter := newCollectionWorld(t, world, writer, sqlitedialect.NewDialect())
			before := countEnrollmentRows(t, reader)
			_, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct",
				detailInput("deadbeef", []map[string]any{{
					"school.enrollment.enrollment_id": int64(11),
					"school.enrollment.student_id":    int64(501),
					"school.enrollment.status":        "enrolled",
				}}))
			if err == nil {
				t.Fatal("the actual collection execution boundary accepted missing/other-DB detail mapping")
			}
			after := countEnrollmentRows(t, reader)
			t.Logf("%s: execution refused: %v; enrollment rows before=%d after=%d", mode, err, before, after)
			if before != after {
				t.Fatalf("refused collection execution changed enrollment rows: before=%d after=%d", before, after)
			}
		})
	}
}

func countEnrollmentRows(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("select count(*) from enrollments").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
