package standardadapter_test

// SQLite half of the #8095 acceptance (a) and (b): foreign_keys=ON, a
// grandchild whose FK is ON DELETE CASCADE survives an UPDATE of its parent row
// (the row is not deleted), and a RESTRICT reference refuses the whole
// replacement so no row and no digest changes.

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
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

type eightBindSQLite struct{ *sqlitedialect.Dialect }

func (eightBindSQLite) CollectionBatchBindLimit() int { return 8 }

// The driver enforces the same small ceiling as the dialect. Two four-column
// inserts fit exactly, a third row does not. A delete fits seven keys plus
// the parent, so the eighth key tests rollback across statement boundaries.
func TestCollectionBatchesRespectTheBindLimitAndOneTransaction(t *testing.T) {
	writer, reader := openForeignKeysCollectionDatabase(t)
	ctx := t.Context()
	writer.SetMaxOpenConns(1)
	conn, err := writer.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_VARIABLE_NUMBER, 8)
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec(`INSERT INTO courses VALUES (2, 'French');
		INSERT INTO enrollments VALUES (90, 2, 900, 'other');
		WITH RECURSIVE keys(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM keys WHERE i<8)
		INSERT INTO enrollments SELECT i, 1, 100+i, 'old' FROM keys;
		INSERT INTO enrollment_links VALUES (1, 8)`); err != nil {
		t.Fatal(err)
	}
	adapter := newCollection(t, writer)
	dialect := eightBindSQLite{sqlitedialect.NewDialect()}
	adapter.Dialect = dialect
	const capability = "school.enrollment.save_all_direct"
	digest, err := adapter.StoredDigest(ctx, capability, int64(1))
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	for id := int64(11); id <= 13; id++ {
		rows = append(rows, map[string]any{
			"school.enrollment.enrollment_id": id,
			"school.enrollment.student_id":    100 + id,
			"school.enrollment.status":        "new",
		})
	}
	input := detailInput(digest, rows)
	check := func(want string) {
		t.Helper()
		var got string
		err := reader.QueryRow(`SELECT group_concat(enrollment_id || ':' || course_id, ',')
			FROM (SELECT enrollment_id, course_id FROM enrollments ORDER BY enrollment_id)`).Scan(&got)
		if err != nil || got != want {
			t.Fatalf("after save: rows=%q err=%v, want %q", got, err, want)
		}
	}
	// SQLite enforces ON DELETE RESTRICT with an internal trigger.
	_, err = adapter.Invoke(ctx, capability, input)
	var refusal *sqlite.Error
	if !errors.As(err, &refusal) || (refusal.Code() != sqlite3.SQLITE_CONSTRAINT_TRIGGER && refusal.Code() != sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY) {
		t.Fatalf("want RESTRICT on the last delete, got %v", err)
	}
	check("1:1,2:1,3:1,4:1,5:1,6:1,7:1,8:1,90:2")
	if _, err := writer.Exec("DELETE FROM enrollment_links WHERE link_id=1"); err != nil {
		t.Fatal(err)
	}
	if result, err := adapter.Invoke(ctx, capability, input); err != nil || result.Outcome != "saved" {
		t.Fatalf("retry with unchanged digest: outcome=%q err=%v", result.Outcome, err)
	}
	check("11:1,12:1,13:1,90:2")
}

// BIGINT PRIMARY KEY, unlike INTEGER PRIMARY KEY, is not the rowid alias
// in an ordinary SQLite table. Such a table can contain an unaddressable
// row even when the mapping and the DDL both say "primary key".
func TestANullStoredDetailKeyRefusesTheEntireReplacement(t *testing.T) {
	writer, reader := openCollectionDatabase(t)
	if _, err := writer.Exec(`DROP TABLE enrollments;
		CREATE TABLE enrollments (enrollment_id BIGINT PRIMARY KEY, course_id INTEGER NOT NULL,
			student_id INTEGER NOT NULL, status TEXT NOT NULL);
		INSERT INTO courses VALUES (2, 'French');
		INSERT INTO enrollments VALUES (NULL, 1, 100, 'unmatched'),
			(1, 1, 101, 'old'), (2, 2, 102, 'other')`); err != nil {
		t.Fatal(err)
	}
	adapter := newCollection(t, writer)
	const capability = "school.enrollment.save_all_direct"
	ctx := t.Context()
	digest, err := adapter.StoredDigest(ctx, capability, int64(1))
	if err != nil {
		t.Fatal(err)
	}
	if stale, err := adapter.Invoke(ctx, capability, detailInput("stale", nil)); err != nil || stale.Outcome != "conflict" {
		t.Fatalf("stale digest: outcome=%q err=%v", stale.Outcome, err)
	}
	result, err := adapter.Invoke(ctx, capability, detailInput(digest, nil))
	if err == nil || !strings.Contains(err.Error(), "null primary key") || result.Outcome == "saved" {
		t.Fatalf("empty replacement: outcome=%q err=%v, want null primary key refusal", result.Outcome, err)
	}
	var got string
	err = reader.QueryRow(`SELECT group_concat(coalesce(enrollment_id, 'null') || ':' || course_id || ':' || student_id || ':' || status, ',')
		FROM (SELECT enrollment_id, course_id, student_id, status FROM enrollments ORDER BY enrollment_id)`).Scan(&got)
	if err != nil || got != "null:1:100:unmatched,1:1:101:old,2:2:102:other" {
		t.Fatalf("refusal changed the stored rows: %q err=%v", got, err)
	}
}
