package saveunit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
)

// An update that leaves every value as it is stored is no change: the version
// stays, no row is written (a trigger counts the writes), and whoever read the
// same version can still save.
func unchangedUpdateKeepsTheVersion(t *testing.T) {
	db := blankPaddedOpen(t, `drop table if exists public.unchanged_su_row, public.unchanged_su_log`, `drop function if exists public.unchanged_su_note()`,
		`create table public.unchanged_su_log (at timestamptz default now())`,
		`create table public.unchanged_su_row (id bigint, c char(7), v varchar(7), n numeric(10,2), d date, at timestamptz, b boolean, j jsonb, rev bigint not null)`,
		`create function public.unchanged_su_note() returns trigger language plpgsql as 'begin insert into public.unchanged_su_log default values; return new; end'`,
		`create trigger note before update on public.unchanged_su_row for each row execute function public.unchanged_su_note()`)
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.unchanged_su_row, public.unchanged_su_log`)
		_, _ = db.Exec(`drop function if exists public.unchanged_su_note()`)
	})
	mapping := blankPaddedMapping("un.row", "public.unchanged_su_row", []string{"id"}, [2]string{"id", "int64"}, [2]string{"c", "varchar"}, [2]string{"v", "varchar"},
		[2]string{"n", "decimal"}, [2]string{"d", "date"}, [2]string{"at", string(persistence.StorageDateTimeTZ)}, [2]string{"b", "boolean"}, [2]string{"j", "json"}, [2]string{"rev", "int64"})
	mapping.Mapping.VersionAttribute = "un.row.rev"
	mapping.Mapping.Columns[8].Nullability = persistence.Required
	world := blankPaddedWorld{}
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{mapping})
	if err != nil {
		t.Fatal(err)
	}
	reset := func(t *testing.T) {
		blankPaddedExec(t, db, `truncate public.unchanged_su_row, public.unchanged_su_log`)
		blankPaddedExec(t, db, `insert into public.unchanged_su_row values (1, 'AB', 'AB', 1.50, '2026-03-31', '9999-12-31T23:59:59Z', true, '{"a": 1}', 3), (2, null, null, null, null, null, null, null, 3)`)
	}
	state := func(t *testing.T, id int) (rev, writes int) {
		if err := db.QueryRow(`select max(rev), (select count(*) from public.unchanged_su_log) from public.unchanged_su_row where id = $1`, id).Scan(&rev, &writes); err != nil {
			t.Fatal(err)
		}
		return rev, writes
	}
	change := func(id, read string, fields map[string]any) saveunit.EntityChange {
		out := saveunit.EntityChange{Data: "un.row", Key: blankPaddedKey("un.row", "id="+id), Kind: saveunit.ChangeKindUpdate, ExpectedVersion: &read, Fields: saveunit.PatchSet{}}
		for name, value := range fields {
			if text, ok := value.(string); ok {
				out.Fields["un.row."+name] = saveunit.FieldChange{Value: &text}
			} else {
				out.Fields["un.row."+name] = saveunit.FieldChange{SetNull: true}
			}
		}
		return out
	}
	all := map[string]any{"c": "AB", "v": "AB", "n": "1.50", "d": "2026-03-31", "at": "9999-12-31T18:59:59-05:00", "b": "true", "j": `{"a": 1}`}
	for _, c := range []struct {
		name   string
		id     string
		fields map[string]any
		wrote  bool
	}{
		{"every value as stored", "1", all, false},
		{"a decimal written with other zeros", "1", map[string]any{"n": "1.5"}, false},
		{"the blanks of a char(n) value", "1", map[string]any{"c": "AB  "}, false},
		{"NULL stays NULL", "2", map[string]any{"c": nil, "n": nil, "at": nil}, false},
		{"one value of two", "1", map[string]any{"v": "AB", "n": "1.51"}, true},
		{"a blank added to a varchar", "1", map[string]any{"v": "AB "}, true},
		{"a value cleared", "1", map[string]any{"v": nil}, true},
		{"NULL becomes empty text", "2", map[string]any{"v": ""}, true},
		{"another instant", "1", map[string]any{"at": "9999-12-31T23:59:58Z"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			reset(t)
			id := int(c.id[0] - '0')
			if _, err := blankPaddedApply(t, store, world, change(c.id, "3", c.fields)); err != nil {
				t.Fatal(err)
			}
			wantRev, wantWrites := 3, 0
			if c.wrote {
				wantRev, wantWrites = 4, 1
			}
			if rev, writes := state(t, id); rev != wantRev || writes != wantWrites {
				t.Errorf("version %d after %d writes, want %d after %d", rev, writes, wantRev, wantWrites)
			}
		})
	}
	t.Run("a stale version is a conflict also without a change", func(t *testing.T) {
		reset(t)
		var conflict *saveunit.ExpectedStateConflict
		if _, err := blankPaddedApply(t, store, world, change("1", "2", all)); !errors.As(err, &conflict) {
			t.Fatalf("err=%v, want a conflict", err)
		}
		stale := change("1", "3", all)
		stale.ExpectedState = map[core.CanonicalID]string{"un.row.v": "other"}
		if _, err := blankPaddedApply(t, store, world, stale); !errors.As(err, &conflict) {
			t.Fatalf("err=%v, want a conflict", err)
		}
	})
	t.Run("a key that names two rows is refused", func(t *testing.T) {
		reset(t)
		blankPaddedExec(t, db, `insert into public.unchanged_su_row (id, v, rev) values (1, 'AB', 9)`)
		var refused *saveunit.SaveError
		if _, err := blankPaddedApply(t, store, world, change("1", "3", all)); !errors.As(err, &refused) || refused.Code != "SAVE_PG_KEY_NOT_UNIQUE" {
			t.Fatalf("err=%v, want SAVE_PG_KEY_NOT_UNIQUE", err)
		}
	})
	t.Run("the row stays as it was read until the unit commits", func(t *testing.T) {
		reset(t)
		ctx := context.Background()
		tx, err := store.UnitOfWork().Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, _, err := store.ApplyChanges(ctx, &saveunit.SaveUnit{World: world, Changes: []saveunit.EntityChange{change("1", "3", all)}}, tx); err != nil {
			t.Fatal(err)
		}
		waiting, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if _, err := db.ExecContext(waiting, `update public.unchanged_su_row set v = 'other' where id = 1`); err == nil {
			t.Fatal("another writer changed the row this unit has compared")
		}
	})
}
