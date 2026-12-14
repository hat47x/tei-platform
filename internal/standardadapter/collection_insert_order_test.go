package standardadapter_test

import (
	"database/sql"
	"slices"
	"testing"

	"tei/internal/database/persistence"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/standardadapter"
)

func TestCollectionInsertOrderOnSQLite(t *testing.T) {
	writer, reader := openForeignKeysCollectionDatabase(t)
	checkCollectionInsertOrder(t, writer, reader, sqlitedialect.NewDialect())
}

// The immediate self-reference makes write order observable without a trigger.
// Use a separate detail table on the existing fixture's two connections.
func checkCollectionInsertOrder(t *testing.T, writer, reader *sql.DB, dialect standardadapter.Dialect) {
	t.Helper()
	if _, err := writer.Exec("INSERT INTO courses VALUES (2, 'Other')"); err != nil {
		t.Fatal(err)
	}
	world := collectionWorld()
	world.Persistence[1].Table = "dependent_enrollments"
	world.Persistence[1].Columns[2].Column = "depends_on"
	world.Persistence[1].Columns[3].Nullability = persistence.Optional
	adapter := newCollectionWorld(t, world, writer, dialect)
	const capability = "school.enrollment.save_all_direct"
	row := func(id, dependency int64, status string) map[string]any {
		r := map[string]any{"school.enrollment.enrollment_id": id, "school.enrollment.student_id": dependency}
		if status != "" {
			r["school.enrollment.status"] = status
		}
		return r
	}
	type detail struct {
		id, parent, dependency int64
		status                 string
	}
	for _, tc := range []struct {
		name string
		rows []map[string]any
		want []detail
	}{
		{
			name: "insert before dependent update",
			rows: []map[string]any{row(20, 20, "new"), row(10, 20, "changed")},
			want: []detail{{10, 1, 20, "changed"}, {20, 1, 20, "new"}, {90, 2, 90, "other"}},
		},
		{
			name: "different columns separate insert runs",
			rows: []map[string]any{row(20, 20, "new"), row(30, 20, ""), row(40, 30, "last"), row(10, 10, "old")},
			want: []detail{{10, 1, 10, "old"}, {20, 1, 20, "new"}, {30, 1, 20, "default"}, {40, 1, 30, "last"}, {90, 2, 90, "other"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := writer.Exec(`CREATE TABLE dependent_enrollments (
				enrollment_id BIGINT PRIMARY KEY, course_id BIGINT NOT NULL REFERENCES courses(course_id),
				depends_on BIGINT NOT NULL REFERENCES dependent_enrollments(enrollment_id),
				status TEXT DEFAULT 'default')`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := writer.Exec("DROP TABLE dependent_enrollments"); err != nil {
					t.Error(err)
				}
			})
			if _, err := writer.Exec("INSERT INTO dependent_enrollments VALUES (10, 1, 10, 'old'), (90, 2, 90, 'other')"); err != nil {
				t.Fatal(err)
			}
			digest, err := adapter.StoredDigest(t.Context(), capability, int64(1))
			if err != nil {
				t.Fatal(err)
			}
			result, err := adapter.Invoke(t.Context(), capability, detailInput(digest, tc.rows))
			if err != nil || result.Outcome != "saved" {
				t.Fatalf("save in dependency order: outcome=%q err=%v", result.Outcome, err)
			}
			rows, err := reader.Query("SELECT enrollment_id, course_id, depends_on, status FROM dependent_enrollments ORDER BY enrollment_id")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var got []detail
			for rows.Next() {
				var d detail
				if err := rows.Scan(&d.id, &d.parent, &d.dependency, &d.status); err != nil {
					t.Fatal(err)
				}
				got = append(got, d)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("stored rows=%v want %v", got, tc.want)
			}
		})
	}
}
