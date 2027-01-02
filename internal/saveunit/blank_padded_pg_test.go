package saveunit_test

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
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

type blankPaddedWorld struct{ ns []semantic.Namespace }

func (w blankPaddedWorld) Semantics() []semantic.Namespace { return w.ns }

func blankPaddedOpen(t *testing.T, ddl ...string) *sql.DB {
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
	for _, s := range ddl {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("fixture %s: %v", s, err)
		}
	}
	return db
}

func blankPaddedMapping(data, table string, key []string, cols ...[2]string) saveunit.PostgresStoreMapping {
	m := persistence.Mapping{ID: core.CanonicalID(data), SemanticData: core.CanonicalID(data), Table: table}
	for _, c := range cols {
		m.Columns = append(m.Columns, persistence.ColumnMapping{
			Attribute: core.CanonicalID(data + "." + c[0]), Column: c[0],
			Storage: persistence.StorageType(c[1]), Nullability: persistence.Optional,
		})
	}
	out := saveunit.PostgresStoreMapping{Mapping: m}
	for _, k := range key {
		out.Mapping.PrimaryKey = append(out.Mapping.PrimaryKey, core.CanonicalID(data+"."+k))
		out.Key = append(out.Key, saveunit.KeyPart{Label: k, Attribute: core.CanonicalID(data + "." + k)})
	}
	return out
}

// blankPaddedFixture: kid.row (int key, char/domain/varchar/text columns), kid.ckey
// (char(7) key), kid.vkey (varchar(7) key).
func blankPaddedFixture(t *testing.T) (*sql.DB, *saveunit.PostgresStore, blankPaddedWorld) {
	t.Helper()
	db := blankPaddedOpen(t,
		`drop table if exists public.bp_su_row, public.bp_su_ckey, public.bp_su_vkey`,
		`drop domain if exists public.bp_su_code`,
		`create domain public.bp_su_code as char(7)`,
		`create table public.bp_su_row (id bigint primary key, c char(7), d public.bp_su_code, v varchar(7), t text)`,
		`create table public.bp_su_ckey (code char(7) primary key, note text)`,
		`create table public.bp_su_vkey (code varchar(7) primary key, note text)`,
	)
	data := func(id string, attrs ...string) semantic.Data {
		d := semantic.Data{ID: core.CanonicalID(id)}
		for _, a := range attrs {
			d.Attributes = append(d.Attributes, semantic.Attribute{ID: core.CanonicalID(id + "." + a), TypeRef: "std.text"})
		}
		return d
	}
	row := data("kid.row", "id", "c", "d", "v", "t")
	row.Attributes[1].Immutable = true
	row.Attributes[3].Immutable = true
	world := blankPaddedWorld{ns: []semantic.Namespace{{ID: "kid", Data: []semantic.Data{row, data("kid.ckey", "code", "note"), data("kid.vkey", "code", "note")}}}}
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{
		blankPaddedMapping("kid.row", "public.bp_su_row", []string{"id"}, [2]string{"id", "int64"}, [2]string{"c", "varchar"}, [2]string{"d", "varchar"}, [2]string{"v", "varchar"}, [2]string{"t", "text"}),
		blankPaddedMapping("kid.ckey", "public.bp_su_ckey", []string{"code"}, [2]string{"code", "varchar"}, [2]string{"note", "text"}),
		blankPaddedMapping("kid.vkey", "public.bp_su_vkey", []string{"code"}, [2]string{"code", "varchar"}, [2]string{"note", "text"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, store, world
}

func blankPaddedExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// blankPaddedKey builds the key of one row from its column=value form.
func blankPaddedKey(data, key string) string {
	column, value, _ := strings.Cut(key, "=")
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: core.CanonicalID(data + "." + column), Value: value})
}

func blankPaddedRead(t *testing.T, s *saveunit.PostgresStore, data, key string) map[string]*string {
	t.Helper()
	k := saveunit.EntityKey{Data: core.CanonicalID(data), Key: blankPaddedKey(data, key)}
	snap, err := s.ReadSnapshot([]saveunit.EntityKey{k})
	if err != nil {
		t.Fatalf("ReadSnapshot %s %q: %v", data, key, err)
	}
	row, ok := snap[k]
	if !ok {
		t.Fatalf("ReadSnapshot %s %q: row absent", data, key)
	}
	return row
}

func blankPaddedShow(p *string) string {
	if p == nil {
		return "NULL"
	}
	return fmt.Sprintf("%q", *p)
}

func blankPaddedWant(t *testing.T, what string, got *string, want string) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s = %s, want %q", what, blankPaddedShow(got), want)
	}
}

func blankPaddedApply(t *testing.T, s *saveunit.PostgresStore, w blankPaddedWorld, changes ...saveunit.EntityChange) (saveunit.StoreSnapshot, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.UnitOfWork().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := s.ApplyChanges(ctx, &saveunit.SaveUnit{World: w, Changes: changes}, tx)
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return snap, nil
}

func blankPaddedUpdate(data, key, field, value string) saveunit.EntityChange {
	return saveunit.EntityChange{Data: core.CanonicalID(data), Key: blankPaddedKey(data, key), Kind: saveunit.ChangeKindUpdate,
		Fields: saveunit.PatchSet{data + "." + field: {Value: &value}}}
}

func blankPaddedSnapshotText(t *testing.T) {
	db, s, _ := blankPaddedFixture(t)
	cases := []struct{ name, stored, ch, vc string }{
		{"plain", "AB", "AB", "AB"},
		{"trailing_space", "AB ", "AB", "AB "},
		{"ideographic_space", "AB\u3000", "AB\u3000", "AB\u3000"},
		{"ideographic_then_space", "AB\u3000 ", "AB\u3000", "AB\u3000 "},
		{"tab", "AB\t", "AB\t", "AB\t"},
		{"newline", "AB\n", "AB\n", "AB\n"},
		{"nbsp", "AB\u00a0", "AB\u00a0", "AB\u00a0"},
		{"leading", " AB", " AB", " AB"},
		{"inner", "A B", "A B", "A B"},
		{"control_full_width", "ABCDEFG", "ABCDEFG", "ABCDEFG"},
	}
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			blankPaddedExec(t, db, `insert into public.bp_su_row values ($1,$2::text,$2::text,$2::text,$2::text)`, i+1, c.stored)
			got := blankPaddedRead(t, s, "kid.row", fmt.Sprintf("id=%d", i+1))
			t.Run("char", func(t *testing.T) { blankPaddedWant(t, "char(7)", got["kid.row.c"], c.ch) })
			t.Run("domain", func(t *testing.T) { blankPaddedWant(t, "domain over char(7)", got["kid.row.d"], c.ch) })
			t.Run("control_varchar", func(t *testing.T) { blankPaddedWant(t, "varchar(7)", got["kid.row.v"], c.vc) })
			t.Run("control_text", func(t *testing.T) { blankPaddedWant(t, "text", got["kid.row.t"], c.stored) })
		})
	}
}

func blankPaddedBlankAndNull(t *testing.T) {
	db, s, _ := blankPaddedFixture(t)
	blankPaddedExec(t, db, `insert into public.bp_su_row values (1,'','','',''),(2,'       ','   ','   ','   '),(3,null,null,null,null)`)
	for _, key := range []string{"id=1", "id=2"} {
		t.Run("blank_"+key[3:], func(t *testing.T) {
			got := blankPaddedRead(t, s, "kid.row", key)
			blankPaddedWant(t, "char(7) blank", got["kid.row.c"], "")
			blankPaddedWant(t, "domain blank", got["kid.row.d"], "")
		})
	}
	t.Run("control_varchar_blanks_kept", func(t *testing.T) {
		blankPaddedWant(t, "varchar blanks", blankPaddedRead(t, s, "kid.row", "id=2")["kid.row.v"], "   ")
	})
	t.Run("control_null", func(t *testing.T) {
		got := blankPaddedRead(t, s, "kid.row", "id=3")
		for _, a := range []string{"kid.row.c", "kid.row.d", "kid.row.v", "kid.row.t"} {
			if v, ok := got[a]; !ok || v != nil {
				t.Errorf("%s = %s (present=%v), want NULL", a, blankPaddedShow(v), ok)
			}
		}
	})
}

// E6: the value as read is presented back.
func blankPaddedReadThenPrecondition(t *testing.T) {
	db, s, w := blankPaddedFixture(t)
	blankPaddedExec(t, db, `insert into public.bp_su_row (id,c,d,t) values (1,'AB','AB','x'),(2,'','','x'),(3,null,null,'x')`)

	t.Run("read_value_is_trimmed_and_guards_the_same_row", func(t *testing.T) {
		got := blankPaddedRead(t, s, "kid.row", "id=1")["kid.row.c"]
		blankPaddedWant(t, "value used as precondition", got, "AB")
		ch := blankPaddedUpdate("kid.row", "id=1", "t", "y")
		ch.ExpectedState = map[core.CanonicalID]string{"kid.row.c": *got, "kid.row.d": *got}
		if _, err := blankPaddedApply(t, s, w, ch); err != nil {
			t.Fatalf("precondition with the value read was refused: %v", err)
		}
	})
	conflict := func(t *testing.T, ch saveunit.EntityChange) {
		t.Helper()
		_, err := blankPaddedApply(t, s, w, ch)
		var c *saveunit.ExpectedStateConflict
		if !errors.As(err, &c) {
			t.Fatalf("err = %v, want ExpectedStateConflict", err)
		}
	}
	expect := func(key, value string) saveunit.EntityChange {
		ch := blankPaddedUpdate("kid.row", key, "t", "z")
		ch.ExpectedState = map[core.CanonicalID]string{"kid.row.c": value}
		return ch
	}
	expectNull := func(key string) saveunit.EntityChange {
		ch := blankPaddedUpdate("kid.row", key, "t", "z")
		ch.ExpectedNullState = map[core.CanonicalID]bool{"kid.row.c": true}
		return ch
	}
	t.Run("control_AB_literal_matches", func(t *testing.T) {
		if _, err := blankPaddedApply(t, s, w, expect("id=1", "AB")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("control_empty_matches_blank_row", func(t *testing.T) {
		if _, err := blankPaddedApply(t, s, w, expect("id=2", "")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("control_empty_does_not_match_null", func(t *testing.T) { conflict(t, expect("id=3", "")) })
	t.Run("control_null_does_not_match_blank", func(t *testing.T) { conflict(t, expectNull("id=2")) })
	t.Run("control_null_matches_null", func(t *testing.T) {
		if _, err := blankPaddedApply(t, s, w, expectNull("id=3")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("control_wrong_value_conflicts", func(t *testing.T) { conflict(t, expect("id=1", "A")) })
}

// E6: an immutable char(7) column presented back with the trimmed value is not a change.
func blankPaddedImmutableUnchanged(t *testing.T) {
	db, s, _ := blankPaddedFixture(t)
	blankPaddedExec(t, db, `insert into public.bp_su_row (id,c,v,t) values (1,'AB','AB','x')`)
	t.Run("same_trimmed_value_is_accepted", func(t *testing.T) {
		if err := s.CheckImmutableChange(blankPaddedUpdate("kid.row", "id=1", "c", "AB")); err != nil {
			t.Fatalf("unchanged char(7) value refused: %v", err)
		}
	})
	for name, sent := range map[string]string{"full_width": "AB     ", "one_blank": "AB "} {
		t.Run("padded_input_"+name+"_is_accepted", func(t *testing.T) {
			if err := s.CheckImmutableChange(blankPaddedUpdate("kid.row", "id=1", "c", sent)); err != nil {
				t.Fatalf("the blanks of a char(7) value were taken as a change: %v", err)
			}
		})
	}
	for name, sent := range map[string][2]string{"varchar_blank": {"v", "AB "}, "char_tab": {"c", "AB\t"}} {
		t.Run("control_"+name+"_is_refused", func(t *testing.T) {
			var changed *saveunit.UnchangedField
			if err := s.CheckImmutableChange(blankPaddedUpdate("kid.row", "id=1", sent[0], sent[1])); !errors.As(err, &changed) {
				t.Fatalf("err = %v, want an immutable field change", err)
			}
		})
	}
	t.Run("control_real_change_is_refused", func(t *testing.T) {
		if err := s.CheckImmutableChange(blankPaddedUpdate("kid.row", "id=1", "c", "AC")); err == nil {
			t.Fatal("a real change of an immutable column was accepted")
		}
	})
}

func blankPaddedCharKey(t *testing.T) {
	db, s, w := blankPaddedFixture(t)
	blankPaddedExec(t, db, `insert into public.bp_su_ckey values ('AB','one'),('','blank')`)
	for _, c := range []struct{ name, key, want string }{{"AB", "code=AB", "AB"}, {"blank", "code=", ""}} {
		t.Run(c.name+"_key_column_reads_trimmed", func(t *testing.T) {
			blankPaddedWant(t, "key column", blankPaddedRead(t, s, "kid.ckey", c.key)["kid.ckey.code"], c.want)
		})
		t.Run("control_"+c.name+"_key_finds_row_for_update", func(t *testing.T) {
			snap, err := blankPaddedApply(t, s, w, blankPaddedUpdate("kid.ckey", c.key, "note", "u-"+c.name))
			if err != nil {
				t.Fatal(err)
			}
			blankPaddedWant(t, "note", snap[saveunit.EntityKey{Data: "kid.ckey", Key: blankPaddedKey("kid.ckey", c.key)}]["kid.ckey.note"], "u-"+c.name)
		})
	}
}

func blankPaddedVarcharKeysStayDistinct(t *testing.T) {
	db, s, w := blankPaddedFixture(t)
	blankPaddedExec(t, db, `insert into public.bp_su_vkey values ('AB','first'),('AB ','second')`)
	read := blankPaddedRead(t, s, "kid.vkey", "code=AB ")
	blankPaddedWant(t, "value read from the second row", read["kid.vkey.code"], "AB ")
	if t.Failed() {
		return
	}
	ch := blankPaddedUpdate("kid.vkey", "code="+*read["kid.vkey.code"], "note", "touched")
	ch.ExpectedState = map[core.CanonicalID]string{"kid.vkey.code": *read["kid.vkey.code"]}
	if _, err := blankPaddedApply(t, s, w, ch); err != nil {
		t.Fatal(err)
	}
	blankPaddedWant(t, "first row", blankPaddedRead(t, s, "kid.vkey", "code=AB")["kid.vkey.note"], "first")
	blankPaddedWant(t, "second row", blankPaddedRead(t, s, "kid.vkey", "code=AB ")["kid.vkey.note"], "touched")
}

func blankPaddedReads(t *testing.T) {
	db, s, w := blankPaddedFixture(t)
	blankPaddedExec(t, db, `insert into public.bp_su_row (id,c,v,t) values (1,'A','A','x'),(2,'B','B','x'),(3,'C','C','x')`)

	t.Run("control_missing_row_is_absent", func(t *testing.T) {
		k := saveunit.EntityKey{Data: "kid.row", Key: blankPaddedKey("kid.row", "id=99")}
		snap, err := s.ReadSnapshot([]saveunit.EntityKey{k})
		if err != nil {
			t.Fatal(err)
		}
		if row, ok := snap[k]; ok {
			t.Fatalf("missing row present: %v", row)
		}
	})
	var after saveunit.StoreSnapshot
	row := func(id string) map[string]*string {
		return after[saveunit.EntityKey{Data: "kid.row", Key: blankPaddedKey("kid.row", "id="+id)}]
	}
	t.Run("control_several_keys_in_one_transaction", func(t *testing.T) {
		var err error
		after, err = blankPaddedApply(t, s, w, blankPaddedUpdate("kid.row", "id=1", "t", "1"), blankPaddedUpdate("kid.row", "id=2", "t", "2"), blankPaddedUpdate("kid.row", "id=3", "t", "3"))
		if err != nil {
			t.Fatal(err)
		}
		for id, v := range map[string]string{"1": "A", "2": "B", "3": "C"} {
			blankPaddedWant(t, "t of "+id, row(id)["kid.row.t"], id)
			blankPaddedWant(t, "varchar of "+id, row(id)["kid.row.v"], v)
		}
	})
	t.Run("char_in_post_change_snapshot", func(t *testing.T) {
		for id, v := range map[string]string{"1": "A", "2": "B", "3": "C"} {
			blankPaddedWant(t, "char of "+id, row(id)["kid.row.c"], v)
		}
	})
	t.Run("control_failing_query_code", func(t *testing.T) {
		bad, err := saveunit.NewPostgresStore(db, w, []saveunit.PostgresStoreMapping{
			blankPaddedMapping("kid.row", "public.bp_su_row", []string{"id"}, [2]string{"id", "int64"}, [2]string{"nope", "text"}),
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = bad.ReadSnapshot([]saveunit.EntityKey{{Data: "kid.row", Key: blankPaddedKey("kid.row", "id=1")}})
		var se *saveunit.SaveError
		if !errors.As(err, &se) || se.Code != "SAVE_PG_READ_FAILED" {
			t.Fatalf("err = %v, want SAVE_PG_READ_FAILED", err)
		}
	})
}

// E10: other types read by ReadSnapshot keep the text the unfixed source gave.
func blankPaddedSnapshotOtherTypes(t *testing.T) {
	db := blankPaddedOpen(t,
		`drop table if exists public.bp_su_other`,
		`create table public.bp_su_other (id bigint primary key, day date, n numeric(10,2), i integer, at timestamptz, b boolean, j jsonb)`,
		`insert into public.bp_su_other values (1,'2026-03-31',12.50,42,'2026-03-31 12:34:56.5+00',true,'{"a": "x  "}')`,
	)
	s, err := saveunit.NewPostgresStore(db, blankPaddedWorld{}, []saveunit.PostgresStoreMapping{
		blankPaddedMapping("kid.o", "public.bp_su_other", []string{"id"}, [2]string{"id", "int64"}, [2]string{"day", "date"}, [2]string{"n", "decimal"},
			[2]string{"i", "int64"}, [2]string{"at", "datetimetz"}, [2]string{"b", "boolean"}, [2]string{"j", "json"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := blankPaddedRead(t, s, "kid.o", "id=1")
	at := time.Date(2026, 3, 31, 12, 34, 56, 500000000, time.UTC).In(time.Local).Format(time.RFC3339Nano)
	for a, want := range map[string]string{"day": "2026-03-31T00:00:00Z", "n": "12.50", "i": "42", "at": at, "b": "true", "j": `{"a": "x  "}`} {
		blankPaddedWant(t, "control "+a, got["kid.o."+a], want)
	}
}

// TestABlankPaddedColumnIsReadWithoutItsPadding covers #9324: a char(n) result column loses its
// padding when it is read, and varchar and text keep their trailing blanks.
func TestABlankPaddedColumnIsReadWithoutItsPadding(t *testing.T) {
	t.Run("SnapshotText", blankPaddedSnapshotText)
	t.Run("BlankAndNull", blankPaddedBlankAndNull)
	t.Run("ReadThenPrecondition", blankPaddedReadThenPrecondition)
	t.Run("ImmutableUnchanged", blankPaddedImmutableUnchanged)
	t.Run("CharKey", blankPaddedCharKey)
	t.Run("VarcharKeysStayDistinct", blankPaddedVarcharKeysStayDistinct)
	t.Run("Reads", blankPaddedReads)
	t.Run("SnapshotOtherTypes", blankPaddedSnapshotOtherTypes)
	t.Run("ClosedDomainTrailingBlank", blankPaddedClosedDomain)
}

// A closed-domain value that ends in a blank cannot be read back from char(n),
// so writing it there is refused. varchar keeps it, and a value without the
// blank is written to either.
func blankPaddedClosedDomain(t *testing.T) {
	db := blankPaddedOpen(t,
		`drop table if exists public.bp_su_domain`,
		`create table public.bp_su_domain (id bigint primary key, c char(7), v varchar(7))`,
	)
	data := semantic.Data{ID: "kid.row", Attributes: []semantic.Attribute{
		{ID: "kid.row.id", TypeRef: "std.text"}, {ID: "kid.row.c", TypeRef: "kid.kind"}, {ID: "kid.row.v", TypeRef: "kid.kind"},
	}}
	// c reaches the value list through an alias, as a declared type may.
	data.Attributes[1].TypeRef = "kid.alias"
	world := blankPaddedWorld{ns: []semantic.Namespace{{ID: "kid", Data: []semantic.Data{data}, Types: []semantic.Type{
		{ID: "kid.kind", Kind: semantic.TypeAlias, Underlying: "std.text", Values: []string{"AB", "AB "}},
		{ID: "kid.alias", Kind: semantic.TypeAlias, Underlying: "kid.kind"},
	}}}}
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{
		blankPaddedMapping("kid.row", "public.bp_su_domain", []string{"id"}, [2]string{"id", "int64"}, [2]string{"c", "varchar"}, [2]string{"v", "varchar"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	// field is the full attribute ID or the local name; the store takes both.
	create := func(id, field, value string) error {
		_, err := blankPaddedApply(t, store, world, saveunit.EntityChange{Data: "kid.row", Key: blankPaddedKey("kid.row", "id="+id), Kind: saveunit.ChangeKindCreate,
			Fields: saveunit.PatchSet{field: {Value: &value}}})
		return err
	}
	refused := func(what string, err error) {
		var saveErr *saveunit.SaveError
		if !errors.As(err, &saveErr) || saveErr.Code != "SAVE_PG_TRAILING_BLANK_ON_CHAR" {
			t.Fatalf("%s: err = %v, want the trailing-blank refusal", what, err)
		}
	}
	refused("create on char(7)", create("1", "kid.row.c", "AB "))
	refused("create on char(7) by local name", create("1", "c", "AB "))
	if err := create("2", "kid.row.c", "AB"); err != nil {
		t.Fatalf("control: a value without the blank was refused: %v", err)
	}
	if err := create("3", "v", "AB "); err != nil {
		t.Fatalf("control: varchar keeps the blank and was refused: %v", err)
	}
	_, err = blankPaddedApply(t, store, world, blankPaddedUpdate("kid.row", "id=2", "c", "AB "))
	refused("update on char(7)", err)
	value := "AB "
	_, err = blankPaddedApply(t, store, world, saveunit.EntityChange{Data: "kid.row", Key: blankPaddedKey("kid.row", "id=2"),
		Kind: saveunit.ChangeKindUpdate, Fields: saveunit.PatchSet{"c": {Value: &value}}})
	refused("update on char(7) by local name", err)
	var rows int
	if err := db.QueryRow(`select count(*) from public.bp_su_domain`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("rows = %d (%v), want the refused create to leave none", rows, err)
	}
}
