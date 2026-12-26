package saveunit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// Non-author review of #9487. RESULT lines are observations.

func reviewStore(t *testing.T, relations map[string][]semantic.Relation, tables []persistence.Mapping, ddl ...string) (*sql.DB, *PostgresStore, headerOnlyWorld) {
	t.Helper()
	db, _, _ := headerOnlyFixture(t)
	drop := `DROP TABLE IF EXISTS public.rv_line, public.rv_a, public.rv_b`
	mustExec(t, db, drop)
	t.Cleanup(func() { _, _ = db.Exec(drop) })
	for _, s := range ddl {
		mustExec(t, db, s)
	}
	ns := semantic.Namespace{ID: "rv"}
	var maps []PostgresStoreMapping
	for _, m := range tables {
		d := semantic.Data{ID: m.SemanticData, Relations: relations[string(m.SemanticData)]}
		for _, c := range m.Columns {
			d.Attributes = append(d.Attributes, semantic.Attribute{ID: c.Attribute})
		}
		ns.Data = append(ns.Data, d)
		if len(d.Relations) > 0 {
			ns.Capabilities = append(ns.Capabilities, semantic.Capability{ID: m.SemanticData + ".approve", DetailGuard: semantic.DetailGuardDigest,
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: m.SemanticData}})
		}
		var key []KeyPart
		for i, a := range m.PrimaryKey {
			key = append(key, KeyPart{Label: fmt.Sprintf("k%d", i), Attribute: a})
		}
		maps = append(maps, PostgresStoreMapping{Key: key, Mapping: m})
	}
	world := headerOnlyWorld{ns}
	store, err := NewPostgresStore(db, world, maps)
	if err != nil {
		t.Fatal(err)
	}
	return db, store, world
}

func rvMap(data, table string, keys []string, cols ...string) persistence.Mapping {
	m := persistence.Mapping{SemanticData: core.CanonicalID(data), Table: "public." + table}
	for _, k := range keys {
		m.PrimaryKey = append(m.PrimaryKey, core.CanonicalID(data+"."+k))
	}
	for _, c := range cols {
		m.Columns = append(m.Columns, persistence.ColumnMapping{Attribute: core.CanonicalID(data + "." + c), Column: c, Storage: persistence.StorageVarchar, Nullability: persistence.Optional})
	}
	return m
}

func rvRel(id string, pairs ...string) semantic.Relation {
	r := semantic.Relation{ID: core.CanonicalID(id), Target: "rv.line", Cardinality: "many"}
	for i := 0; i < len(pairs); i += 2 {
		r.Keys = append(r.Keys, semantic.RelationKey{SourceAttribute: core.CanonicalID(pairs[i]), TargetAttribute: core.CanonicalID(pairs[i+1])})
	}
	return r
}

func rvLine(kind ChangeKind, no string, fields ...string) EntityChange {
	c := EntityChange{Data: "rv.line", Kind: kind, Key: EncodeKey(KeyValue{Attribute: "rv.line.no", Value: no}), Fields: PatchSet{}}
	for i := 0; i < len(fields); i += 2 {
		v := fields[i+1]
		c.Fields["rv.line."+fields[i]] = FieldChange{Value: &v}
	}
	return c
}

func save(ctx context.Context, store Store, begin UnitOfWorkTx, world SemanticWorld, changes ...EntityChange) error {
	_, err := NewSaver(WithStore(store), WithUnitOfWork(begin)).Save(ctx, &SaveUnit{Application: "rv", Pattern: "rv.p", World: world, Changes: changes})
	return err
}

func free(t *testing.T, db *sql.DB, table, where string) bool {
	t.Helper()
	var ok bool
	if err := db.QueryRow(`select exists(select 1 from public.` + table + ` where ` + where + ` for update skip locked)`).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

func describe(err error) string {
	if err == nil {
		return "ok"
	}
	var s *SaveError
	var p *pgconn.PgError
	out := ""
	if errors.As(err, &s) {
		out = s.Code
	}
	if errors.As(err, &p) {
		out += "/" + p.Code
	}
	if out == "" {
		out = err.Error()
	}
	return out
}

func hold(t *testing.T, db *sql.DB, statement string) *sql.Tx {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	mustExec(t, tx, statement)
	return tx
}

// A header with a two-column key; a move that states one of the two columns.
func TestReviewCompositeHeader(t *testing.T) {
	rel := map[string][]semantic.Relation{"rv.a": {rvRel("rv.a.lines", "rv.a.y", "rv.line.y", "rv.a.n", "rv.line.n")}}
	tables := []persistence.Mapping{rvMap("rv.a", "rv_a", []string{"y", "n"}, "y", "n", "s"), rvMap("rv.line", "rv_line", []string{"no"}, "no", "y", "n", "p")}
	ddl := []string{`CREATE TABLE public.rv_a (y text, n text, s text, PRIMARY KEY(y,n))`, `CREATE TABLE public.rv_line (no text PRIMARY KEY, y text, n text, p text)`,
		`INSERT INTO public.rv_a VALUES ('25','2','o'),('25','1','o'),('26','1','o')`, `INSERT INTO public.rv_line VALUES ('1','25','1','5')`}
	for _, tc := range []struct {
		name, held string
		change     EntityChange
		waits      bool
	}{
		{"price/own", "y='25' and n='1'", rvLine(ChangeKindUpdate, "1", "p", "9"), true},
		{"price/other", "y='25' and n='2'", rvLine(ChangeKindUpdate, "1", "p", "9"), false},
		{"move n only/old", "y='25' and n='1'", rvLine(ChangeKindUpdate, "1", "n", "2"), true},
		{"move n only/new", "y='25' and n='2'", rvLine(ChangeKindUpdate, "1", "n", "2"), true},
		{"move n only/unrelated", "y='26' and n='1'", rvLine(ChangeKindUpdate, "1", "n", "2"), false},
		{"create/its header", "y='25' and n='2'", rvLine(ChangeKindCreate, "2", "y", "25", "n", "2", "p", "1"), true},
		{"create/half a key", "y='25' and n='2'", rvLine(ChangeKindCreate, "2", "y", "25", "p", "1"), false},
		{"delete/own", "y='25' and n='1'", rvLine(ChangeKindDelete, "1"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, store, world := reviewStore(t, rel, tables, ddl...)
			hold(t, db, `SELECT 1 FROM public.rv_a WHERE `+tc.held+` FOR UPDATE`)
			err := save(context.Background(), store, impatientBegin(t, store), world, tc.change)
			t.Logf("RESULT composite %s: %s", tc.name, describe(err))
			if waited := err != nil && strings.Contains(err.Error(), "55P03"); waited != tc.waits || err != nil && !waited {
				t.Errorf("waits=%v want %v: %v", waited, tc.waits, err)
			}
		})
	}
}

var twoTables = []persistence.Mapping{rvMap("rv.b", "rv_b", []string{"id"}, "id", "s"), rvMap("rv.a", "rv_a", []string{"id"}, "id", "s"), rvMap("rv.line", "rv_line", []string{"no"}, "no", "a", "b", "p")}
var twoDDL = []string{`CREATE TABLE public.rv_a (id text PRIMARY KEY, s text)`, `CREATE TABLE public.rv_b (id text PRIMARY KEY, s text)`,
	`CREATE TABLE public.rv_line (no text PRIMARY KEY, a text, b text, p text)`,
	`INSERT INTO public.rv_a VALUES ('2','o'),('1','o')`, `INSERT INTO public.rv_b VALUES ('2','o'),('1','o')`,
	`INSERT INTO public.rv_line VALUES ('1','1','2','5'),('2','2','1','5')`}

// race starts two saves at once and counts how they ended.
func race(t *testing.T, store *PostgresStore, world SemanticWorld, x, y []EntityChange) map[string]int {
	t.Helper()
	out := map[string]int{}
	for i := 0; i < 12; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		done := make(chan error, 2)
		for _, c := range [][]EntityChange{x, y} {
			go func() { done <- save(ctx, store, store.UnitOfWork(), world, c...) }()
		}
		out[describe(<-done)]++
		out[describe(<-done)]++
		cancel()
	}
	return out
}

// Two headers of different Data: both are held, in an order that does not
// depend on the row.
func TestReviewTwoParentData(t *testing.T) {
	rel := map[string][]semantic.Relation{"rv.a": {rvRel("rv.a.lines", "rv.a.id", "rv.line.a")}, "rv.b": {rvRel("rv.b.lines", "rv.b.id", "rv.line.b")}}
	for _, held := range []string{"rv_a", "rv_b"} {
		t.Run(held, func(t *testing.T) {
			db, store, world := reviewStore(t, rel, twoTables, twoDDL...)
			id := map[string]string{"rv_a": "1", "rv_b": "2"}[held]
			hold(t, db, `SELECT 1 FROM public.`+held+` WHERE id='`+id+`' FOR UPDATE`)
			err := save(context.Background(), store, impatientBegin(t, store), world, rvLine(ChangeKindUpdate, "1", "p", "9"))
			t.Logf("RESULT two parents, %s held: %s", held, describe(err))
			if err == nil || !strings.Contains(err.Error(), "55P03") {
				t.Errorf("did not wait for %s: %v", held, err)
			}
		})
	}
	db, store, world := reviewStore(t, rel, twoTables, twoDDL...)
	_ = db
	t.Logf("RESULT two parents race: %v", race(t, store, world, []EntityChange{rvLine(ChangeKindUpdate, "1", "p", "8")}, []EntityChange{rvLine(ChangeKindUpdate, "2", "p", "8")}))
}

// One header Data reached by two relations (from / to): is the order the key's?
func TestReviewOneHeaderDataTwoRelations(t *testing.T) {
	rel := map[string][]semantic.Relation{"rv.a": {rvRel("rv.a.from", "rv.a.id", "rv.line.a"), rvRel("rv.a.to", "rv.a.id", "rv.line.b")}}
	db, store, world := reviewStore(t, rel, twoTables, twoDDL...)
	// line 2 is a=2, b=1. Hold 1: does its update hold 2 while it waits?
	holder := hold(t, db, `SELECT 1 FROM public.rv_a WHERE id='1' FOR UPDATE`)
	done := make(chan error, 1)
	go func() {
		done <- save(context.Background(), store, store.UnitOfWork(), world, rvLine(ChangeKindUpdate, "2", "p", "9"))
	}()
	waitForLock(t, db, done)
	t.Logf("RESULT same header twice: the header with the larger key is held while waiting for the smaller = %v", !free(t, db, "rv_a", "id='2'"))
	holder.Rollback()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	t.Logf("RESULT same header twice race: %v", race(t, store, world, []EntityChange{rvLine(ChangeKindUpdate, "1", "p", "8")}, []EntityChange{rvLine(ChangeKindUpdate, "2", "p", "8")}))
}

// One save unit with lines of two headers, stated in opposite orders.
func TestReviewOneUnitManyHeaders(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	x := []EntityChange{lineChange(ChangeKindUpdate, "1", "desk.line.amount", "31"), lineChange(ChangeKindUpdate, "4", "desk.line.amount", "41")}
	y := []EntityChange{lineChange(ChangeKindUpdate, "4", "desk.line.amount", "42"), lineChange(ChangeKindUpdate, "2", "desk.line.amount", "72")}
	_ = db
	t.Logf("RESULT unit of two headers, not compared: %v", race(t, store, world, x, y))
	guardRequestLines(world)
	t.Logf("RESULT unit of two headers, compared: %v", race(t, store, world, x, y))
	z := []EntityChange{y[1], y[0]}
	t.Logf("RESULT unit of two headers, compared, both stated R1 first: %v", race(t, store, world, x, z))
}

// A line of no header is attached while its price is being changed.
func TestReviewAttachWhileThePriceChanges(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	guardRequestLines(world)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	attached, goAttach := make(chan struct{}, 1), make(chan struct{})
	written, goPrice := make(chan struct{}, 1), make(chan struct{})
	attach, price := make(chan error, 1), make(chan error, 1)
	go func() {
		attach <- saveLine(ctx, pausedApply{store, attached, goAttach}, store.UnitOfWork(), world, lineChange(ChangeKindUpdate, "3", "desk.line.request_no", "R1"))
	}()
	<-attached
	go func() {
		price <- saveLine(ctx, pausedApply{store, written, goPrice}, store.UnitOfWork(), world, lineChange(ChangeKindUpdate, "3", "desk.line.amount", "99"))
	}()
	waitForLock(t, db, price)
	close(goAttach)
	if err := <-attach; err != nil {
		t.Fatal(err)
	}
	<-written
	digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
	if err != nil {
		t.Fatal(err)
	}
	err = approve(ctx, store, impatientBegin(t, store), world, digest)
	close(goPrice)
	t.Logf("RESULT attach during a price change: approval=%s price=%s stored=%s", describe(err), describe(<-price), stored(t, db))
}

// The same end state without any overlap: the approval commits, then the line changes.
func TestReviewLineChangedAfterTheApproval(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	guardRequestLines(world)
	ctx := context.Background()
	digest, err := store.ReadDetailDigest(ctx, headerOnlyRef)
	if err != nil {
		t.Fatal(err)
	}
	a := approve(ctx, store, store.UnitOfWork(), world, digest)
	b := saveLine(ctx, store, store.UnitOfWork(), world, lineChange(ChangeKindUpdate, "2", "desk.line.amount", "99"))
	t.Logf("RESULT line changed after the approval: approval=%s line=%s stored=%s", describe(a), describe(b), stored(t, db))
}

// A database user that may write the lines and only read the header.
func TestReviewUserWithoutUpdateOnTheHeader(t *testing.T) {
	db, store, world := headerOnlyFixture(t)
	mustExec(t, db, `DROP ROLE IF EXISTS rv_lines`)
	mustExec(t, db, `CREATE ROLE rv_lines`)
	t.Cleanup(func() { _, _ = db.Exec(`DROP OWNED BY rv_lines; DROP ROLE rv_lines`) })
	mustExec(t, db, `GRANT SELECT ON public.hdr_request TO rv_lines`)
	mustExec(t, db, `GRANT SELECT, INSERT, UPDATE, DELETE ON public.hdr_line TO rv_lines`)
	dsn, err := url.Parse(os.Getenv("TEI_SAVEUNIT_PG_DSN"))
	if err != nil {
		t.Fatal("not a URL")
	}
	query := dsn.Query()
	query.Set("role", "rv_lines")
	dsn.RawQuery = query.Encode()
	lines, err := sql.Open("pgx", dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lines.Close() })
	store.db = lines
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	before := saveLine(ctx, store, store.UnitOfWork(), world, lineChange(ChangeKindUpdate, "2", "desk.line.amount", "98"))
	guardRequestLines(world)
	after := saveLine(ctx, store, store.UnitOfWork(), world, lineChange(ChangeKindUpdate, "2", "desk.line.amount", "99"))
	t.Logf("RESULT header read-only user: not compared=%s compared=%s", describe(before), describe(after))
}
