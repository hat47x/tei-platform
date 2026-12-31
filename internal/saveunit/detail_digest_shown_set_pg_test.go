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
	"tei/internal/failure"
	"tei/internal/semantic"
)

// Acceptance packet for #9368: an approval applies only to the lines the
// approver was shown. The expected outcomes are written by hand from that rule.
// approve is the seam: today it calls the save unit; when the product route
// exists, replace its body with that route and keep the expectations.
//
//	TEI_SAVEUNIT_PG_DSN='postgres://.../tei_saveunit_e2e?sslmode=disable' \
//	  TEI_SAVEUNIT_PG_CONFIRM_ISOLATED=tei_saveunit_e2e \
//	  go test ./internal/saveunit -run 'TestHeaderOnly|TestShown' -v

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

var headerOnlyKey = EncodeKey(KeyValue{Attribute: "desk.request.no", Value: "R1"})

var headerOnlyRef = DetailSetRef{Relation: "desk.request.lines", Target: "desk.line", Parent: "desk.request", ParentKey: headerOnlyKey}

// approve states the header version and source state, and the digest of the
// lines that were shown. The relation carries no child.
func approve(ctx context.Context, store Store, begin UnitOfWorkTx, world SemanticWorld, digest string) error {
	approved, version := "approved", "7"
	_, err := NewSaver(WithStore(store), WithUnitOfWork(begin)).Save(ctx, &SaveUnit{
		Application: "desk", Pattern: "desk.approve", World: world,
		Changes: []EntityChange{{
			Data: "desk.request", Kind: ChangeKindUpdate, Key: headerOnlyKey,
			Fields:          PatchSet{"desk.request.state": {Value: &approved}},
			ExpectedState:   map[core.CanonicalID]string{"desk.request.state": "open"},
			ExpectedVersion: &version,
			Relations: []RelationChange{{Relation: "desk.request.lines", Target: "desk.line",
				Kind: ChangeKindUpdate, ExpectedDetailDigest: digest}},
		}},
	})
	return err
}

// The header another actor deleted is named by the refusal itself, not by a read
// failure around it: the command layer decides from the outermost code.
func TestHeaderOnlySaveNamesTheMissingHeader(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	mustExec(t, db, `DELETE FROM public.hdr_request WHERE request_no = 'R1'`)
	err := approve(context.Background(), store, store.ReadCommittedUnitOfWork(), world, "sha256:any")
	var refused *SaveError
	if !errors.As(err, &refused) || refused.Code != "SAVE_PG_PARENT_MISSING" {
		t.Fatalf("err=%v, want SAVE_PG_PARENT_MISSING", err)
	}
}

// PostgreSQL text cannot hold U+0000, so no retry of this key ever succeeds. The
// save reads the row by its key before it writes, and that read refuses first.
func TestHeaderOnlyReadRefusesAKeyTheColumnCannotHold(t *testing.T) {
	db, store, _ := headerOnlyFixture(t)
	key := EncodeKey(KeyValue{Attribute: "desk.request.no", Value: "R\x00"})
	_, err := store.ReadSnapshot([]EntityKey{{Data: "desk.request", Key: key}})
	if !failure.IsBusinessRejection(err) {
		t.Fatalf("err=%v, want a refusal", err)
	}
	mustExec(t, db, `DROP TABLE public.hdr_request`)
	if _, err := store.ReadSnapshot([]EntityKey{{Data: "desk.request", Key: headerOnlyKey}}); !failure.IsTechnicalFailure(err) {
		t.Fatalf("err=%v, want a missing table to stay a fault", err)
	}
}

// The store finds these before it sends anything, and no retry changes them.
func TestAValueTheMappingCannotCarryIsARefusal(t *testing.T) {
	store := &PostgresStore{}
	required := persistence.ColumnMapping{Attribute: "desk.line.paid", Column: "paid", Storage: persistence.StorageBoolean, Nullability: persistence.Required}
	entry := PostgresStoreMapping{Mapping: persistence.Mapping{SemanticData: "desk.line", Table: "line", Columns: []persistence.ColumnMapping{required}}}
	store.mappings = map[core.CanonicalID]PostgresStoreMapping{"desk.line": entry}
	word := "perhaps"
	for name, fields := range map[string]PatchSet{
		"left out": {}, "null": {"desk.line.paid": {SetNull: true}}, "not a boolean": {"desk.line.paid": {Value: &word}},
	} {
		err := store.insertChange(context.Background(), nil, entry, EntityChange{Data: "desk.line", Kind: ChangeKindCreate, Fields: fields}, nil)
		if !failure.IsBusinessRejection(err) || failure.IsRetryable(err) {
			t.Errorf("%s: err=%v, want a refusal that is not retryable", name, err)
		}
	}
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

// withLock runs one statement, if any, in the save transaction before the digest
// is read. A test of the store's own header lock must not state one here.
type withLock struct {
	*PostgresStore
	statement string
	after     func()
}

const lockHeader = `SELECT 1 FROM public.hdr_request WHERE request_no='R1' FOR UPDATE`

func (s withLock) DetailDigest(ctx context.Context, ref DetailSetRef, tx Transaction) (string, error) {
	if s.statement != "" {
		if _, err := tx.(*PostgresTransaction).tx.ExecContext(ctx, s.statement); err != nil {
			return "", err
		}
	}
	digest, err := s.PostgresStore.DetailDigest(ctx, ref, tx)
	if s.after != nil {
		s.after()
	}
	return digest, err
}

// mapLineColumn adds one physical column to the lines and declares it.
func mapLineColumn(t *testing.T, db *sql.DB, store *PostgresStore, world headerOnlyWorld, name, sqlType string, storage persistence.StorageType) *PostgresStore {
	t.Helper()
	mustExec(t, db, `ALTER TABLE public.hdr_line ADD COLUMN `+name+` `+sqlType)
	attribute := core.CanonicalID("desk.line." + name)
	world[0].Data[1].Attributes = append(world[0].Data[1].Attributes, semantic.Attribute{ID: attribute})
	entry := store.mappings["desk.line"]
	entry.Mapping.Columns = append(entry.Mapping.Columns, persistence.ColumnMapping{
		Attribute: attribute, Column: name, Storage: storage, Nullability: persistence.Optional})
	out, err := NewPostgresStore(db, world, []PostgresStoreMapping{store.mappings["desk.request"], entry})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func check(t *testing.T, db *sql.DB, err error, applied bool, lines string) {
	t.Helper()
	header := signedHeader
	if !applied {
		header = openHeader
	}
	if applied && err != nil || !applied && !digestConflict(err) {
		t.Errorf("applied want %v, err=%v", applied, err)
	}
	if got, want := stored(t, db), header+" | "+lines; got != want {
		t.Errorf("stored\n got %s\nwant %s", got, want)
	}
}

// The page shows the lines, and somebody detaches one while it is being built.
// Only a digest from the same snapshot belongs to the lines on the page.
func TestShownLinesAndDigestMustComeFromOneSnapshot(t *testing.T) {
	const detached = "1:R1:30.00:a 2:-:70.00:b 3:-:70.00:c 4:R2:40.00:d"
	for _, one := range []bool{true, false} {
		t.Run(fmt.Sprintf("one snapshot=%v", one), func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			ctx := context.Background()
			page, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
			if err != nil {
				t.Fatal(err)
			}
			defer page.Rollback()
			var total string
			if err := page.QueryRow(`SELECT sum(amount) FROM public.hdr_line WHERE request_no='R1'`).Scan(&total); err != nil || total != "100.00" {
				t.Fatalf("shown total %s, %v", total, err)
			}
			mustExec(t, db, `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`)
			var digest string
			if one {
				digest, err = store.detailDigest(ctx, headerOnlyRef, &PostgresTransaction{tx: page}, "")
			} else {
				digest, err = store.ReadDetailDigest(ctx, headerOnlyRef)
			}
			if err != nil {
				t.Fatal(err)
			}
			// A later digest describes 30, not the 100 on the page, and lets the
			// approval through: that is the mistake this case names.
			check(t, db, approve(ctx, store, store.UnitOfWork(), world, digest), !one, detached)
		})
	}
}

// The page reads in a read-only transaction, where a row lock is refused. The
// lock therefore belongs to the save, not to the digest read both sides share.
func TestShownReadCannotTakeTheHeaderLock(t *testing.T) {
	db, store, _ := headerOnlyFixture(t)
	ctx := context.Background()
	page, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Rollback()
	_, err = withLock{PostgresStore: store, statement: lockHeader}.DetailDigest(ctx, headerOnlyRef, &PostgresTransaction{tx: page})
	if err == nil || !strings.Contains(err.Error(), "25006") {
		t.Errorf("want read_only_sql_transaction, got %v", err)
	}
}

func TestShownEmptySet(t *testing.T) {
	for _, attach := range []bool{false, true} {
		t.Run(fmt.Sprintf("attach=%v", attach), func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			mustExec(t, db, `DELETE FROM public.hdr_line WHERE request_no='R1'`)
			digest, err := store.ReadDetailDigest(context.Background(), headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			lines := "3:-:70.00:c 4:R2:40.00:d"
			if attach {
				mustExec(t, db, `UPDATE public.hdr_line SET request_no='R1' WHERE line_no=3`)
				lines = "3:R1:70.00:c 4:R2:40.00:d"
			}
			check(t, db, approve(context.Background(), store, store.UnitOfWork(), world, digest), !attach, lines)
		})
	}
}

// The save unit reads an empty digest as "no expectation". The refusal of a
// declared guard without a digest has to be made before the save unit (#9367).
func TestShownDigestLeftOutIsNotRefusedByTheSaveUnit(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	mustExec(t, db, `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`)
	check(t, db, approve(context.Background(), store, store.UnitOfWork(), world, ""), true,
		"1:R1:30.00:a 2:-:70.00:b 3:-:70.00:c 4:R2:40.00:d")
}

// A header without a row version is still guarded by its state and the digest.
func TestShownLinesGuardAHeaderWithoutAVersion(t *testing.T) {
	for _, detach := range []bool{false, true} {
		t.Run(fmt.Sprintf("detach=%v", detach), func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			ctx := context.Background()
			entry := store.mappings["desk.request"]
			entry.Mapping.VersionAttribute = ""
			store, err := NewPostgresStore(db, world, []PostgresStoreMapping{entry, store.mappings["desk.line"]})
			if err != nil {
				t.Fatal(err)
			}
			digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			want := "R1:approved:7 R2:open:1 | " + shownLines
			if detach {
				mustExec(t, db, `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`)
				want = openHeader + " | 1:R1:30.00:a 2:-:70.00:b 3:-:70.00:c 4:R2:40.00:d"
			}
			approved := "approved"
			_, err = NewSaver(WithStore(store), WithUnitOfWork(store.UnitOfWork())).Save(ctx, &SaveUnit{
				Application: "desk", Pattern: "desk.approve", World: world,
				Changes: []EntityChange{{Data: "desk.request", Kind: ChangeKindUpdate, Key: headerOnlyKey,
					Fields:        PatchSet{"desk.request.state": {Value: &approved}},
					ExpectedState: map[core.CanonicalID]string{"desk.request.state": "open"},
					Relations: []RelationChange{{Relation: "desk.request.lines", Target: "desk.line",
						Kind: ChangeKindUpdate, ExpectedDetailDigest: digest}}}},
			})
			if detach != digestConflict(err) || !detach && err != nil {
				t.Errorf("detach=%v err=%v", detach, err)
			}
			if got := stored(t, db); got != want {
				t.Errorf("stored\n got %s\nwant %s", got, want)
			}
		})
	}
}

// What counts as a change of a declared value, by column type.
func TestShownLineValuesByType(t *testing.T) {
	for _, tc := range []struct {
		name, sqlType string
		storage       persistence.StorageType
		before, after string
		applied       bool
	}{
		{"char padding only", "char(5)", persistence.StorageVarchar, `'AB'`, `'AB   '`, true},
		{"char value", "char(5)", persistence.StorageVarchar, `'AB'`, `'AC'`, false},
		{"varchar trailing blank", "varchar(5)", persistence.StorageVarchar, `'AB'`, `'AB '`, false},
		{"NULL to empty text", "text", persistence.StorageText, `NULL`, `''`, false},
		{"numeric spelling", "numeric", persistence.StorageDecimal, `1.5`, `1.50`, true},
		{"boolean", "boolean", persistence.StorageBoolean, `true`, `false`, false},
		{"date unchanged", "date", persistence.StorageDate, `'2026-01-31'`, `'2026-01-31'`, true},
		{"date", "date", persistence.StorageDate, `'2026-01-31'`, `'2026-02-01'`, false},
		{"instant unchanged", "timestamptz", persistence.StorageDateTimeTZ, `'2026-01-31 00:00:00+00'`, `'2026-01-31 09:00:00+09'`, true},
		{"instant", "timestamptz", persistence.StorageDateTimeTZ, `'2026-01-31 00:00:00+00'`, `'2026-01-31 00:00:01+00'`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, store, world := headerOnlyFixture(t)
			store = mapLineColumn(t, db, store, world, "extra", tc.sqlType, tc.storage)
			mustExec(t, db, `UPDATE public.hdr_line SET extra=`+tc.before+` WHERE line_no=2`)
			digest, err := store.ReadDetailDigest(context.Background(), headerOnlyRef)
			if err != nil {
				t.Fatalf("the shown lines have no digest: %v", err)
			}
			mustExec(t, db, `UPDATE public.hdr_line SET extra=`+tc.after+` WHERE line_no=2`)
			check(t, db, approve(context.Background(), store, store.UnitOfWork(), world, digest), tc.applied, shownLines)
		})
	}
}

// A writer that never looks at the header still takes a key-share lock on it
// when the line has a foreign key, and the store's FOR UPDATE meets that lock.
// A deferred foreign key takes it at the writer's commit, so a save that reads
// the lines before then does not wait.
func TestShownLinesAndAnAttachUnderAForeignKey(t *testing.T) {
	const attach = `UPDATE public.hdr_line SET request_no='R1' WHERE line_no=3`
	const attached = "1:R1:30.00:a 2:R1:70.00:b 3:R1:70.00:c 4:R2:40.00:d"
	for _, tc := range []struct {
		name, constraint       string
		saveWaits, attachWaits bool
	}{
		{"foreign key", `ADD FOREIGN KEY (request_no) REFERENCES public.hdr_request`, true, true},
		{"deferred foreign key", `ADD FOREIGN KEY (request_no) REFERENCES public.hdr_request DEFERRABLE INITIALLY DEFERRED`, false, true},
		{"no foreign key", ``, false, false},
	} {
		setup := func(t *testing.T) (*sql.DB, *PostgresStore, headerOnlyWorld, string) {
			db, store, world := headerOnlyFixture(t)
			if tc.constraint != "" {
				mustExec(t, db, `ALTER TABLE public.hdr_line `+tc.constraint)
			}
			digest, err := store.ReadDetailDigest(context.Background(), headerOnlyRef)
			if err != nil {
				t.Fatal(err)
			}
			return db, store, world, digest
		}
		t.Run(tc.name+"/attach in progress", func(t *testing.T) {
			db, store, world, digest := setup(t)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			writer, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Rollback()
			mustExec(t, writer, attach)
			done := make(chan error, 1)
			go func() {
				done <- approve(ctx, store, store.UnitOfWork(), world, digest)
			}()
			finished, waited := false, false
			for deadline := time.Now().Add(10 * time.Second); !finished && !waited && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				select {
				case err = <-done:
					finished = true
				default:
					if e := db.QueryRow(`select exists(select 1 from pg_stat_activity where datname=current_database() and wait_event_type='Lock')`).Scan(&waited); e != nil {
						t.Fatal(e)
					}
				}
			}
			if waited != tc.saveWaits {
				t.Errorf("waited=%v, want %v", waited, tc.saveWaits)
			}
			if e := writer.Commit(); e != nil {
				t.Fatal(e)
			}
			if !finished {
				err = <-done
			}
			check(t, db, err, !tc.saveWaits, attached)
		})
		t.Run(tc.name+"/attach after the comparison", func(t *testing.T) {
			db, store, world, digest := setup(t)
			var attachErr error
			between := func() {
				tx, err := db.Begin()
				if err != nil {
					attachErr = err
					return
				}
				defer tx.Rollback()
				if _, attachErr = tx.Exec(`SET LOCAL lock_timeout='300ms'`); attachErr != nil {
					return
				}
				if _, attachErr = tx.Exec(attach); attachErr == nil {
					attachErr = tx.Commit()
				}
			}
			err := approve(context.Background(), withLock{PostgresStore: store, after: between}, store.UnitOfWork(), world, digest)
			lines := attached
			if tc.attachWaits {
				lines = shownLines
				if attachErr == nil || !strings.Contains(attachErr.Error(), "55P03") {
					t.Errorf("the attach should have waited: %v", attachErr)
				}
			} else if attachErr != nil {
				t.Errorf("the attach: %v", attachErr)
			}
			check(t, db, err, true, lines)
		})
	}
}

// A foreign key covers only a line being attached. Taking a line away or
// changing its amount locks nothing on the header, so a writer that leaves the
// header alone is neither waited for nor detected while it is in progress; the
// save applies to the lines as shown and the writer's change lands after it.
func TestShownLinesAndAWriterThatLeavesTheHeaderAlone(t *testing.T) {
	for _, tc := range []struct{ name, change, after string }{
		{"detach", `UPDATE public.hdr_line SET request_no=NULL WHERE line_no=2`, "1:R1:30.00:a 2:-:70.00:b 3:-:70.00:c 4:R2:40.00:d"},
		{"delete", `DELETE FROM public.hdr_line WHERE line_no=2`, "1:R1:30.00:a 3:-:70.00:c 4:R2:40.00:d"},
		{"amount", `UPDATE public.hdr_line SET amount=99 WHERE line_no=2`, "1:R1:30.00:a 2:R1:99.00:b 3:-:70.00:c 4:R2:40.00:d"},
	} {
		for _, committed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/committed before the save=%v", tc.name, committed), func(t *testing.T) {
				db, store, world := headerOnlyFixture(t)
				mustExec(t, db, `ALTER TABLE public.hdr_line ADD FOREIGN KEY (request_no) REFERENCES public.hdr_request`)
				digest, err := store.ReadDetailDigest(context.Background(), headerOnlyRef)
				if err != nil {
					t.Fatal(err)
				}
				writer, err := db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer writer.Rollback()
				mustExec(t, writer, tc.change)
				if committed {
					if err := writer.Commit(); err != nil {
						t.Fatal(err)
					}
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				err = approve(ctx, store, store.UnitOfWork(), world, digest)
				if !committed {
					if e := writer.Commit(); e != nil {
						t.Fatal(e)
					}
				}
				check(t, db, err, !committed, tc.after)
			})
		}
	}
}
