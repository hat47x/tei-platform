package command_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// The declared key is (partner, line), and the table does not enforce it: two
// rows hold the same key. One operation names one row, so it must not change
// both.
func TestAnOperationOnASharedKeyDoesNotChangeTwoRows(t *testing.T) {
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
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.pg_ctk_lines`) })
	run := func(t *testing.T, versioned bool, request command.Request) error {
		t.Helper()
		world := compositeTextKeyWorld(true)
		if versioned {
			const version = core.CanonicalID("orders.line.row_version")
			data := &world.Semantics[0].Data[0]
			data.Attributes = append(data.Attributes, semantic.Attribute{ID: version, Symbol: "rowVersion", TypeRef: "std.identifier", Required: true})
			mapping := &world.Persistence[0]
			mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{Attribute: version, Column: "row_version", Storage: persistence.StorageInt64, Nullability: persistence.Required})
			mapping.VersionAttribute = version
		}
		mappings, err := command.PostgresMappingsFromWorld(world)
		if err != nil {
			t.Fatal(err)
		}
		store, err := saveunit.NewPostgresStore(db, compositeTextKeySemantics{world}, mappings)
		if err != nil {
			t.Fatal(err)
		}
		_, err = command.PostgresDataExecutor{World: world, Store: store}.Execute(ctx, request)
		return err
	}
	text := func(value string) *string { return &value }
	// With two rows stored, each precondition below fits exactly one of them
	// (or none), so a statement can change one row although the key names two.
	preconditions := []struct {
		name      string
		versioned bool
		state     map[string]*string
		version   *string
		fits      bool
	}{
		{name: "none", fits: true},
		{name: "note=before0", state: map[string]*string{"note": text("before0")}, fits: true},
		{name: "version=1", versioned: true, version: text("1"), fits: true},
		{name: "version=1 and note=before0", versioned: true, version: text("1"), state: map[string]*string{"note": text("before0")}, fits: true},
		{name: "note=stale", state: map[string]*string{"note": text("stale")}},
		{name: "version=9", versioned: true, version: text("9")},
		{name: "versioned, no version", versioned: true},
		{name: "versioned, only note=before0", versioned: true, state: map[string]*string{"note": text("before0")}},
		{name: "versioned, only note=stale", versioned: true, state: map[string]*string{"note": text("stale")}},
	}
	for _, operation := range []string{"update", "delete"} {
		for _, precondition := range preconditions {
			for _, copies := range []int{1, 2} {
				t.Run(fmt.Sprintf("%s/%s/%d stored", operation, precondition.name, copies), func(t *testing.T) {
					for _, statement := range []string{
						`drop table if exists public.pg_ctk_lines`,
						`create table public.pg_ctk_lines (row_id bigint generated always as identity primary key, partner varchar(32) not null, line bigint not null, note varchar(32) not null, row_version bigint not null)`,
						`insert into public.pg_ctk_lines (partner, line, note, row_version) values ('B',1,'other',1), ('A',2,'other',1)`,
					} {
						if _, err := db.ExecContext(ctx, statement); err != nil {
							t.Fatal(err)
						}
					}
					for i := 0; i < copies; i++ {
						if _, err := db.ExecContext(ctx, `insert into public.pg_ctk_lines (partner, line, note, row_version) values ('A',1,$1,$2::bigint)`, fmt.Sprintf("before%d", i), i+1); err != nil {
							t.Fatal(err)
						}
					}
					inputs := map[string]string{"partner": "A", "line": "1"}
					if operation == "update" {
						inputs["note"] = "after"
					}
					err := run(t, precondition.versioned, command.Request{Application: "orders", Pattern: core.CanonicalID("orders.line_" + operation), Capability: core.CanonicalID("orders.line." + operation),
						Inputs: inputs, ExpectedState: precondition.state, ExpectedVersion: precondition.version})
					var untouched, other int
					if err := db.QueryRowContext(ctx, `select count(*) filter (where partner='A' and line=1 and note = 'before' || (row_version-1)::text), count(*) filter (where note='other' and row_version=1) from public.pg_ctk_lines`).Scan(&untouched, &other); err != nil {
						t.Fatal(err)
					}
					changed, want := copies-untouched, 0
					if copies == 1 && precondition.fits {
						want = 1
					}
					t.Logf("OBS|shared|%s|%s|stored=%d|want=%d|got=%d|other kept=%d|err=%v", operation, precondition.name, copies, want, changed, other, err)
					if other != 2 {
						t.Errorf("an unrelated row changed")
					}
					if changed != want || (err == nil) != (want == 1) {
						t.Errorf("changed=%d err=%v, want %d changed and refusal=%t", changed, err, want, want == 0)
					}
				})
			}
		}
	}
}
