package expectedstate

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// The tests in this file extend the expected-state observation to the cases the
// boundary document names as unmeasured: isolation levels other than the
// default, a writer whose connection dies after the read, more than two
// writers, and what a reader in a snapshot isolation level sees after a
// concurrent commit.

// pgDSNFor points a DSN at the named database, replacing whatever database the
// admin DSN carried.
func pgDSNFor(adminDSN, name string) string {
	u, err := url.Parse(adminDSN)
	if err != nil {
		return adminDSN
	}
	u.Path = "/" + name
	return u.String()
}

func isolationTX(ctx context.Context, t *testing.T, db *sql.DB, level sql.IsolationLevel) *sql.Tx {
	t.Helper()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: level})
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	return tx
}

// concurrentChange commits an unrelated change to the row the other writer has
// already read, from an independent connection.
func concurrentChange(t *testing.T, db *sql.DB, status string) {
	t.Helper()
	if _, err := db.Exec(`UPDATE orders SET status = $1 WHERE order_id = 'O-1'`, status); err != nil {
		t.Fatalf("concurrent change: %v", err)
	}
}

func isSerializationFailure(err error) bool {
	if err == nil {
		return false
	}
	// PostgreSQL raises 40001 (serialization_failure) when a REPEATABLE READ or
	// SERIALIZABLE transaction tries to update a row another transaction
	// committed after this transaction's snapshot was taken.
	return strings.Contains(err.Error(), "could not serialize access due to concurrent update") ||
		strings.Contains(err.Error(), "40001")
}

// TestExpectedStateUnderRepeatableReadSurfacesTheConcurrentChange measures the
// guard under REPEATABLE READ: the second writer's guarded update does not
// silently change zero rows the way it does under READ COMMITTED. The
// transaction's snapshot is older than the concurrent commit, so PostgreSQL
// refuses the update with a serialization failure instead of evaluating the
// WHERE clause against the newer row.
func TestExpectedStateUnderRepeatableReadSurfacesTheConcurrentChange(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	setupOrders(t, db)
	ctx := context.Background()

	tx := isolationTX(ctx, t, db, sql.LevelRepeatableRead)
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if current != "new" {
		t.Fatalf("read %q", current)
	}

	concurrentChange(t, db, "confirmed")

	changed, err := updateGuarded(ctx, tx, "O-1", current, "cancelled")
	if err == nil {
		_ = tx.Rollback()
		t.Fatalf("repeatable read silently evaluated the guard against the newer row: changed=%d", changed)
	}
	if !isSerializationFailure(err) {
		_ = tx.Rollback()
		t.Fatalf("expected a serialization failure, got: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	// The concurrent change stands; the refused writer wrote nothing.
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "confirmed" {
		t.Fatalf("the concurrent change was lost: %s", status)
	}

	t.Logf("U4 observed: under REPEATABLE READ the guarded update surfaces the concurrent change " +
		"as a serialization failure (40001) instead of a silent zero-row answer; the caller " +
		"re-reads and retries rather than mistaking refusal for 'nothing to do'")
}

// TestExpectedStateUnderSerializableSurfacesTheConcurrentChange is the same
// observation under SERIALIZABLE: the refusal is explicit, not a silent zero.
func TestExpectedStateUnderSerializableSurfacesTheConcurrentChange(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	setupOrders(t, db)
	ctx := context.Background()

	tx := isolationTX(ctx, t, db, sql.LevelSerializable)
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&current); err != nil {
		t.Fatal(err)
	}

	concurrentChange(t, db, "confirmed")

	if _, err := updateGuarded(ctx, tx, "O-1", current, "cancelled"); err == nil {
		_ = tx.Rollback()
		t.Fatal("serializable silently evaluated the guard against the newer row")
	} else if !isSerializationFailure(err) {
		_ = tx.Rollback()
		t.Fatalf("expected a serialization failure, got: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	t.Logf("U4 observed: under SERIALIZABLE the refusal is explicit (40001), the same " +
		"shape as REPEATABLE READ; the single-statement guard is a READ COMMITTED answer")
}

// TestExpectedStateSurvivesADisconnectedWriter measures the mid-transaction
// disconnect: a writer that read the state and then lost its connection leaves
// nothing behind. The server rolls the abandoned transaction back, so the next
// writer starts from the unchanged state.
//
// The abandoned writer is a raw pgx connection whose socket is dropped while
// the transaction is open, which is what a crashed client looks like to the
// server. (database/sql.Conn.Close would block waiting for the open
// transaction instead of dropping it.)
func TestExpectedStateSurvivesADisconnectedWriter(t *testing.T) {
	adminDSN := realDSN(t)
	db := throwawayDB(t, adminDSN)
	setupOrders(t, db)
	ctx := context.Background()

	var dbName string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		t.Fatal(err)
	}
	abandoned, err := pgx.Connect(ctx, pgDSNFor(adminDSN, dbName))
	if err != nil {
		t.Fatalf("open the abandoned connection: %v", err)
	}
	tx, err := abandoned.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	var current string
	if err := tx.QueryRow(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&current); err != nil {
		t.Fatalf("read: %v", err)
	}
	// Drop the socket without committing or rolling back: the server sees a
	// dead client and rolls the transaction back on its own.
	if err := abandoned.PgConn().Conn().Close(); err != nil {
		t.Fatalf("drop the abandoned connection: %v", err)
	}

	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "new" {
		t.Fatalf("the disconnected writer left %q behind", status)
	}

	// The next writer starts from the unchanged state and succeeds.
	next := isolationTX(ctx, t, db, sql.LevelReadCommitted)
	changed, err := updateGuarded(ctx, next, "O-1", "new", "confirmed")
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("the next writer must proceed from the unchanged state: changed=%d", changed)
	}
	if err := next.Commit(); err != nil {
		t.Fatal(err)
	}

	t.Logf("U4 observed: a writer that loses its connection after the read leaves nothing behind; " +
		"the server's rollback keeps the next writer's expected state honest")
}

// TestExpectedStateThreeWritersFromTheSameRead extends the two-writer case:
// three transactions read the same state and write at the same time. Exactly
// one changes the row; the other two change nothing, and every caller can tell
// which one it was.
func TestExpectedStateThreeWritersFromTheSameRead(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	setupOrders(t, db)
	ctx := context.Background()

	start := make(chan struct{})
	readDone := make(chan struct{}, 3)
	results := make(chan int64, 3)
	for _, next := range []string{"confirmed", "cancelled", "shipped"} {
		go func(next string) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				results <- -1
				readDone <- struct{}{}
				return
			}
			var current string
			if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&current); err != nil {
				tx.Rollback()
				results <- -1
				readDone <- struct{}{}
				return
			}
			readDone <- struct{}{}
			<-start
			changed, err := updateGuarded(ctx, tx, "O-1", current, next)
			if err != nil {
				tx.Rollback()
				results <- -1
				return
			}
			if changed == 1 {
				if err := tx.Commit(); err != nil {
					results <- -1
					return
				}
			} else if err := tx.Rollback(); err != nil {
				results <- -1
				return
			}
			results <- changed
		}(next)
	}
	<-readDone
	<-readDone
	<-readDone
	close(start)

	winners := 0
	for i := 0; i < 3; i++ {
		if r := <-results; r == 1 {
			winners++
		} else if r < 0 {
			t.Fatalf("a writer errored")
		}
	}
	if winners != 1 {
		t.Fatalf("exactly one of three writers must win: %d", winners)
	}

	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "confirmed" && status != "cancelled" && status != "shipped" {
		t.Fatalf("the winner's value must survive: %s", status)
	}

	t.Logf("U4 observed: three writers from one read state produce exactly one change; " +
		"the single-statement guard scales past the two-writer case without a second guard")
}

// TestRepeatableReadReaderSeesTheSnapshotConsistentPast measures what a reader
// in a snapshot isolation level sees after a concurrent commit: the old value,
// not the new one. A multi-statement judgment that mixes this snapshot with a
// later statement sees two different states, which is the boundary the
// single-statement guard does not have.
func TestRepeatableReadReaderSeesTheSnapshotConsistentPast(t *testing.T) {
	db := throwawayDB(t, realDSN(t))
	setupOrders(t, db)
	ctx := context.Background()

	tx := isolationTX(ctx, t, db, sql.LevelRepeatableRead)
	var before string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	concurrentChange(t, db, "confirmed")

	var after string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if before != "new" || after != "new" {
		t.Fatalf("the snapshot moved: %q then %q", before, after)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	// A reader outside the snapshot sees the committed change.
	var live string
	if err := db.QueryRowContext(ctx, `SELECT status FROM orders WHERE order_id = 'O-1'`).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if live != "confirmed" {
		t.Fatalf("the committed change is invisible outside the snapshot: %q", live)
	}

	t.Logf("U4 observed: a REPEATABLE READ reader sees one consistent past (old value after a concurrent " +
		"commit), while a fresh reader sees the committed change; multi-statement judgments inside the " +
		"snapshot are consistent but stale, which is why the expected-state guard is one statement")
}
