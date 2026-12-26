package command_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

func compositeTextKeyWorld(surrogate bool) ir.World {
	const d = "orders.line"
	inputs := []application.CommandInputBinding{
		{Name: "partner", Attribute: d + ".partner"}, {Name: "line", Attribute: d + ".line"}, {Name: "note", Attribute: d + ".note"},
	}
	params := []semantic.Parameter{{Name: "partner", Type: "std.identifier"}, {Name: "line", Type: "std.identifier"}, {Name: "note", Type: "std.identifier"}}
	attributes := []semantic.Attribute{
		{ID: d + ".partner", Symbol: "partner", TypeRef: "std.identifier", Required: true},
		{ID: d + ".line", Symbol: "line", TypeRef: "std.identifier", Required: true},
		{ID: d + ".note", Symbol: "note", TypeRef: "std.identifier", Required: true},
	}
	columns := []persistence.ColumnMapping{
		{Attribute: d + ".partner", Column: "partner", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
		{Attribute: d + ".line", Column: "line", Storage: persistence.StorageInt64, Nullability: persistence.Required},
		{Attribute: d + ".note", Column: "note", Storage: persistence.StorageVarchar, Nullability: persistence.Required},
	}
	primary := []core.CanonicalID{d + ".partner", d + ".line"}
	if surrogate {
		attributes = append(attributes, semantic.Attribute{ID: d + ".row_id", Symbol: "rowId", TypeRef: "std.identifier", Required: true})
		columns = append(columns, persistence.ColumnMapping{Attribute: d + ".row_id", Column: "row_id", Storage: persistence.StorageInt64, Nullability: persistence.Required})
		primary = []core.CanonicalID{d + ".row_id"}
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{ID: "orders", Data: []semantic.Data{{
			ID: d, Attributes: attributes,
			CandidateKeys: []semantic.CandidateKey{{ID: d + ".by_key", Symbol: "by_key", Attributes: []core.CanonicalID{d + ".partner", d + ".line"}}},
		}}}},
		Persistence: []persistence.Mapping{{ID: d, Database: "orders_core", SemanticData: d, Table: "public.pg_ctk_lines", Columns: columns, PrimaryKey: primary}},
	}
	app := application.Application{ID: "orders", SemanticUses: []core.CanonicalID{"orders"}}
	for name, kind := range map[string]semantic.DataEffectKind{"create": semantic.DataEffectCreate, "update": semantic.DataEffectUpdate, "delete": semantic.DataEffectDelete} {
		n := 3
		if name == "delete" {
			n = 2
		}
		capability := core.CanonicalID(d + "." + name)
		pattern := core.CanonicalID("orders.line_" + name)
		app.Patterns = append(app.Patterns, application.Pattern{ID: pattern, Kind: application.PatternCommand, Data: d, Query: pattern, Capability: capability,
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: capability, Inputs: inputs[:n]}}}})
		world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{ID: capability, Inputs: params[:n], Effect: &semantic.DataEffect{Kind: kind, Data: d}})
	}
	world.Applications = []application.Application{app}
	return world
}

type compositeTextKeySemantics struct{ world ir.World }

func (w compositeTextKeySemantics) Semantics() []semantic.Namespace { return w.world.Semantics }

// The expectation is the same for every partner value: exactly the row whose
// complete key was given changes, and every other row keeps its value.
func TestThePostgresExecutorAddressesACompositeKeyHoldingAnyText(t *testing.T) {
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
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), `drop table if exists public.pg_ctk_lines`) })
	exec := func(t *testing.T, statement string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	rows := func(t *testing.T) map[string]string {
		t.Helper()
		found, err := db.QueryContext(ctx, `select partner, line, note from public.pg_ctk_lines`)
		if err != nil {
			t.Fatal(err)
		}
		defer found.Close()
		out := map[string]string{}
		for found.Next() {
			var partner, note string
			var line int
			if err := found.Scan(&partner, &line, &note); err != nil {
				t.Fatal(err)
			}
			out[fmt.Sprintf("%q,%d", partner, line)] = note
		}
		return out
	}
	partners := []string{"Z", "A=B", "得意先", "A/B", "/A", "A/", "A/line=2"}
	for _, surrogate := range []bool{false, true} {
		shape, ddl := "composite-pk", `create table public.pg_ctk_lines (partner varchar(32) not null, line bigint not null, note varchar(32) not null, primary key (partner, line))`
		if surrogate {
			shape, ddl = "single-id-unique", `create table public.pg_ctk_lines (row_id bigint generated always as identity primary key, partner varchar(32) not null, line bigint not null, note varchar(32) not null, unique (partner, line))`
		}
		world := compositeTextKeyWorld(surrogate)
		mappings, err := command.PostgresMappingsFromWorld(world)
		if err != nil {
			t.Fatal(err)
		}
		store, err := saveunit.NewPostgresStore(db, compositeTextKeySemantics{world}, mappings)
		if err != nil {
			t.Fatal(err)
		}
		executor := command.PostgresDataExecutor{World: world, Store: store}
		read := "before"
		for _, partner := range partners {
			for _, operation := range []string{"create", "update", "delete"} {
				if surrogate && operation == "create" {
					continue // the physical id is supplied by the database
				}
				t.Run(fmt.Sprintf("%s/%s/%q", shape, operation, partner), func(t *testing.T) {
					exec(t, `drop table if exists public.pg_ctk_lines`)
					exec(t, ddl)
					exec(t, `insert into public.pg_ctk_lines (partner, line, note) values ('A',1,'a1'),('A',2,'a2'),('B',1,'b1'),($1,2,'other')`, partner)
					want := map[string]string{`"A",1`: "a1", `"A",2`: "a2", `"B",1`: "b1", fmt.Sprintf("%q,2", partner): "other"}
					target := fmt.Sprintf("%q,1", partner)
					if operation != "create" {
						exec(t, `insert into public.pg_ctk_lines (partner, line, note) values ($1,1,'before')`, partner)
					}
					inputs := map[string]string{"partner": partner, "line": "1"}
					if operation != "delete" {
						inputs["note"] = "after"
						want[target] = "after"
					}
					before := rows(t)
					request := command.Request{Application: "orders", Pattern: core.CanonicalID("orders.line_" + operation), Capability: core.CanonicalID("orders.line." + operation), Inputs: inputs}
					if operation == "update" {
						request.ExpectedState = map[string]*string{"note": &read}
					}
					_, err := executor.Execute(ctx, request)
					got := rows(t)
					if err != nil {
						t.Errorf("refused: %v (table unchanged: %t)", err, fmt.Sprint(before) == fmt.Sprint(got))
						return
					}
					if fmt.Sprint(got) != fmt.Sprint(want) {
						t.Errorf("rows=%v, want %v", got, want)
					}
				})
			}
		}
	}
}

// A single text key goes through the same key string, so it has to hold the
// same values.
func TestThePostgresExecutorAddressesASingleKeyHoldingASlash(t *testing.T) {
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
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), `drop table if exists public.pg_ctk_lines`) })
	world := compositeTextKeyWorld(false)
	key := []core.CanonicalID{"orders.line.partner"}
	world.Semantics[0].Data[0].CandidateKeys[0].Attributes = key
	world.Persistence[0].PrimaryKey = key
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, compositeTextKeySemantics{world}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	executor := command.PostgresDataExecutor{World: world, Store: store}
	line, read := "1", "before"
	for _, partner := range []string{"Z", "A/B"} {
		t.Run(partner, func(t *testing.T) {
			for _, statement := range []string{
				`drop table if exists public.pg_ctk_lines`,
				`create table public.pg_ctk_lines (partner varchar(32) primary key, line bigint not null, note varchar(32) not null)`,
				`insert into public.pg_ctk_lines values ('Z',1,'before'),('A/B',1,'before'),('A',1,'before')`,
			} {
				if _, err := db.ExecContext(ctx, statement); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := executor.Execute(ctx, command.Request{Application: "orders", Pattern: "orders.line_update", Capability: "orders.line.update",
				Inputs: map[string]string{"partner": partner, "line": "1", "note": "after"}, ExpectedState: map[string]*string{"line": &line, "note": &read}}); err != nil {
				t.Fatalf("refused: %v", err)
			}
			var target, others int
			if err := db.QueryRowContext(ctx, `select count(*) filter (where partner=$1 and note='after'), count(*) filter (where partner<>$1 and note='before') from public.pg_ctk_lines`, partner).Scan(&target, &others); err != nil {
				t.Fatal(err)
			}
			if target != 1 || others != 2 {
				t.Fatalf("target=%d others=%d, want 1 and 2", target, others)
			}
		})
	}
}
