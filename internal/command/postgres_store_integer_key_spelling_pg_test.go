package command_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// "1", "01" and "+1" are one int64 value and so one stored row. The expected
// results are written by hand: one row has one key, and one save must not write
// that row twice.
func TestSpellingsOfOneIntegerKeyNameOneRow(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_ctk_lines without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.pg_ctk_lines`); _ = db.Close() })
	world := compositeTextKeyWorld(false)
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, compositeTextKeySemantics{world}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	key := func(t *testing.T, partner, line string) string {
		t.Helper()
		got, err := command.PostgresEffectKey(world, command.Request{Application: "orders", Pattern: "orders.line_delete", Capability: "orders.line.delete",
			Inputs: map[string]string{"partner": partner, "line": line}}, &semantic.DataEffect{Kind: semantic.DataEffectDelete, Data: "orders.line"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	resource := func(t *testing.T, partner, line string) string {
		t.Helper()
		got, ok := saveunit.KeyResource(key(t, partner, line))
		if !ok {
			t.Fatal("no resource")
		}
		return got
	}
	for _, trial := range []struct{ partner, line, want string }{
		{"A", "1", "partner=A/line=1"}, {"A", "01", "partner=A/line=1"}, {"A", "+1", "partner=A/line=1"},
		{"A", "-1", "partner=A/line=-1"}, {"A", "10", "partner=A/line=10"},
		{"01", "1", "partner=01/line=1"}, {"1", "1", "partner=1/line=1"},
	} {
		if got := resource(t, trial.partner, trial.line); got != trial.want {
			t.Errorf("resource of (%q,%q) = %q, want %q", trial.partner, trial.line, got, trial.want)
		}
	}
	type step struct {
		kind       saveunit.ChangeKind
		line, note string
	}
	for _, trial := range []struct {
		name  string
		steps []step
		want  string // line 1 then line 2
		ok    bool
	}{
		{"update 1, update 01", []step{{saveunit.ChangeKindUpdate, "1", "first"}, {saveunit.ChangeKindUpdate, "01", "second"}}, "1:before 2:before", false},
		{"update 1, delete 01", []step{{saveunit.ChangeKindUpdate, "1", "first"}, {saveunit.ChangeKindDelete, "01", ""}}, "1:before 2:before", false},
		{"update 1, update 1", []step{{saveunit.ChangeKindUpdate, "1", "first"}, {saveunit.ChangeKindUpdate, "1", "second"}}, "1:before 2:before", false},
		{"update 1, update 2", []step{{saveunit.ChangeKindUpdate, "1", "first"}, {saveunit.ChangeKindUpdate, "2", "second"}}, "1:first 2:second", true},
		{"update 01", []step{{saveunit.ChangeKindUpdate, "01", "first"}}, "1:first 2:before", true},
	} {
		t.Run(trial.name, func(t *testing.T) {
			for _, statement := range []string{
				`drop table if exists public.pg_ctk_lines`,
				`create table public.pg_ctk_lines (partner varchar(32) not null, line bigint not null, note varchar(32) not null, primary key (partner, line))`,
				`insert into public.pg_ctk_lines values ('A',1,'before'), ('A',2,'before')`,
			} {
				if _, err := db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			unit := &saveunit.SaveUnit{Application: "orders", Pattern: "orders.line_update", World: command.WorldSemantics{World: world}}
			for _, s := range trial.steps {
				change := saveunit.EntityChange{Data: core.CanonicalID("orders.line"), Kind: s.kind, Key: key(t, "A", s.line)}
				if s.kind == saveunit.ChangeKindUpdate {
					note := s.note
					change.Fields = saveunit.PatchSet{"orders.line.note": {Value: &note}}
				}
				unit.Changes = append(unit.Changes, change)
			}
			_, err := saveunit.NewSaver(saveunit.WithStore(store), saveunit.WithUnitOfWork(store.UnitOfWork()), saveunit.WithWorld(command.WorldSemantics{World: world})).Save(context.Background(), unit)
			var got string
			if scan := db.QueryRow(`select coalesce(string_agg(line || ':' || note, ' ' order by line), '') from public.pg_ctk_lines`).Scan(&got); scan != nil {
				t.Fatal(scan)
			}
			t.Logf("OBS|%s|rows=%s|err=%v", trial.name, got, err)
			if got != trial.want || (err == nil) != trial.ok {
				t.Errorf("rows=%q err=%v, want %q and success=%t", got, err, trial.want, trial.ok)
			}
		})
	}
	otherKeySpellings(t, dsn)
}

// The same holds for every other type whose column reads several spellings as
// one value. A spelling without a canonical text is refused before any write.
func otherKeySpellings(t *testing.T, dsn string) {
	for _, trial := range []struct {
		storage                     persistence.StorageType
		column, one, again, another string
		want                        string // the resource of one and again
		refused                     []string
	}{
		{persistence.StorageDecimal, "numeric(10,2)", "1.0", "+01.00", "1.01", "partner=A/line=1", []string{"1e0", "1_0", "NaN", ""}},
		{persistence.StorageDate, "date", "2026-12-01", "2026-12-01", "2026-12-02", "partner=A/line=2026-12-01", []string{"20261201", "2026-12-01T00:00:00Z", "Dec 1 2026"}},
		{persistence.StorageDateTimeTZ, "timestamptz", "2026-12-01T00:00:00Z", "2026-12-01T09:00:00+09:00", "2026-12-01T00:00:00.000001Z", "partner=A/line=2026-12-01T00:00:00.000000Z", []string{"2026-12-01 00:00:00"}},
		{persistence.StorageBoolean, "boolean", "true", "t", "false", "partner=A/line=true", []string{"yes", "on"}},
	} {
		t.Run(string(trial.storage), func(t *testing.T) {
			// A connection keeps the statements it prepared for the last column type.
			db, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			world := compositeTextKeyWorld(false)
			world.Persistence[0].Columns[1].Storage = trial.storage
			mappings, err := command.PostgresMappingsFromWorld(world)
			if err != nil {
				t.Fatal(err)
			}
			store, err := saveunit.NewPostgresStore(db, compositeTextKeySemantics{world}, mappings)
			if err != nil {
				t.Fatal(err)
			}
			key := func(line string) (string, error) {
				return command.PostgresEffectKey(world, command.Request{Application: "orders", Pattern: "orders.line_delete", Capability: "orders.line.delete",
					Inputs: map[string]string{"partner": "A", "line": line}}, &semantic.DataEffect{Kind: semantic.DataEffectDelete, Data: "orders.line"})
			}
			for _, line := range []string{trial.one, trial.again} {
				encoded, err := key(line)
				if err != nil {
					t.Fatal(err)
				}
				if got, _ := saveunit.KeyResource(encoded); got != trial.want {
					t.Errorf("resource of %q = %q, want %q", line, got, trial.want)
				}
			}
			for _, line := range trial.refused {
				if got, err := key(line); err == nil {
					t.Errorf("%q named %q, want a refusal", line, got)
				}
			}
			for _, statement := range []string{
				`drop table if exists public.pg_ctk_lines`,
				`create table public.pg_ctk_lines (partner varchar(32) not null, line ` + trial.column + ` not null, note varchar(32) not null, primary key (partner, line))`,
				`insert into public.pg_ctk_lines values ('A','` + trial.one + `','before'), ('A','` + trial.another + `','before')`,
			} {
				if _, err := db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			save := func(lines ...string) string {
				unit := &saveunit.SaveUnit{Application: "orders", Pattern: "orders.line_update", World: command.WorldSemantics{World: world}}
				for _, line := range lines {
					encoded, err := key(line)
					if err != nil {
						t.Fatal(err)
					}
					unit.Changes = append(unit.Changes, saveunit.EntityChange{Data: "orders.line", Kind: saveunit.ChangeKindUpdate, Key: encoded,
						Fields: saveunit.PatchSet{"orders.line.note": {Value: &line}}})
				}
				_, err := saveunit.NewSaver(saveunit.WithStore(store), saveunit.WithUnitOfWork(store.UnitOfWork()), saveunit.WithWorld(command.WorldSemantics{World: world})).Save(context.Background(), unit)
				var got string
				if scan := db.QueryRow(`select string_agg(note, ' ' order by line = '` + trial.another + `') from public.pg_ctk_lines`).Scan(&got); scan != nil {
					t.Fatal(scan)
				}
				if err != nil {
					var refused *saveunit.SaveError
					if errors.As(err, &refused) {
						return refused.Code + " " + got
					}
					return err.Error() + " " + got
				}
				return got
			}
			if got, want := save(trial.one, trial.again), "SAVE_DUPLICATE_KEY before before"; got != want {
				t.Errorf("one row twice: %q, want %q", got, want)
			}
			if got, want := save(trial.again), trial.again+" before"; got != want {
				t.Errorf("the other spelling: %q, want %q", got, want)
			}
			if got, want := save(trial.one, trial.another), trial.one+" "+trial.another; got != want {
				t.Errorf("two rows: %q, want %q", got, want)
			}
		})
	}
}
