package command_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/saveunit"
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
	world := compositeTextKeyWorld(true)
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, compositeTextKeySemantics{world}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	executor := command.PostgresDataExecutor{World: world, Store: store}
	for _, operation := range []string{"update", "delete"} {
		for _, copies := range []int{1, 2} {
			t.Run(fmt.Sprintf("%s/%d stored", operation, copies), func(t *testing.T) {
				for _, statement := range []string{
					`drop table if exists public.pg_ctk_lines`,
					`create table public.pg_ctk_lines (row_id bigint generated always as identity primary key, partner varchar(32) not null, line bigint not null, note varchar(32) not null)`,
					`insert into public.pg_ctk_lines (partner, line, note) values ('B',1,'other')`,
				} {
					if _, err := db.ExecContext(ctx, statement); err != nil {
						t.Fatal(err)
					}
				}
				for i := 0; i < copies; i++ {
					if _, err := db.ExecContext(ctx, `insert into public.pg_ctk_lines (partner, line, note) values ('A',1,$1)`, fmt.Sprintf("before%d", i)); err != nil {
						t.Fatal(err)
					}
				}
				inputs := map[string]string{"partner": "A", "line": "1"}
				if operation == "update" {
					inputs["note"] = "after"
				}
				_, err := executor.Execute(ctx, command.Request{Application: "orders", Pattern: core.CanonicalID("orders.line_" + operation), Capability: core.CanonicalID("orders.line." + operation), Inputs: inputs})
				var untouched, other int
				if err := db.QueryRowContext(ctx, `select count(*) filter (where partner='A' and note like 'before%'), count(*) filter (where partner='B' and note='other') from public.pg_ctk_lines`).Scan(&untouched, &other); err != nil {
					t.Fatal(err)
				}
				changed := copies - untouched
				t.Logf("OBS|shared|%s|stored=%d|changed=%d|other kept=%t|err=%v", operation, copies, changed, other == 1, err)
				if other != 1 {
					t.Errorf("an unrelated row changed")
				}
				if copies == 1 && (changed != 1 || err != nil) {
					t.Errorf("changed=%d err=%v, want 1 and no error", changed, err)
				}
				if copies == 2 && changed > 1 {
					t.Errorf("one %s changed %d rows (err=%v), want at most one", operation, changed, err)
				}
			})
		}
	}
}
