package saveunit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// These tests ask whether the existing detail-set digest can guard an update
// that writes only the header (an approval), with no detail row in the unit.
// The expected outcomes are written by hand from the business rule "an approval
// applies to the lines the approver was shown", not from the implementation.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run 'TestHeaderOnly' -v

type headerOnlyWorld []semantic.Namespace

func (w headerOnlyWorld) Semantics() []semantic.Namespace { return w }

func headerOnlyFixture(t *testing.T) (*sql.DB, *PostgresStore, headerOnlyWorld) {
	t.Helper()
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var current string
	if err := db.QueryRow("select current_database()").Scan(&current); err != nil || current != "tei_saveunit_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", current, err)
	}
	drop := `DROP TABLE IF EXISTS public.hdr_line, public.hdr_request`
	mustExec(t, db, drop)
	t.Cleanup(func() { _, _ = db.Exec(drop) })
	// memo is a physical column the mapping does not declare.
	mustExec(t, db, `CREATE TABLE public.hdr_request (request_no text PRIMARY KEY, state text NOT NULL, rev bigint NOT NULL)`)
	mustExec(t, db, `CREATE TABLE public.hdr_line (line_no bigint PRIMARY KEY, request_no text, amount numeric(12,2) NOT NULL, memo text)`)
	mustExec(t, db, `INSERT INTO public.hdr_request VALUES ('R1','open',7),('R2','open',1)`)
	mustExec(t, db, `INSERT INTO public.hdr_line VALUES (1,'R1',30,'a'),(2,'R1',70,'b'),(3,NULL,70,'c'),(4,'R2',40,'d')`)

	world := headerOnlyWorld{{ID: "desk", Data: []semantic.Data{
		{ID: "desk.request", Attributes: []semantic.Attribute{{ID: "desk.request.no"}, {ID: "desk.request.state"}, {ID: "desk.request.rev"}},
			Relations: []semantic.Relation{{ID: "desk.request.lines", Target: "desk.line", Cardinality: "many",
				Keys: []semantic.RelationKey{{SourceAttribute: "desk.request.no", TargetAttribute: "desk.line.request_no"}}}}},
		{ID: "desk.line", Attributes: []semantic.Attribute{{ID: "desk.line.no"}, {ID: "desk.line.request_no"}, {ID: "desk.line.amount"}}},
	}}}
	precision, scale := 12, 2
	store, err := NewPostgresStore(db, world, []PostgresStoreMapping{
		{Key: []KeyPart{{Label: "no", Attribute: "desk.request.no"}}, Mapping: persistence.Mapping{
			SemanticData: "desk.request", Table: "public.hdr_request", PrimaryKey: []core.CanonicalID{"desk.request.no"}, VersionAttribute: "desk.request.rev",
			Columns: []persistence.ColumnMapping{
				{Attribute: "desk.request.no", Column: "request_no", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "desk.request.state", Column: "state", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
				{Attribute: "desk.request.rev", Column: "rev", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			}}},
		{Key: []KeyPart{{Label: "no", Attribute: "desk.line.no"}}, Mapping: persistence.Mapping{
			SemanticData: "desk.line", Table: "public.hdr_line", PrimaryKey: []core.CanonicalID{"desk.line.no"},
			Columns: []persistence.ColumnMapping{
				{Attribute: "desk.line.no", Column: "line_no", Storage: persistence.StorageInt64, Nullability: persistence.Required},
				{Attribute: "desk.line.request_no", Column: "request_no", Storage: persistence.StorageVarchar, Nullability: persistence.Optional},
				{Attribute: "desk.line.amount", Column: "amount", Storage: persistence.StorageDecimal, Precision: &precision, Scale: &scale, Nullability: persistence.Required},
			}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, store, world
}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func mustExec(t *testing.T, db execer, statement string) {
	t.Helper()
	if _, err := db.Exec(statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

var headerOnlyRef = DetailSetRef{Relation: "desk.request.lines", Target: "desk.line", Parent: "desk.request", ParentKey: "no=R1"}

// approve states the header version and source state, and the digest of the
// lines that were shown. The relation carries no child.
func approve(ctx context.Context, store Store, begin UnitOfWorkTx, world SemanticWorld, digest string) error {
	approved, version := "approved", "7"
	_, err := NewSaver(WithStore(store), WithUnitOfWork(begin)).Save(ctx, &SaveUnit{
		Application: "desk", Pattern: "desk.approve", World: world,
		Changes: []EntityChange{{
			Data: "desk.request", Kind: ChangeKindUpdate, Key: "no=R1",
			Fields:          PatchSet{"desk.request.state": {Value: &approved}},
			ExpectedState:   map[core.CanonicalID]string{"desk.request.state": "open"},
			ExpectedVersion: &version,
			Relations: []RelationChange{{Relation: "desk.request.lines", Target: "desk.line",
				Kind: ChangeKindUpdate, ExpectedDetailDigest: digest}},
		}},
	})
	return err
}

func digestConflict(err error) bool {
	var refused *SaveError
	return errors.As(err, &refused) && refused.Code == "SAVE_DETAIL_DIGEST_CONFLICT"
}

func stored(t *testing.T, db *sql.DB) string {
	t.Helper()
	var header, lines string
	if err := db.QueryRow(`select string_agg(request_no||':'||state||':'||rev, ' ' order by request_no) from public.hdr_request`).Scan(&header); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`select string_agg(line_no||':'||coalesce(request_no,'-')||':'||amount||':'||memo, ' ' order by line_no) from public.hdr_line`).Scan(&lines); err != nil {
		t.Fatal(err)
	}
	return header + " | " + lines
}

const (
	shownLines   = "1:R1:30.00:a 2:R1:70.00:b 3:-:70.00:c 4:R2:40.00:d"
	openHeader   = "R1:open:7 R2:open:1"
	signedHeader = "R1:approved:8 R2:open:1"
)

func TestHeaderOnlyUpdateComparesTheLinesThatWereShown(t *testing.T) {
	for _, tc := range []struct {
		name, change string
		applied      bool
		lines        string
	}{
		{"nothing changed", ``, true, shownLines},
		{"a line was detached", `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`, false,
			"1:R1:30.00:a 2:-:70.00:b 3:-:70.00:c 4:R2:40.00:d"},
		{"a line was swapped for one of the same amount", `UPDATE public.hdr_line SET request_no=CASE line_no WHEN 3 THEN 'R1' END WHERE line_no IN (2,3)`, false,
			"1:R1:30.00:a 2:-:70.00:b 3:R1:70.00:c 4:R2:40.00:d"},
		{"amounts moved between lines, same total", `UPDATE public.hdr_line SET amount=100-amount WHERE request_no='R1'`, false,
			"1:R1:70.00:a 2:R1:30.00:b 3:-:70.00:c 4:R2:40.00:d"},
		{"a line was attached", `UPDATE public.hdr_line SET request_no='R1' WHERE line_no=3`, false,
			"1:R1:30.00:a 2:R1:70.00:b 3:R1:70.00:c 4:R2:40.00:d"},
		{"a line was deleted", `DELETE FROM public.hdr_line WHERE line_no=2`, false,
			"1:R1:30.00:a 3:-:70.00:c 4:R2:40.00:d"},
		// Limits: the digest is of the current declared values, not a history.
		{"another request's line changed", `UPDATE public.hdr_line SET amount=41 WHERE line_no=4`, true,
			"1:R1:30.00:a 2:R1:70.00:b 3:-:70.00:c 4:R2:41.00:d"},
		{"only an undeclared column changed", `UPDATE public.hdr_line SET memo='z' WHERE line_no=2`, true,
			"1:R1:30.00:a 2:R1:70.00:z 3:-:70.00:c 4:R2:40.00:d"},
		{"a line was detached and attached again", `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2; UPDATE public.hdr_line SET request_no='R1' WHERE line_no=2`, true, shownLines},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			ctx := context.Background()
			digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			for _, statement := range strings.Split(tc.change, ";") {
				if statement != "" {
					mustExec(t, db, statement)
				}
			}
			err = approve(ctx, store, store.UnitOfWork(), world, digest)
			header := signedHeader
			if !tc.applied {
				header = openHeader
			}
			if tc.applied && err != nil || !tc.applied && !digestConflict(err) {
				t.Errorf("applied want %v, err=%v", tc.applied, err)
			}
			if got, want := stored(t, db), header+" | "+tc.lines; got != want {
				t.Errorf("stored\n got %s\nwant %s", got, want)
			}
			if tc.applied {
				return
			}
			// Read again, then the same approval applies to the current lines.
			if digest, err = store.ReadDetailDigest(ctx, headerOnlyRef); err != nil {
				t.Fatal(err)
			}
			if err := approve(ctx, store, store.UnitOfWork(), world, digest); err != nil {
				t.Errorf("after reading again: %v", err)
			}
			if got, want := stored(t, db), signedHeader+" | "+tc.lines; got != want {
				t.Errorf("stored after reading again\n got %s\nwant %s", got, want)
			}
		})
	}
}

// lockingStore is the candidate change, kept in the test: lock the header, then
// the lines the digest reads, before reading them in the same transaction.
type lockingStore struct {
	*PostgresStore
	lock  bool
	after func()
}

func (s lockingStore) DetailDigest(ctx context.Context, ref DetailSetRef, tx Transaction) (string, error) {
	if s.lock {
		raw := tx.(*PostgresTransaction).tx
		for _, statement := range []string{
			`SELECT 1 FROM public.hdr_request WHERE request_no='R1' FOR UPDATE`,
			`SELECT 1 FROM public.hdr_line WHERE request_no='R1' ORDER BY line_no FOR SHARE`,
		} {
			if _, err := raw.ExecContext(ctx, statement); err != nil {
				return "", err
			}
		}
	}
	digest, err := s.PostgresStore.DetailDigest(ctx, ref, tx)
	if s.after != nil {
		s.after()
	}
	return digest, err
}

// A detach by another writer, which does not touch the header row, started first
// and commits after the approval began.
func TestHeaderOnlyUpdateMeetsADetachAlreadyInProgress(t *testing.T) {
	for _, lock := range []bool{false, true} {
		t.Run(fmt.Sprintf("lock=%v", lock), func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			detach, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer detach.Rollback()
			mustExec(t, detach, `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`)

			done := make(chan error, 1)
			go func() {
				done <- approve(ctx, lockingStore{PostgresStore: store, lock: lock}, store.UnitOfWork(), world, digest)
			}()
			finished, waited := false, false
			for deadline := time.Now().Add(10 * time.Second); !finished && !waited && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				select {
				case err = <-done:
					finished = true
				default:
					if e := db.QueryRow(`select exists(select 1 from pg_stat_activity where datname=current_database() and wait_event_type='Lock' and query like '%hdr_line%')`).Scan(&waited); e != nil {
						t.Fatal(e)
					}
				}
			}
			if e := detach.Commit(); e != nil {
				t.Fatal(e)
			}
			if !finished {
				err = <-done
			}
			const detached = "1:R1:30.00:a 2:-:70.00:b 3:-:70.00:c 4:R2:40.00:d"
			if lock {
				if !waited || !digestConflict(err) {
					t.Errorf("want the approval to wait and conflict: waited=%v err=%v", waited, err)
				}
				if got, want := stored(t, db), openHeader+" | "+detached; got != want {
					t.Errorf("stored\n got %s\nwant %s", got, want)
				}
				return
			}
			// Without the lock the approval does not see the detach and applies.
			if waited || err != nil {
				t.Errorf("want the current code to apply without waiting: waited=%v err=%v", waited, err)
			}
			if got, want := stored(t, db), signedHeader+" | "+detached; got != want {
				t.Errorf("stored\n got %s\nwant %s", got, want)
			}
		})
	}
}

// A change that arrives between the comparison and the commit.
func TestHeaderOnlyUpdateMeetsAChangeAfterTheComparison(t *testing.T) {
	const detach = `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`
	const attach = `UPDATE public.hdr_line SET request_no='R1' WHERE line_no=3`
	for _, tc := range []struct {
		name, change string
		lock, passes bool
	}{
		{"detach, no lock", detach, false, true},
		{"detach, lock", detach, true, false},
		// Row locks do not cover a line that is not in the set yet.
		{"attach, lock", attach, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			ctx := context.Background()
			digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			var changeErr error
			between := func() {
				tx, err := db.Begin()
				if err != nil {
					changeErr = err
					return
				}
				defer tx.Rollback()
				if _, changeErr = tx.Exec(`SET LOCAL lock_timeout='300ms'`); changeErr != nil {
					return
				}
				if _, changeErr = tx.Exec(tc.change); changeErr == nil {
					changeErr = tx.Commit()
				}
			}
			if err := approve(ctx, lockingStore{store, tc.lock, between}, store.UnitOfWork(), world, digest); err != nil {
				t.Errorf("the approval: %v", err)
			}
			if tc.passes && changeErr != nil || !tc.passes && (changeErr == nil || !strings.Contains(changeErr.Error(), "55P03")) {
				t.Errorf("the other change passes want %v, err=%v", tc.passes, changeErr)
			}
			t.Logf("stored: %s", stored(t, db))
		})
	}
}

// When the lines carry a row version that every writer advances, mapping that
// column makes the digest see a rewrite that leaves the business values equal.
func TestHeaderOnlyUpdateSeesARewriteWhenTheLineVersionIsMapped(t *testing.T) {
	for _, mapped := range []bool{false, true} {
		t.Run(fmt.Sprintf("mapped=%v", mapped), func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			mustExec(t, db, `ALTER TABLE public.hdr_line ADD COLUMN rev bigint NOT NULL DEFAULT 1`)
			if mapped {
				world[0].Data[1].Attributes = append(world[0].Data[1].Attributes, semantic.Attribute{ID: "desk.line.rev"})
				entry := store.mappings["desk.line"]
				entry.Mapping.VersionAttribute = "desk.line.rev"
				entry.Mapping.Columns = append(entry.Mapping.Columns, persistence.ColumnMapping{
					Attribute: "desk.line.rev", Column: "rev", Storage: persistence.StorageInt64, Nullability: persistence.Required})
				var err error
				if store, err = NewPostgresStore(db, world, []PostgresStoreMapping{store.mappings["desk.request"], entry}); err != nil {
					t.Fatal(err)
				}
			}
			ctx := context.Background()
			digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			mustExec(t, db, `UPDATE public.hdr_line SET request_no=NULL, rev=rev+1 WHERE line_no=2`)
			mustExec(t, db, `UPDATE public.hdr_line SET request_no='R1', rev=rev+1 WHERE line_no=2`)
			err = approve(ctx, store, store.UnitOfWork(), world, digest)
			header := signedHeader
			if mapped {
				header = openHeader
			}
			if mapped != digestConflict(err) || !mapped && err != nil {
				t.Errorf("conflict want %v, err=%v", mapped, err)
			}
			if got, want := stored(t, db), header+" | "+shownLines; got != want {
				t.Errorf("stored\n got %s\nwant %s", got, want)
			}
		})
	}
}
