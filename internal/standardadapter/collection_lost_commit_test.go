package standardadapter_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"tei/internal/failure"
)

// lostAnswer commits for real and then reports an error, which is what a caller
// sees when the answer to a commit is lost.
type lostAnswer struct {
	inner driver.Driver
	dsn   string
}

func (l lostAnswer) Connect(context.Context) (driver.Conn, error) {
	conn, err := l.inner.Open(l.dsn)
	return lostAnswerConn{conn}, err
}
func (l lostAnswer) Driver() driver.Driver { return l.inner }

type lostAnswerConn struct{ driver.Conn }

func (c lostAnswerConn) Begin() (driver.Tx, error) {
	tx, err := c.Conn.Begin()
	return lostAnswerTx{tx}, err
}

type lostAnswerTx struct{ driver.Tx }

func (t lostAnswerTx) Commit() error {
	if err := t.Tx.Commit(); err != nil {
		return err
	}
	return errors.New("connection lost before the commit answer arrived")
}

func TestALostCommitAnswerIsAnUnknownEffect(t *testing.T) {
	writer, reader := openCollectionDatabase(t)
	var path string
	if err := writer.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		t.Fatalf("locate the database: %v", err)
	}
	lossy := sql.OpenDB(lostAnswer{inner: writer.Driver(), dsn: path})
	t.Cleanup(func() { lossy.Close() })
	adapter := newCollection(t, lossy)
	digest, err := adapter.StoredDigest(context.Background(), "school.enrollment.save_all_direct", int64(1))
	if err != nil {
		t.Fatalf("read the stored digest: %v", err)
	}

	_, err = adapter.Invoke(context.Background(), "school.enrollment.save_all_direct", detailInput(digest, []map[string]any{
		{"school.enrollment.enrollment_id": int64(11), "school.enrollment.student_id": int64(501), "school.enrollment.status": "enrolled"},
	}))
	if lookupFirst, unknown := failure.RecoveryConstraints(err); !lookupFirst || !unknown {
		t.Fatalf("lookupFirst=%t effectUnknown=%t err=%v, want both", lookupFirst, unknown, err)
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM enrollments WHERE course_id = 1`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("independent read: rows=%d err=%v, want the 1 row that did commit", count, err)
	}
}

// The single-row Adapter shares the commit boundary, so it states the same.
func TestALostCommitAnswerOnASingleRowWriteIsAnUnknownEffect(t *testing.T) {
	writer, reader, path := openTestDatabase(t)
	lossy := sql.OpenDB(lostAnswer{inner: writer.Driver(), dsn: path})
	t.Cleanup(func() { lossy.Close() })

	_, err := newAdapter(t, lossy).Invoke(context.Background(), "school.student.register", map[string]any{
		"school.student.student_id": int64(1),
		"school.student.full_name":  "Ada Lovelace",
		"school.student.score":      int64(91),
	})
	if lookupFirst, unknown := failure.RecoveryConstraints(err); !lookupFirst || !unknown {
		t.Fatalf("lookupFirst=%t effectUnknown=%t err=%v, want both", lookupFirst, unknown, err)
	}
	var count int
	if err := reader.QueryRow(`SELECT count(*) FROM students WHERE student_id = 1`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("independent read: rows=%d err=%v, want the 1 row that did commit", count, err)
	}
}
