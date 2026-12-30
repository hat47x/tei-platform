package saveunit

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/semantic"
)

// The contract of #9368: a TEI operation that writes a line of a header whose
// line set is compared locks that header first. The expectations are written by
// hand from that rule.

// guardRequestLines declares the operation that compares the lines of a request.
func guardRequestLines(world headerOnlyWorld) {
	world[0].Capabilities = append(world[0].Capabilities, semantic.Capability{
		ID: "desk.request.approve", DetailGuard: semantic.DetailGuardDigest,
		Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "desk.request"}})
}

// lineChange is one declared write of a single line.
func lineChange(kind ChangeKind, line, field, value string) EntityChange {
	change := EntityChange{Data: "desk.line", Kind: kind, Key: EncodeKey(KeyValue{Attribute: "desk.line.no", Value: line})}
	switch {
	case kind == ChangeKindDelete:
	case value == "":
		change.Fields = PatchSet{field: {SetNull: true}}
	default:
		change.Fields = PatchSet{field: {Value: &value}}
	}
	return change
}

func saveLine(ctx context.Context, store Store, begin UnitOfWorkTx, world SemanticWorld, change EntityChange) error {
	_, err := NewSaver(WithStore(store), WithUnitOfWork(begin)).Save(ctx, &SaveUnit{
		Application: "desk", Pattern: "desk.line_update", World: world, Changes: []EntityChange{change}})
	return err
}

// impatientBegin starts the save's transactions on connections that give up on
// a lock after 300ms, so "waits" is an answer and not a hang.
func impatientBegin(t *testing.T, store *PostgresStore) UnitOfWorkTx {
	t.Helper()
	dsn, err := url.Parse(os.Getenv("TEI_SAVEUNIT_PG_DSN"))
	if err != nil {
		t.Fatal("TEI_SAVEUNIT_PG_DSN is not a URL")
	}
	query := dsn.Query()
	query.Set("lock_timeout", "300")
	dsn.RawQuery = query.Encode()
	db, err := sql.Open("pgx", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	other := *store
	other.db = db
	return other.UnitOfWork()
}

func TestALineWriteLocksTheHeaderWhoseLinesAreCompared(t *testing.T) {
	const requestNo, amount = "desk.line.request_no", "desk.line.amount"
	added := lineChange(ChangeKindCreate, "9", amount, "5")
	r1 := "R1"
	added.Fields[requestNo] = FieldChange{Value: &r1}
	for _, tc := range []struct {
		name   string
		change EntityChange
		waits  string // the requests whose lock the write waits for
		lines  string
	}{
		{"amount", lineChange(ChangeKindUpdate, "2", amount, "99"), "R1", "1:R1:30.00 2:R1:99.00 3:-:70.00 4:R2:40.00"},
		{"detach", lineChange(ChangeKindUpdate, "2", requestNo, ""), "R1", "1:R1:30.00 2:-:70.00 3:-:70.00 4:R2:40.00"},
		{"attach", lineChange(ChangeKindUpdate, "3", requestNo, "R1"), "R1", "1:R1:30.00 2:R1:70.00 3:R1:70.00 4:R2:40.00"},
		{"move", lineChange(ChangeKindUpdate, "2", requestNo, "R2"), "R1 R2", "1:R1:30.00 2:R2:70.00 3:-:70.00 4:R2:40.00"},
		{"delete", lineChange(ChangeKindDelete, "2", "", ""), "R1", "1:R1:30.00 3:-:70.00 4:R2:40.00"},
		{"create", added, "R1", "1:R1:30.00 2:R1:70.00 3:-:70.00 4:R2:40.00 9:R1:5.00"},
		{"a line of no request", lineChange(ChangeKindUpdate, "3", amount, "99"), "", "1:R1:30.00 2:R1:70.00 3:-:99.00 4:R2:40.00"},
	} {
		for _, guarded := range []bool{true, false} {
			for _, held := range []string{"R1", "R2"} {
				t.Run(fmt.Sprintf("%s/compared=%v/%s locked", tc.name, guarded, held), func(t *testing.T) {
					db, store, world := headerOnlyFixture(t)
					if guarded {
						guardRequestLines(world)
					}
					holder, err := db.Begin()
					if err != nil {
						t.Fatal(err)
					}
					defer holder.Rollback()
					mustExec(t, holder, `SELECT 1 FROM public.hdr_request WHERE request_no='`+held+`' FOR UPDATE`)
					ctx := context.Background()
					err = saveLine(ctx, store, impatientBegin(t, store), world, tc.change)
					if guarded && strings.Contains(tc.waits, held) {
						if err == nil || !strings.Contains(err.Error(), "55P03") {
							t.Fatalf("the write did not wait for %s: %v", held, err)
						}
						if got := storedLines(t, db); got != "1:R1:30.00 2:R1:70.00 3:-:70.00 4:R2:40.00" {
							t.Fatalf("a write that never got the lock stored %s", got)
						}
						if err := holder.Rollback(); err != nil {
							t.Fatal(err)
						}
						err = saveLine(ctx, store, store.UnitOfWork(), world, tc.change)
					}
					if err != nil {
						t.Fatal(err)
					}
					if got := storedLines(t, db); got != tc.lines {
						t.Errorf("stored\n got %s\nwant %s", got, tc.lines)
					}
				})
			}
		}
	}
}

func storedLines(t *testing.T, db *sql.DB) string {
	t.Helper()
	var lines string
	if err := db.QueryRow(`select string_agg(line_no||':'||coalesce(request_no,'-')||':'||amount, ' ' order by line_no) from public.hdr_line`).Scan(&lines); err != nil {
		t.Fatal(err)
	}
	return lines
}

// pausedApply stops after the unit's rows are written and before its commit.
type pausedApply struct {
	*PostgresStore
	written chan<- struct{}
	resume  <-chan struct{}
}

func (s pausedApply) ApplyChanges(ctx context.Context, unit *SaveUnit, tx Transaction) (StoreSnapshot, []AppliedChange, error) {
	snapshot, applied, err := s.PostgresStore.ApplyChanges(ctx, unit, tx)
	s.written <- struct{}{}
	<-s.resume
	return snapshot, applied, err
}

// waitForLock waits until a save in the fixture database waits on a lock.
func waitForLock(t *testing.T, db *sql.DB, done <-chan error) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		select {
		case err := <-done:
			t.Fatalf("the save finished without waiting: %v", err)
		default:
		}
		var waiting bool
		if err := db.QueryRow(`select exists(select 1 from pg_stat_activity where datname=current_database() and wait_event_type='Lock')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
	}
	t.Fatal("the save was never seen waiting for a lock")
}

// The approval of the shown lines meets a TEI write of one of them that is not
// committed yet: it waits, sees the new amount and refuses.
func TestShownLinesAndATEILineUpdateInProgress(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	guardRequestLines(world)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
	if err != nil {
		t.Fatal(err)
	}
	written, resume := make(chan struct{}, 1), make(chan struct{})
	line, approval := make(chan error, 1), make(chan error, 1)
	go func() {
		line <- saveLine(ctx, pausedApply{store, written, resume}, store.UnitOfWork(), world,
			lineChange(ChangeKindUpdate, "2", "desk.line.amount", "99"))
	}()
	<-written
	go func() { approval <- approve(ctx, store, store.ReadCommittedUnitOfWork(), world, digest) }()
	func() {
		defer close(resume)
		waitForLock(t, db, approval)
	}()
	if err := <-line; err != nil {
		t.Fatal(err)
	}
	check(t, db, <-approval, false, "1:R1:30.00:a 2:R1:99.00:b 3:-:70.00:c 4:R2:40.00:d")
}

// While the write waits for R1, the line is moved to R2. The write must then
// hold R2, the header the line belongs to when it is changed.
func TestALineMovedWhileTheWriteWaitsLocksItsNewHeader(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	guardRequestLines(world)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mover, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer mover.Rollback()
	mustExec(t, mover, lockHeader)
	mustExec(t, mover, `UPDATE public.hdr_line SET request_no='R2' WHERE line_no=2`)
	written, resume := make(chan struct{}, 1), make(chan struct{})
	line := make(chan error, 1)
	go func() {
		line <- saveLine(ctx, pausedApply{store, written, resume}, store.UnitOfWork(), world,
			lineChange(ChangeKindUpdate, "2", "desk.line.amount", "99"))
	}()
	func() {
		defer close(resume)
		waitForLock(t, db, line)
		if err := mover.Commit(); err != nil {
			t.Fatal(err)
		}
		<-written
		var held bool
		if err := db.QueryRow(`select not exists(select 1 from public.hdr_request where request_no='R2' for update skip locked)`).Scan(&held); err != nil {
			t.Fatal(err)
		}
		if !held {
			t.Error("the write changed a line of R2 without holding R2")
		}
	}()
	if err := <-line; err != nil {
		t.Fatal(err)
	}
	if got, want := storedLines(t, db), "1:R1:30.00 2:R2:99.00 3:-:70.00 4:R2:40.00"; got != want {
		t.Errorf("stored\n got %s\nwant %s", got, want)
	}
}

// Two lines that swap their headers must not wait for each other forever: a
// move locks both headers in key order, not in "from, to" order. Here R1 is
// taken, so a move from R2 to R1 waits for it without holding R2.
func TestALineMoveLocksItsTwoHeadersInKeyOrder(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	guardRequestLines(world)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Stores R1 after R2, so the order cannot come from the table by chance.
	mustExec(t, db, `DELETE FROM public.hdr_request WHERE request_no='R1'`)
	mustExec(t, db, `INSERT INTO public.hdr_request VALUES ('R1','open',7)`)
	holder, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	mustExec(t, holder, lockHeader)
	line := make(chan error, 1)
	go func() {
		line <- saveLine(ctx, store, store.UnitOfWork(), world, lineChange(ChangeKindUpdate, "4", "desk.line.request_no", "R1"))
	}()
	waitForLock(t, db, line)
	var free bool
	if err := db.QueryRow(`select exists(select 1 from public.hdr_request where request_no='R2' for update skip locked)`).Scan(&free); err != nil {
		t.Fatal(err)
	}
	if !free {
		t.Error("the move holds R2 while it waits for R1; the opposite move would deadlock with it")
	}
	if err := holder.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := <-line; err != nil {
		t.Fatal(err)
	}
	if got, want := storedLines(t, db), "1:R1:30.00 2:R1:70.00 3:-:70.00 4:R1:40.00"; got != want {
		t.Errorf("stored\n got %s\nwant %s", got, want)
	}
}
