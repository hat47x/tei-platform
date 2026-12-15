package numberingpostgres

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"tei/internal/numbering"
)

// The suite runs only when a PostgreSQL DSN is supplied through
// TEI_NUMBERING_POSTGRES_DSN (or TEI_TEST_POSTGRES_DSN). Without it the tests SKIP,
// and a SKIP is not evidence. The table is throwaway, so a pass does not qualify a
// production database.
//
// Why a separate suite at all: the SQLite store keeps two writers apart with
// _txlock=immediate and a single connection. PostgreSQL has no such trick here; it
// keeps them apart with the WHERE clause on the version alone. The invariant is the
// same, the mechanism is not, so the invariant has to be pressed on this store too.

func postgresDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEI_NUMBERING_POSTGRES_DSN")
	if dsn == "" {
		dsn = os.Getenv("TEI_TEST_POSTGRES_DSN")
	}
	if dsn == "" {
		t.Skip("set TEI_NUMBERING_POSTGRES_DSN (or TEI_TEST_POSTGRES_DSN) to run the PostgreSQL numbering suite")
	}
	return dsn
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	store, err := Open(ctx, postgresDSN(t), "numbering_counter_test")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	// A previous run's rows would make the first load look like a continuation.
	if _, err := store.db.ExecContext(ctx, `DELETE FROM "numbering_counter_test"`); err != nil {
		t.Fatalf("reset: %v", err)
	}
	return store
}

// TestPostgresStoreStartsAtZero checks the state a rule begins in.
func TestPostgresStoreStartsAtZero(t *testing.T) {
	store := openTestStore(t)
	state, version, err := store.Load(context.Background(), "order")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if state.Current != 0 || version != 0 {
		t.Fatalf("state=%+v version=%d, want zero at version zero", state, version)
	}
}

// TestPostgresReservesAcrossReopen checks that an issued number survives a new
// connection, which is the point of a durable store.
func TestPostgresReservesAcrossReopen(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	contract := numbering.Contract{Digits: 4, Reset: numbering.ResetNever, Gaps: numbering.GapsAllowed}
	number, err := contract.Issue(ctx, store, "order", businessDate)
	if err != nil || number != "0001" {
		t.Fatalf("number=%q err=%v", number, err)
	}

	reopened, err := Open(ctx, postgresDSN(t), "numbering_counter_test")
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close() }()
	next, err := contract.Issue(ctx, reopened, "order", businessDate)
	if err != nil || next != "0002" {
		t.Fatalf("the counter did not survive the reopen: %q err=%v", next, err)
	}
}

var (
	businessDate = time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	noGaps       = numbering.Contract{Digits: 4, Reset: numbering.ResetYearly, Gaps: numbering.GapsNotAllowed}
)

func begin(t *testing.T, store *Store) *sql.Tx {
	t.Helper()
	tx, err := store.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

// TestPostgresGapsDecideWhatABusinessRollbackKeeps checks both declarations:
// not-allowed returns the counter with the rollback, allowed leaves the gap.
func TestPostgresGapsDecideWhatABusinessRollbackKeeps(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, "order|2026", 0, numbering.State{Current: 4}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	tx := begin(t, store)
	number, err := noGaps.Issue(ctx, store.InTx(tx), "order", businessDate)
	if err != nil || number != "0005" {
		t.Fatalf("number=%q err=%v", number, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if state, _, err := store.Load(ctx, "order|2026"); err != nil || state.Current != 4 {
		t.Fatalf("not-allowed: counter=%d err=%v, want 4", state.Current, err)
	}

	gaps := noGaps
	gaps.Gaps = numbering.GapsAllowed
	tx = begin(t, store)
	if number, err = gaps.Issue(ctx, store, "order", businessDate); err != nil || number != "0005" {
		t.Fatalf("number=%q err=%v", number, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if state, _, err := store.Load(ctx, "order|2026"); err != nil || state.Current != 5 {
		t.Fatalf("allowed: counter=%d err=%v, want 5", state.Current, err)
	}
}

// TestPostgresSecondIssuerWaitsForTheBusinessTransaction checks that two
// transactions issuing together neither share nor skip a number: the second one
// is seen waiting on a lock, both for a period that has a row and for a new one.
func TestPostgresSecondIssuerWaitsForTheBusinessTransaction(t *testing.T) {
	for name, seed := range map[string]int{"existing period": 4, "new period": 0} {
		t.Run(name, func(t *testing.T) {
			store := openTestStore(t)
			ctx := context.Background()
			if seed > 0 {
				if err := store.Save(ctx, "order|2026", 0, numbering.State{Current: seed}); err != nil {
					t.Fatalf("seed: %v", err)
				}
			}
			first, second := begin(t, store), begin(t, store)
			var pid int
			if err := second.QueryRow(`SELECT pg_backend_pid()`).Scan(&pid); err != nil {
				t.Fatalf("pid: %v", err)
			}
			one, err := noGaps.Issue(ctx, store.InTx(first), "order", businessDate)
			if err != nil {
				t.Fatalf("first: %v", err)
			}
			type issued struct {
				number string
				err    error
			}
			done := make(chan issued, 1)
			go func() {
				number, err := noGaps.Issue(ctx, store.InTx(second), "order", businessDate)
				if err == nil {
					err = second.Commit()
				}
				done <- issued{number, err}
			}()

			deadline := time.Now().Add(10 * time.Second)
			for waiting := false; !waiting; {
				select {
				case got := <-done:
					t.Fatalf("the second issuer did not wait: %q err=%v", got.number, got.err)
				case <-time.After(20 * time.Millisecond):
				}
				if err := store.db.QueryRow(
					`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pid = $1 AND wait_event_type = 'Lock')`,
					pid).Scan(&waiting); err != nil {
					t.Fatalf("observe: %v", err)
				}
				if time.Now().After(deadline) {
					t.Fatal("the second issuer was never seen waiting")
				}
			}
			if err := first.Commit(); err != nil {
				t.Fatalf("commit: %v", err)
			}
			got := <-done
			want := []string{fmt.Sprintf("%04d", seed+1), fmt.Sprintf("%04d", seed+2)}
			if got.err != nil || one != want[0] || got.number != want[1] {
				t.Fatalf("numbers %q, %q want %v err=%v", one, got.number, want, got.err)
			}
		})
	}
}

// TestPostgresRowOpenedByAJoinedStoreTakesAFirstWrite checks that a committed row
// at version 0 does not block the store that commits on its own.
func TestPostgresRowOpenedByAJoinedStoreTakesAFirstWrite(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	tx := begin(t, store)
	if _, _, err := store.InTx(tx).Load(ctx, "order"); err != nil {
		t.Fatalf("load: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 1}); err != nil {
		t.Fatalf("first write: %v", err)
	}
}

// TestPostgresRefusesAStaleVersion checks the conditional write: a caller holding an
// old version is refused rather than allowed to overwrite a newer counter.
func TestPostgresRefusesAStaleVersion(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 5}); err != nil {
		t.Fatalf("first save: %v", err)
	}
	// The row is now at version 1, so a writer that still thinks it is at 0 is stale.
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 9}); err == nil {
		t.Fatal("a stale version was accepted")
	}
	state, _, err := store.Load(ctx, "order")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if state.Current != 5 {
		t.Fatalf("the refused write still changed the counter: %d", state.Current)
	}
}

// TestPostgresRefusesAForeignFirstWrite checks that two "first writes" cannot both
// succeed: the second one is refused by the primary key.
func TestPostgresRefusesAForeignFirstWrite(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 1}); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 2}); err == nil {
		t.Fatal("a second first write was accepted")
	}
}

// TestPostgresRefusesANegativeCounter checks that an impossible counter is refused
// before it reaches the database.
func TestPostgresRefusesANegativeCounter(t *testing.T) {
	store := openTestStore(t)
	if err := store.Save(context.Background(), "order", 0, numbering.State{Current: -1}); err == nil {
		t.Fatal("a negative counter was accepted")
	}
}

// TestPostgresLoadRequiresARuleID checks that a missing identity is refused rather
// than read as some other rule.
func TestPostgresLoadRequiresARuleID(t *testing.T) {
	store := openTestStore(t)
	if _, _, err := store.Load(context.Background(), ""); err == nil {
		t.Fatal("a load without a rule id was accepted")
	}
}

// TestPostgresConcurrentIssuersGetDistinctNumbers checks that eight issuers of one rule on a store that commits on its
// own all succeed and get exactly 1..8: a lost race between a read and a write is
// retried, not reported. The expected numbers are written out, not read from the
// store.
func TestPostgresConcurrentIssuersGetDistinctNumbers(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	contract := numbering.Contract{Digits: 3, Reset: numbering.ResetNever, Gaps: numbering.GapsAllowed}
	const issuers = 8
	numbers := make([]string, issuers)
	errs := make([]error, issuers)
	var wg sync.WaitGroup
	for i := 0; i < issuers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			numbers[i], errs[i] = contract.Issue(ctx, store, "order", businessDate)
		}()
	}
	wg.Wait()
	got := map[string]bool{}
	for i := range numbers {
		if errs[i] != nil {
			t.Fatalf("issuer %d: %v", i, errs[i])
		}
		got[numbers[i]] = true
	}
	for _, want := range []string{"001", "002", "003", "004", "005", "006", "007", "008"} {
		if !got[want] {
			t.Fatalf("numbers %v lack %s", numbers, want)
		}
	}
}
