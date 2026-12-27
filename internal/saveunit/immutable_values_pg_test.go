package saveunit_test

import (
	"errors"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// An immutable column refuses another value, not another spelling of the stored
// one, and refuses being cleared.
func immutableColumnIsComparedByValue(t *testing.T) {
	text := func(value string) saveunit.FieldChange { return saveunit.FieldChange{Value: &value} }
	const day, moment, number, label, count, flag = "imm.row.day", "imm.row.moment", "imm.row.number", "imm.row.label", "imm.row.count", "imm.row.flag"
	db := blankPaddedOpen(t, `drop table if exists public.imm_su_row`,
		`create table public.imm_su_row (id bigint primary key, day date, moment timestamptz, number numeric, label text, count bigint, flag boolean)`,
		`insert into public.imm_su_row values (1, '2026-12-01', '2026-12-01T00:00:00Z', 1.50, 'kept', 7, true), (2, null, null, null, null, null, null)`)
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.imm_su_row`) })
	attributes := []semantic.Attribute{{ID: "imm.row.id"}}
	for _, id := range []core.CanonicalID{day, moment, number, label, count, flag} {
		attributes = append(attributes, semantic.Attribute{ID: id, Immutable: true})
	}
	world := blankPaddedWorld{ns: []semantic.Namespace{{ID: "imm", Data: []semantic.Data{{ID: "imm.row", Attributes: attributes}}}}}
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{blankPaddedMapping("imm.row", "public.imm_su_row", []string{"id"},
		[2]string{"id", string(persistence.StorageInt64)}, [2]string{"day", string(persistence.StorageDate)}, [2]string{"moment", string(persistence.StorageDateTimeTZ)},
		[2]string{"number", string(persistence.StorageDecimal)}, [2]string{"label", string(persistence.StorageVarchar)},
		[2]string{"count", string(persistence.StorageInt64)}, [2]string{"flag", string(persistence.StorageBoolean)})})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, key, field string
		sent             saveunit.FieldChange
		refused          bool
	}{
		{"same day", "id=1", day, text("2026-12-01"), false},
		{"another day", "id=1", day, text("2026-12-02"), true},
		{"same moment", "id=1", moment, text("2026-12-01T00:00:00Z"), false},
		{"same moment, another offset", "id=1", moment, text("2026-12-01T09:00:00+09:00"), false},
		{"a microsecond later", "id=1", moment, text("2026-12-01T00:00:00.000001Z"), true},
		{"same number, another scale", "id=1", number, text("1.5"), false},
		{"another number", "id=1", number, text("1.51"), true},
		{"not a number", "id=1", number, text("x"), true},
		{"same count, another spelling", "id=1", count, text("007"), false},
		{"another count", "id=1", count, text("8"), true},
		{"same truth, another spelling", "id=1", flag, text("1"), false},
		{"another truth", "id=1", flag, text("false"), true},
		{"same text", "id=1", label, text("kept"), false},
		{"another case", "id=1", label, text("Kept"), true},
		{"empty text", "id=1", label, text(""), true},
		{"cleared", "id=1", label, saveunit.FieldChange{SetNull: true}, true},
		{"cleared day", "id=1", day, saveunit.FieldChange{SetNull: true}, true},
		{"left as is", "id=1", label, saveunit.FieldChange{}, false},
		{"a stored NULL is set", "id=2", day, text("2026-12-01"), false},
		{"a stored NULL stays NULL", "id=2", label, saveunit.FieldChange{SetNull: true}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := store.CheckImmutableChange(saveunit.EntityChange{Data: "imm.row", Kind: saveunit.ChangeKindUpdate, Key: blankPaddedKey("imm.row", c.key), Fields: saveunit.PatchSet{c.field: c.sent}})
			var changed *saveunit.UnchangedField
			if errors.As(err, &changed) != c.refused || !c.refused && err != nil {
				t.Errorf("err=%v, want refused=%v", err, c.refused)
			}
		})
	}
	// The check reads before the write, so only the stated NULL keeps a value
	// another writer sets in between.
	t.Run("set by another writer after the check", func(t *testing.T) {
		change := saveunit.EntityChange{Data: "imm.row", Kind: saveunit.ChangeKindUpdate, Key: blankPaddedKey("imm.row", "id=2"),
			Fields: saveunit.PatchSet{label: text("mine")}, ExpectedNullState: map[core.CanonicalID]bool{label: true}}
		if err := store.CheckImmutableChange(change); err != nil {
			t.Fatal(err)
		}
		blankPaddedExec(t, db, `update public.imm_su_row set label = 'theirs' where id = 2`)
		_, err := blankPaddedApply(t, store, world, change)
		var conflict *saveunit.ExpectedStateConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("err=%v, want ExpectedStateConflict", err)
		}
		blankPaddedWant(t, "stored label", blankPaddedRead(t, store, "imm.row", "id=2")[label], "theirs")
	})
	// Data with a version needs no stated NULL: the version read is the condition.
	t.Run("set by another writer after the check, with a version", func(t *testing.T) {
		blankPaddedExec(t, db, `drop table if exists public.imm_su_versioned`)
		blankPaddedExec(t, db, `create table public.imm_su_versioned (id bigint primary key, label text, rev bigint not null)`)
		t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.imm_su_versioned`) })
		blankPaddedExec(t, db, `insert into public.imm_su_versioned values (2, null, 3)`)
		mapping := blankPaddedMapping("imm.row", "public.imm_su_versioned", []string{"id"}, [2]string{"id", string(persistence.StorageInt64)},
			[2]string{"label", string(persistence.StorageVarchar)}, [2]string{"rev", string(persistence.StorageInt64)})
		mapping.Mapping.VersionAttribute = "imm.row.rev"
		mapping.Mapping.Columns[2].Nullability = persistence.Required
		store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{mapping})
		if err != nil {
			t.Fatal(err)
		}
		read := "3"
		change := saveunit.EntityChange{Data: "imm.row", Kind: saveunit.ChangeKindUpdate, Key: blankPaddedKey("imm.row", "id=2"),
			Fields: saveunit.PatchSet{label: text("mine")}, ExpectedVersion: &read}
		if err := store.CheckImmutableChange(change); err != nil {
			t.Fatal(err)
		}
		blankPaddedExec(t, db, `update public.imm_su_versioned set label = 'theirs', rev = 4 where id = 2`)
		_, err = blankPaddedApply(t, store, world, change)
		var conflict *saveunit.ExpectedStateConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("err=%v, want ExpectedStateConflict", err)
		}
		blankPaddedWant(t, "stored label", blankPaddedRead(t, store, "imm.row", "id=2")[label], "theirs")
	})
}

// The stored moment is compared as an instant whatever zone the Host runs in,
// also where RFC3339 cannot write it in that zone.
func immutableMomentKeepsItsInstant(t *testing.T) {
	host := time.Local
	t.Cleanup(func() { time.Local = host })
	for _, name := range []string{"UTC", "Asia/Tokyo", "America/New_York"} {
		zone, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		time.Local = zone
		t.Run(name, immutableMomentEdges)
	}
}

func immutableMomentEdges(t *testing.T) {
	text := func(value string) saveunit.FieldChange { return saveunit.FieldChange{Value: &value} }
	const at = core.CanonicalID("edge.row.at")
	db := blankPaddedOpen(t, `drop table if exists public.edge_su_row`,
		`create table public.edge_su_row (id bigint primary key, at timestamptz)`,
		`insert into public.edge_su_row values (1, '9999-12-31T23:59:59Z'), (2, '0001-01-01T00:00:00Z'), (3, '1880-06-01T00:00:00Z'), (4, null), (5, '2026-12-01T00:00:00Z')`)
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.edge_su_row`) })
	world := blankPaddedWorld{ns: []semantic.Namespace{{ID: "edge", Data: []semantic.Data{{ID: "edge.row", Attributes: []semantic.Attribute{{ID: "edge.row.id"}, {ID: at, Immutable: true}}}}}}}
	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{blankPaddedMapping("edge.row", "public.edge_su_row", []string{"id"},
		[2]string{"id", string(persistence.StorageInt64)}, [2]string{"at", string(persistence.StorageDateTimeTZ)})})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, key string
		sent      saveunit.FieldChange
		refused   bool
	}{
		{"end of 9999: same", "id=1", text("9999-12-31T23:59:59Z"), false},
		{"end of 9999: same, another offset", "id=1", text("9999-12-31T18:59:59-05:00"), false},
		{"end of 9999: a second earlier", "id=1", text("9999-12-31T23:59:58Z"), true},
		{"end of 9999: a year earlier", "id=1", text("9998-12-31T23:59:59Z"), true},
		{"end of 9999: the next second", "id=1", text("10000-01-01T00:00:00Z"), true},
		{"end of 9999: cleared", "id=1", saveunit.FieldChange{SetNull: true}, true},
		{"start of 0001: same", "id=2", text("0001-01-01T00:00:00Z"), false},
		{"start of 0001: 59 seconds later", "id=2", text("0001-01-01T00:00:59Z"), true},
		{"start of 0001: 58 seconds later", "id=2", text("0001-01-01T00:00:58Z"), true},
		{"1880: same", "id=3", text("1880-06-01T00:00:00Z"), false},
		{"1880: 59 seconds later", "id=3", text("1880-06-01T00:00:59Z"), true},
		{"1880: cleared", "id=3", saveunit.FieldChange{SetNull: true}, true},
		{"NULL: set to the end of 9999", "id=4", text("9999-12-31T23:59:59Z"), false},
		{"NULL: stays NULL", "id=4", saveunit.FieldChange{SetNull: true}, false},
		{"today: same", "id=5", text("2026-12-01T09:00:00+09:00"), false},
		{"today: another", "id=5", text("2026-12-01T09:00:01+09:00"), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := store.CheckImmutableChange(saveunit.EntityChange{Data: "edge.row", Kind: saveunit.ChangeKindUpdate, Key: blankPaddedKey("edge.row", c.key), Fields: saveunit.PatchSet{string(at): c.sent}})
			var changed *saveunit.UnchangedField
			if errors.As(err, &changed) != c.refused || !c.refused && err != nil {
				t.Errorf("err=%v, want refused=%v", err, c.refused)
			}
		})
	}
}
