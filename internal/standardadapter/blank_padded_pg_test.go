package standardadapter_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/standardadapter"
)

const blankPaddedCap = "school.enrollment.save_all_direct"
const (
	blankPaddedID      = "school.enrollment.enrollment_id"
	blankPaddedStudent = "school.enrollment.student_id"
	blankPaddedStatus  = "school.enrollment.status"
)

type blankPaddedCollWorld struct{ ns []semantic.Namespace }

func (w blankPaddedCollWorld) Semantics() []semantic.Namespace { return w.ns }

// blankPaddedColl builds the detail table with the given physical types for the key and
// the status column, and both digest producers over it.
func blankPaddedColl(t *testing.T, keyType, statusType string) (*sql.DB, *standardadapter.CollectionAdapter, *saveunit.PostgresStore) {
	t.Helper()
	dsn := os.Getenv("TEI_ADAPTER_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADAPTER_PG_DSN unset")
	}
	if os.Getenv("TEI_ADAPTER_PG_CONFIRM_ISOLATED") != "tei_adapter_e2e" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, s := range []string{
		`drop table if exists public.bp_sa_enrollments, public.bp_sa_courses, public.bp_sa_log`,
		`drop domain if exists public.bp_sa_code`,
		`create domain public.bp_sa_code as char(7)`,
		`create table public.bp_sa_courses (course_id bigint primary key, course_name text)`,
		`create table public.bp_sa_enrollments (enrollment_id ` + keyType + ` primary key, course_id bigint not null, student_id bigint not null, status ` + statusType + `, note text)`,
		`create table public.bp_sa_log (op text)`,
		`create or replace function public.bp_sa_logf() returns trigger language plpgsql as $$ begin insert into public.bp_sa_log values (TG_OP); return coalesce(new, old); end $$`,
		`create trigger bp_sa_t before insert or update or delete on public.bp_sa_enrollments for each row execute function public.bp_sa_logf()`,
		`insert into public.bp_sa_courses values (1,'Algebra')`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	world := collectionWorld()
	world.Persistence[0].Table = "bp_sa_courses"
	world.Persistence[1].Table = "bp_sa_enrollments"
	world.Persistence[1].Columns[0].Storage = persistence.StorageVarchar
	adapter, err := standardadapter.NewCollection(world, db, standardadapter.PostgresDialect(), "school_core")
	if err != nil {
		t.Fatal(err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Updated: "saved", Conflict: "conflict"}
	store, err := saveunit.NewPostgresStore(db, blankPaddedCollWorld{world.Semantics}, []saveunit.PostgresStoreMapping{
		{Mapping: world.Persistence[0], Key: []saveunit.KeyPart{{Label: "course_id", Attribute: "school.course.course_id"}}},
		{Mapping: world.Persistence[1], Key: []saveunit.KeyPart{{Label: "enrollment_id", Attribute: blankPaddedID}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, adapter, store
}

func blankPaddedSeed(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`delete from public.bp_sa_log`); err != nil {
		t.Fatal(err)
	}
}

func blankPaddedRow(id string, student int64, status any) map[string]any {
	return map[string]any{blankPaddedID: id, blankPaddedStudent: student, blankPaddedStatus: status}
}

func blankPaddedSave(t *testing.T, a *standardadapter.CollectionAdapter, digest string, rows ...map[string]any) (string, error) {
	t.Helper()
	result, err := a.Invoke(context.Background(), blankPaddedCap, detailInput(digest, rows))
	return string(result.Outcome), err
}

func blankPaddedDigest(t *testing.T, a *standardadapter.CollectionAdapter) string {
	t.Helper()
	d, err := a.StoredDigest(context.Background(), blankPaddedCap, int64(1))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func blankPaddedStoreDigest(t *testing.T, s *saveunit.PostgresStore) string {
	t.Helper()
	d, err := s.ReadDetailDigest(context.Background(), saveunit.DetailSetRef{
		Relation: "school.course.enrollments", Target: "school.enrollment", Parent: "school.course", ParentKey: saveunit.EncodeKey(saveunit.KeyValue{Attribute: "school.course.course_id", Value: "1"})})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func blankPaddedText(t *testing.T, db *sql.DB, q string) string {
	t.Helper()
	var s string
	if err := db.QueryRow(q).Scan(&s); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return s
}

const blankPaddedLog = `select coalesce(string_agg(op, ',' order by op), '') from public.bp_sa_log`
const blankPaddedState = `select coalesce(string_agg(concat_ws('|', '['||enrollment_id::text||']', student_id, '['||status::text||']', note, ctid, xmin), ';' order by enrollment_id), '') from public.bp_sa_enrollments`

func blankPaddedCharKeyDetailSet(t *testing.T) {
	for _, kind := range []struct{ name, key string }{{"char", "char(7)"}, {"domain", "public.bp_sa_code"}} {
		for _, id := range []struct{ name, key string }{{"AB", "AB"}, {"blank", ""}} {
			t.Run(kind.name+"_"+id.name+"_changed_value_updates_in_place", func(t *testing.T) {
				db, a, _ := blankPaddedColl(t, kind.key, "text")
				blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('`+id.key+`',1,500,'old','kept')`)
				outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow(id.key, 500, "new"))
				if err != nil || outcome != "saved" {
					t.Fatalf("outcome=%q err=%v", outcome, err)
				}
				if got := blankPaddedText(t, db, blankPaddedLog); got != "UPDATE" {
					t.Errorf("writes = %q, want UPDATE", got)
				}
				if got := blankPaddedText(t, db, `select status || '/' || coalesce(note,'NULL') from public.bp_sa_enrollments`); got != "new/kept" {
					t.Errorf("status/note = %q", got)
				}
			})
			t.Run(kind.name+"_"+id.name+"_unchanged_writes_nothing", func(t *testing.T) {
				db, a, _ := blankPaddedColl(t, kind.key, "text")
				blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('`+id.key+`',1,500,'old','kept')`)
				before := blankPaddedText(t, db, blankPaddedState)
				outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow(id.key, 500, "old"))
				if err != nil || outcome != "saved" {
					t.Fatalf("outcome=%q err=%v", outcome, err)
				}
				if got := blankPaddedText(t, db, blankPaddedLog); got != "" {
					t.Errorf("writes = %q, want none", got)
				}
				if after := blankPaddedText(t, db, blankPaddedState); after != before {
					t.Errorf("row changed: %s -> %s", before, after)
				}
			})
		}
	}
	// The caller may send the blanks PostgreSQL ignores in a char(n) column.
	for _, key := range []struct{ name, typ string }{{"char", "char(7)"}, {"domain", "public.bp_sa_code"}} {
		for _, sent := range []struct{ name, id string }{{"full_width", "AB     "}, {"one_blank", "AB "}} {
			for _, want := range []struct{ name, status, writes string }{{"changed", "new", "UPDATE"}, {"unchanged", "old", ""}} {
				t.Run("padded_input_"+key.name+"_"+sent.name+"_"+want.name, func(t *testing.T) {
					db, a, _ := blankPaddedColl(t, key.typ, "text")
					blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('AB',1,500,'old','kept')`)
					outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow(sent.id, 500, want.status))
					if err != nil || outcome != "saved" {
						t.Fatalf("outcome=%q err=%v", outcome, err)
					}
					if got := blankPaddedText(t, db, blankPaddedLog); got != want.writes {
						t.Errorf("writes = %q, want %q", got, want.writes)
					}
					if got := blankPaddedText(t, db, `select status || '/' || coalesce(note,'NULL') from public.bp_sa_enrollments`); got != want.status+"/kept" {
						t.Errorf("status/note = %q", got)
					}
				})
			}
		}
	}
	t.Run("padded_input_char_nonkey_unchanged_writes_nothing", func(t *testing.T) {
		db, a, _ := blankPaddedColl(t, "varchar(7)", "char(7)")
		blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('k1',1,500,'on','kept'),('k2',1,501,'','kept')`)
		outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow("k1", 500, "on     "), blankPaddedRow("k2", 501, "       "))
		if err != nil || outcome != "saved" {
			t.Fatalf("outcome=%q err=%v", outcome, err)
		}
		if got := blankPaddedText(t, db, blankPaddedLog); got != "" {
			t.Errorf("writes = %q, want none", got)
		}
	})
	for _, stored := range []struct{ name, insert string }{
		{"stored", `insert into public.bp_sa_enrollments values ('AB',1,500,'old','kept')`},
		{"new", `insert into public.bp_sa_enrollments values ('CD',1,500,'old','kept')`},
	} {
		t.Run("padded_and_plain_"+stored.name+"_key_is_a_duplicate", func(t *testing.T) {
			db, a, _ := blankPaddedColl(t, "char(7)", "text")
			blankPaddedSeed(t, db, stored.insert)
			before := blankPaddedText(t, db, blankPaddedState)
			_, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow("AB", 500, "new"), blankPaddedRow("AB     ", 501, "other"))
			var refused *standardadapter.CollectionInputError
			if !errors.As(err, &refused) || refused.Code != "COLLECTION_INPUT_KEY_DUPLICATE" {
				t.Errorf("err = %v, want COLLECTION_INPUT_KEY_DUPLICATE", err)
			}
			if after := blankPaddedText(t, db, blankPaddedState); after != before {
				t.Errorf("rows changed: %s -> %s", before, after)
			}
		})
	}
	for _, other := range []struct{ name, typ, id string }{{"varchar_blank", "varchar(7)", "AB "}, {"char_tab", "char(7)", "AB\t"}} {
		t.Run("control_"+other.name+"_is_another_key", func(t *testing.T) {
			db, a, _ := blankPaddedColl(t, other.typ, "text")
			blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('AB',1,500,'old','kept')`)
			outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow(other.id, 500, "old"))
			if err != nil || outcome != "saved" {
				t.Fatalf("outcome=%q err=%v", outcome, err)
			}
			if got := blankPaddedText(t, db, blankPaddedLog); got != "DELETE,INSERT" {
				t.Errorf("writes = %q, want DELETE,INSERT", got)
			}
		})
	}
	// a char(7) non-key column sent back trimmed is an unchanged value
	t.Run("char_nonkey_unchanged_writes_nothing", func(t *testing.T) {
		db, a, _ := blankPaddedColl(t, "varchar(7)", "char(7)")
		blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('k1',1,500,'on','kept'),('k2',1,501,'','kept')`)
		outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow("k1", 500, "on"), blankPaddedRow("k2", 501, ""))
		if err != nil || outcome != "saved" {
			t.Fatalf("outcome=%q err=%v", outcome, err)
		}
		if got := blankPaddedText(t, db, blankPaddedLog); got != "" {
			t.Errorf("writes = %q, want none", got)
		}
	})
	t.Run("control_char_key_add_and_remove", func(t *testing.T) {
		db, a, _ := blankPaddedColl(t, "char(7)", "text")
		blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('AB',1,500,'old','kept')`)
		outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow("CD", 501, "new"))
		if err != nil || outcome != "saved" {
			t.Fatalf("outcome=%q err=%v", outcome, err)
		}
		if got := blankPaddedText(t, db, blankPaddedLog); got != "DELETE,INSERT" {
			t.Errorf("writes = %q", got)
		}
	})
	t.Run("control_varchar_key_trailing_space_distinct", func(t *testing.T) {
		db, a, _ := blankPaddedColl(t, "varchar(7)", "text")
		blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('AB',1,500,'old','first'),('AB ',1,501,'old','second')`)
		outcome, err := blankPaddedSave(t, a, blankPaddedDigest(t, a), blankPaddedRow("AB", 500, "old"), blankPaddedRow("AB ", 501, "new"))
		if err != nil || outcome != "saved" {
			t.Fatalf("outcome=%q err=%v", outcome, err)
		}
		if got := blankPaddedText(t, db, blankPaddedLog); got != "UPDATE" {
			t.Errorf("writes = %q, want one UPDATE", got)
		}
		if got := blankPaddedText(t, db, `select string_agg(enrollment_id||'='||status, ';' order by note) from public.bp_sa_enrollments`); got != "AB=old;AB =new" {
			t.Errorf("rows = %q", got)
		}
	})
}

func blankPaddedDigests(t *testing.T) {
	for _, kind := range []struct{ name, typ string }{{"char", "char(7)"}, {"domain", "public.bp_sa_code"}, {"varchar", "varchar(7)"}} {
		t.Run("control_"+kind.name, func(t *testing.T) {
			db, a, s := blankPaddedColl(t, kind.typ, kind.typ)
			blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('AB',1,500,'on','n'),('CD',1,501,'','n'),('EF',1,502,null,'n')`)
			coll, store := blankPaddedDigest(t, a), blankPaddedStoreDigest(t, s)
			if coll != store {
				t.Errorf("producers disagree: collection %s, store %s", coll, store)
			}
			if again := blankPaddedDigest(t, a); again != coll {
				t.Errorf("collection digest unstable")
			}
			if again := blankPaddedStoreDigest(t, s); again != store {
				t.Errorf("store digest unstable")
			}
			for _, change := range []string{
				`update public.bp_sa_enrollments set status='off' where enrollment_id='AB'`,
				`update public.bp_sa_enrollments set status=null where enrollment_id='CD'`,
				`update public.bp_sa_enrollments set status='' where enrollment_id='EF'`,
				`update public.bp_sa_enrollments set status=' on' where enrollment_id='AB'`,
			} {
				oc, os_ := blankPaddedDigest(t, a), blankPaddedStoreDigest(t, s)
				blankPaddedSeed(t, db, change)
				if blankPaddedDigest(t, a) == oc {
					t.Errorf("collection digest unchanged after %s", change)
				}
				if blankPaddedStoreDigest(t, s) == os_ {
					t.Errorf("store digest unchanged after %s", change)
				}
				outcome, err := blankPaddedSave(t, a, oc)
				if err != nil || outcome != "conflict" {
					t.Errorf("stale digest after %s: outcome=%q err=%v", change, outcome, err)
				}
			}
		})
	}
	// the digest read, presented unchanged, is accepted (with each producer's value)
	for _, producer := range []string{"collection", "store"} {
		t.Run("control_accepted_"+producer, func(t *testing.T) {
			db, a, s := blankPaddedColl(t, "varchar(7)", "char(7)")
			blankPaddedSeed(t, db, `insert into public.bp_sa_enrollments values ('AB',1,500,'on','n')`)
			var digest string
			if producer == "collection" {
				digest = blankPaddedDigest(t, a)
			} else {
				digest = blankPaddedStoreDigest(t, s)
			}
			outcome, err := blankPaddedSave(t, a, digest, blankPaddedRow("AB", 500, "off"))
			if err != nil || outcome != "saved" {
				t.Fatalf("outcome=%q err=%v", outcome, err)
			}
			if got := blankPaddedText(t, db, `select status::text from public.bp_sa_enrollments`); strings.TrimRight(got, " ") != "off" {
				t.Fatalf("status=%q", got)
			}
		})
	}
}

// TestABlankPaddedDetailKeyFindsItsStoredRow covers #9324: a char(n) result column loses its
// padding when it is read, and varchar and text keep their trailing blanks.
func TestABlankPaddedDetailKeyFindsItsStoredRow(t *testing.T) {
	t.Run("CharKeyDetailSet", blankPaddedCharKeyDetailSet)
	t.Run("Digests", blankPaddedDigests)
}
