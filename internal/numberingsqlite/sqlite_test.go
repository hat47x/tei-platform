package numberingsqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"tei/internal/numbering"
	"tei/internal/numberingsqlite"
)

func openStore(t *testing.T) *numberingsqlite.Store {
	t.Helper()
	store, err := numberingsqlite.Open(filepath.Join(t.TempDir(), "counter.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

// TestStoreStartsAtZero checks that a rule with no row reads as zero at version
// zero, which is the state a rule starts in.
func TestStoreStartsAtZero(t *testing.T) {
	store := openStore(t)
	state, version, err := store.Load(context.Background(), "order")
	if err != nil {
		t.Fatal(err)
	}
	if state.Current != 0 || version != 0 {
		t.Fatalf("state=%+v version=%d", state, version)
	}
}

// TestReserveAcrossRestarts checks that a number issued through the store survives
// a reopen, so a restart does not reissue the same number.
func TestReserveAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counter.db")
	ctx := context.Background()
	contract := numbering.Contract{Digits: 5, Prefix: "ORD-", Reset: numbering.ResetNever, Gaps: numbering.GapsAllowed}
	date := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)

	first, err := numberingsqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	number, err := contract.Issue(ctx, first, "order", date)
	if err != nil {
		t.Fatal(err)
	}
	if number != "ORD-00001" {
		t.Fatalf("number=%q", number)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := numberingsqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	state, version, err := second.Load(ctx, "order")
	if err != nil {
		t.Fatal(err)
	}
	if state.Current != 1 || version != 1 {
		t.Fatalf("state=%+v version=%d", state, version)
	}
	next, err := contract.Issue(ctx, second, "order", date)
	if err != nil {
		t.Fatal(err)
	}
	if next != "ORD-00002" {
		t.Fatalf("next=%q", next)
	}
}

// businessDB opens a host's own connection to the database the store prepared.
func businessDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_txlock=immediate&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestGapsDecideWhatABusinessRollbackKeeps checks both declarations against a
// rolled back business transaction: not-allowed takes the counter and the
// business row back together, allowed keeps the number consumed.
func TestGapsDecideWhatABusinessRollbackKeeps(t *testing.T) {
	for gaps, want := range map[numbering.Gaps]int{numbering.GapsNotAllowed: 4, numbering.GapsAllowed: 5} {
		path := filepath.Join(t.TempDir(), "business.db")
		ctx := context.Background()
		store, err := numberingsqlite.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		if err := store.Save(ctx, "order", 0, numbering.State{Current: 4}); err != nil {
			t.Fatal(err)
		}
		db := businessDB(t, path)
		if _, err := db.Exec(`CREATE TABLE orders (number TEXT)`); err != nil {
			t.Fatal(err)
		}
		contract := numbering.Contract{Digits: 3, Reset: numbering.ResetNever, Gaps: gaps}
		date := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
		var number string
		// A number allowed to go missing is taken before the business transaction
		// writes: SQLite has one writer for the whole file.
		if gaps == numbering.GapsAllowed {
			if number, err = contract.Issue(ctx, store, "order", date); err != nil {
				t.Fatal(err)
			}
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if gaps == numbering.GapsNotAllowed {
			if number, err = contract.Issue(ctx, numberingsqlite.InTx(tx), "order", date); err != nil {
				t.Fatal(err)
			}
		}
		if number != "005" {
			t.Fatalf("%s: number=%q", gaps, number)
		}
		if _, err := tx.Exec(`INSERT INTO orders (number) VALUES (?)`, number); err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		state, _, err := store.Load(ctx, "order")
		if err != nil || state.Current != want {
			t.Fatalf("%s: counter=%d want %d err=%v", gaps, state.Current, want, err)
		}
		var orders int
		if err := db.QueryRow(`SELECT COUNT(*) FROM orders`).Scan(&orders); err != nil || orders != 0 {
			t.Fatalf("%s: orders=%d err=%v", gaps, orders, err)
		}
	}
}

// TestARowOpenedByAJoinedStoreTakesAFirstWrite checks that a committed row at
// version 0 does not block the store that commits on its own.
func TestARowOpenedByAJoinedStoreTakesAFirstWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "business.db")
	ctx := context.Background()
	store, err := numberingsqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tx, err := businessDB(t, path).BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := numberingsqlite.InTx(tx).Load(ctx, "order"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 1}); err != nil {
		t.Fatal(err)
	}
	state, version, err := store.Load(ctx, "order")
	if err != nil || state.Current != 1 || version != 1 {
		t.Fatalf("state=%+v version=%d err=%v", state, version, err)
	}
}

// TestSaveRefusesAStaleVersion checks that a write against an old version is
// reported as a conflict, not applied. X-TEA's optimistic update result was never
// inspected (D:Session.java L1995–2002).
func TestSaveRefusesAStaleVersion(t *testing.T) {
	store := openStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 10}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 20}); !errors.Is(err, numbering.ErrNumberingConflict) {
		t.Fatalf("err=%v", err)
	}
	state, version, err := store.Load(ctx, "order")
	if err != nil {
		t.Fatal(err)
	}
	if state.Current != 10 || version != 1 {
		t.Fatalf("state=%+v version=%d", state, version)
	}
}

// TestSaveRefusesAForeignFirstWrite checks that a first write for a rule that
// already exists is a conflict, so two callers cannot both create it.
func TestSaveRefusesAForeignFirstWrite(t *testing.T) {
	store := openStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 5}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "order", 0, numbering.State{Current: 7}); !errors.Is(err, numbering.ErrNumberingConflict) {
		t.Fatalf("err=%v", err)
	}
}

// TestSaveRefusesANegativeCounter checks that a negative counter never reaches the
// table.
func TestSaveRefusesANegativeCounter(t *testing.T) {
	store := openStore(t)
	if err := store.Save(context.Background(), "order", 0, numbering.State{Current: -1}); err == nil {
		t.Fatal("a negative counter was stored")
	}
}

// TestLoadRequiresARuleID checks the argument guard.
func TestLoadRequiresARuleID(t *testing.T) {
	store := openStore(t)
	if _, _, err := store.Load(context.Background(), ""); err == nil {
		t.Fatal("an empty rule id was accepted")
	}
	if err := store.Save(context.Background(), "", 0, numbering.State{Current: 1}); err == nil {
		t.Fatal("an empty rule id was accepted by Save")
	}
}

// TestConcurrentIssuersGetDistinctNumbers checks that eight issuers of one rule on a store that commits on its
// own all succeed and get exactly 1..8: a lost race between a read and a write is
// retried, not reported. The expected numbers are written out, not read from the
// store.
func TestConcurrentIssuersGetDistinctNumbers(t *testing.T) {
	store := openStore(t)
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
			numbers[i], errs[i] = contract.Issue(ctx, store, "order", time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC))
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
