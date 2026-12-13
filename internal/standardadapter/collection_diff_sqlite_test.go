package standardadapter_test

// SQLite half of the #8095 acceptance (a) and (b): foreign_keys=ON, a
// grandchild whose FK is ON DELETE CASCADE survives an UPDATE of its parent row
// (the row is not deleted), and a RESTRICT reference refuses the whole
// replacement so no row and no digest changes.

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/standardadapter"
)

func openForeignKeysCollectionDatabase(t *testing.T) (*sql.DB, *sql.DB) {
	t.Helper()
	path := t.TempDir() + "/collection.db"
	dsn := "file:" + path + "?_pragma=foreign_keys(1)"
	writer, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	reader, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	ddl := `CREATE TABLE courses (course_id INTEGER PRIMARY KEY, course_name TEXT);
CREATE TABLE enrollments (enrollment_id INTEGER PRIMARY KEY, course_id INTEGER NOT NULL, student_id INTEGER NOT NULL, status TEXT NOT NULL);
CREATE TABLE enrollment_notes (note_id INTEGER PRIMARY KEY, enrollment_id INTEGER NOT NULL REFERENCES enrollments(enrollment_id) ON DELETE CASCADE);
CREATE TABLE enrollment_links (link_id INTEGER PRIMARY KEY, enrollment_id INTEGER NOT NULL REFERENCES enrollments(enrollment_id) ON DELETE RESTRICT);`
	if _, err := writer.Exec(ddl); err != nil {
		t.Fatalf("create tables: %v", err)
	}
	if _, err := writer.Exec(`INSERT INTO courses (course_id, course_name) VALUES (1, 'Algebra')`); err != nil {
		t.Fatalf("seed the parent: %v", err)
	}
	// A foreign key enforcement is not a PostgreSQL-only property of the
	// default SQLite connection: prove the pragma is on before relying on it.
	var foreignKeys int
	if err := writer.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Fatalf("foreign_keys=%d err=%v, want 1", foreignKeys, err)
	}
	return writer, reader
}

func TestTheKeyDiffKeepsAGrandchildUnderCascadeOnSQLite(t *testing.T) {
	writer, reader := openForeignKeysCollectionDatabase(t)
	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	for _, statement := range []string{
		`INSERT INTO enrollments VALUES (20, 1, 500, 'enrolled')`,
		`INSERT INTO enrollments VALUES (21, 1, 501, 'enrolled')`,
		`INSERT INTO enrollments VALUES (22, 1, 502, 'enrolled')`,
		`INSERT INTO enrollment_notes VALUES (1, 20)`,
	} {
		if _, err := writer.Exec(statement); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}
	result, err := adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{
		{"school.enrollment.enrollment_id": int64(20), "school.enrollment.student_id": int64(500), "school.enrollment.status": "active"},
		{"school.enrollment.enrollment_id": int64(21), "school.enrollment.student_id": int64(501), "school.enrollment.status": "enrolled"},
		{"school.enrollment.enrollment_id": int64(23), "school.enrollment.student_id": int64(503), "school.enrollment.status": "enrolled"},
	}))
	if err != nil {
		t.Fatalf("the key diff save: %v", err)
	}
	if result.Outcome != "saved" {
		t.Fatalf("outcome=%q", result.Outcome)
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE enrollment_id IN (20, 21, 22, 23)`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("rows=%d err=%v, want A/B/D (3)", count, err)
	}
	var notes int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollment_notes WHERE enrollment_id = 20`).Scan(&notes); err != nil || notes != 1 {
		t.Fatalf("A's grandchild=%d err=%v, want 1: an UPDATE of A must not delete it", notes, err)
	}
}

func TestARestrictReferenceRefusesTheWholeReplacementOnSQLite(t *testing.T) {
	writer, reader := openForeignKeysCollectionDatabase(t)
	adapter, err := standardadapter.NewCollection(collectionWorld(), writer, sqlitedialect.NewDialect(), "school_core")
	if err != nil {
		t.Fatalf("compose the collection adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	for _, statement := range []string{
		`INSERT INTO enrollments VALUES (30, 1, 510, 'enrolled')`,
		`INSERT INTO enrollments VALUES (31, 1, 511, 'enrolled')`,
		`INSERT INTO enrollments VALUES (32, 1, 512, 'enrolled')`,
		`INSERT INTO enrollment_links VALUES (1, 32)`,
	} {
		if _, err := writer.Exec(statement); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}
	// C is 32 and the replacement drops it; the RESTRICT reference refuses.
	_, err = adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{
		{"school.enrollment.enrollment_id": int64(30), "school.enrollment.student_id": int64(510), "school.enrollment.status": "active"},
		{"school.enrollment.enrollment_id": int64(31), "school.enrollment.student_id": int64(511), "school.enrollment.status": "enrolled"},
	}))
	if err == nil {
		t.Fatal("a replacement that must delete a RESTRICT-referenced row succeeded")
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE enrollment_id IN (30, 31, 32)`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("rows=%d err=%v, want the stored 3 after rollback", count, err)
	}
	digestAfter, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the digest after the refusal: %v", err)
	}
	if digestAfter != digest {
		t.Fatal("the RESTRICT refusal changed the digest")
	}
}
