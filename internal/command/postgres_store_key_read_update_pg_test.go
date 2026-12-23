package command_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

const keyData = "orders.item"

var keyReadContract = database.QueryContract{
	Name:              "by_key",
	Inputs:            []database.QueryInput{{Name: "partner", Type: "std.identifier"}, {Name: "code", Type: "std.identifier"}, {Name: "line", Type: "std.identifier"}},
	Result:            keyData,
	ResultCardinality: database.QueryResultMany,
}

// The key is (partner, code, line): two texts and one integer. rid is the
// physical row number; the declarations do not mention it.
func threePartKeyWorld(order ...string) ir.World {
	id := func(name string) core.CanonicalID { return core.CanonicalID(keyData + "." + name) }
	key := []core.CanonicalID{}
	for _, name := range order {
		key = append(key, id(name))
	}
	attributes, columns, params, inputs := []semantic.Attribute{}, []persistence.ColumnMapping{}, []semantic.Parameter{}, []application.CommandInputBinding{}
	for _, name := range []string{"partner", "code", "line", "note"} {
		storage := persistence.StorageVarchar
		if name == "line" {
			storage = persistence.StorageInt64
		}
		attributes = append(attributes, semantic.Attribute{ID: id(name), Symbol: name, TypeRef: "std.identifier", Required: true})
		columns = append(columns, persistence.ColumnMapping{Attribute: id(name), Column: name, Storage: storage, Nullability: persistence.Required})
		params = append(params, semantic.Parameter{Name: core.LocalName(name), Type: "std.identifier"})
		inputs = append(inputs, application.CommandInputBinding{Name: name, Attribute: id(name)})
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{ID: "orders", Data: []semantic.Data{{ID: keyData, Attributes: attributes,
			CandidateKeys: []semantic.CandidateKey{{ID: keyData + ".by_key", Symbol: "by_key", Attributes: key}}}}}},
		Persistence: []persistence.Mapping{{ID: keyData, Database: "orders_core", SemanticData: keyData, Table: "public.pg_key_items", Columns: columns, PrimaryKey: key}},
	}
	app := application.Application{ID: "orders", SemanticUses: []core.CanonicalID{"orders"}}
	for name, kind := range map[string]semantic.DataEffectKind{"update": semantic.DataEffectUpdate, "delete": semantic.DataEffectDelete} {
		n := 4
		if name == "delete" {
			n = 3
		}
		capability, pattern := id(name), core.CanonicalID("orders.item_"+name)
		app.Patterns = append(app.Patterns, application.Pattern{ID: pattern, Kind: application.PatternCommand, Data: keyData, Query: pattern, Capability: capability,
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: capability, Inputs: inputs[:n]}}}})
		world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{ID: capability, Inputs: params[:n], Effect: &semantic.DataEffect{Kind: kind, Data: keyData}})
	}
	world.Applications = []application.Application{app}
	return world
}

// Every row is present in every case, so a key that is read loosely has a
// neighbour to hit.
var keyRows = [][3]string{
	{"A", "X", "1"},                    // 1
	{"A", "X", "2"},                    // 2
	{"A=B", "X", "1"},                  // 3
	{"=", "X", "1"},                    // 4
	{"code=X", "X", "1"},               // 5
	{"", "X", "1"},                     // 6
	{"", "", "1"},                      // 7
	{"A", "", "1"},                     // 8
	{"A ", "X", "1"},                   // 9
	{" A", "X", "1"},                   // 10
	{"a", "X", "1"},                    // 11
	{"得意先", "X", "1"},                  // 12
	{"\u00e9", "X", "1"},               // 13 composed
	{"e\u0301", "X", "1"},              // 14 decomposed
	{"\uff21", "X", "1"},               // 15 full-width A
	{"A'; --", "X", "1"},               // 16
	{"A\n", "X", "1"},                  // 17
	{"A%", "X", "1"},                   // 18
	{"A\\", "X", "1"},                  // 19
	{"NULL", "X", "1"},                 // 20
	{"X", "A", "1"},                    // 21 the texts of row 1, swapped
	{"A&code=X", "X", "1"},             // 22
	{"A/code=B", "C", "1"},             // 23 joins to the same text as 24
	{"A", "B/code=C", "1"},             // 24
	{"%2F", "X", "1"},                  // 25
	{"/", "X", "1"},                    // 26
	{"\U0001F338", "X", "1"},           // 27
	{"A", "X", "9223372036854775807"}, // 28
}

func TestAKeyAddressesTheSameRowForReadAndSave(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.pg_key_items without the explicit disposable database confirmation")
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
	exec := func(t *testing.T, statement string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.pg_key_items`) })
	reset := func(t *testing.T) {
		t.Helper()
		exec(t, `drop table if exists public.pg_key_items`)
		exec(t, `create table public.pg_key_items (rid int unique not null, partner varchar(40) not null, code varchar(40) not null, line bigint not null, note varchar(40) not null, primary key (partner, code, line))`)
		for i, row := range keyRows {
			exec(t, `insert into public.pg_key_items values ($1,$2,$3,$4::bigint,'before')`, i+1, row[0], row[1], row[2])
		}
	}
	// changed says which rid values differ from the reset table: "3:after" or "3:gone".
	changed := func(t *testing.T) string {
		t.Helper()
		found, err := db.QueryContext(ctx, `select rid, note from public.pg_key_items`)
		if err != nil {
			t.Fatal(err)
		}
		defer found.Close()
		seen, out := map[int]string{}, []string{}
		for found.Next() {
			var rid int
			var note string
			if err := found.Scan(&rid, &note); err != nil {
				t.Fatal(err)
			}
			seen[rid] = note
		}
		for i := range keyRows {
			if note, held := seen[i+1]; !held {
				out = append(out, fmt.Sprintf("%d:gone", i+1))
			} else if note != "before" {
				out = append(out, fmt.Sprintf("%d:%s", i+1, note))
			}
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}

	type keyCase struct {
		name string
		in   map[string]string
		row  int // the row the key names; 0 when no row may change
	}
	cases := []keyCase{}
	for i, row := range keyRows {
		cases = append(cases, keyCase{fmt.Sprintf("row%02d %q", i+1, row), map[string]string{"partner": row[0], "code": row[1], "line": row[2]}, i + 1})
	}
	with := func(name, line string, row int) {
		cases = append(cases, keyCase{name, map[string]string{"partner": "A", "code": "X", "line": line}, row})
	}
	with("line 01", "01", 1)
	with("line +1", "+1", 1)
	with("line space 1", " 1", 0)
	with("line 1.0", "1.0", 0)
	with("line empty", "", 0)
	with("line -1", "-1", 0)
	with("line overflow", "9223372036854775808", 0)
	with("line full-width 1", "\uff11", 0)
	cases = append(cases,
		keyCase{"no code", map[string]string{"partner": "A", "line": "1"}, 0},
		keyCase{"no partner", map[string]string{"code": "X", "line": "1"}, 0},
		keyCase{"no key at all", map[string]string{}, 0},
		keyCase{"unknown part", map[string]string{"partner": "A", "code": "X", "line": "1", "rid": "2"}, 0},
		keyCase{"absent row", map[string]string{"partner": "Q", "code": "X", "line": "1"}, 0},
		keyCase{"code smuggled in partner", map[string]string{"partner": "A/code=X", "line": "1"}, 0},
		keyCase{"NUL byte", map[string]string{"partner": "A\x00", "code": "X", "line": "1"}, 0},
	)

	target := realization.ContractQueryTarget{Database: "orders_core", Contract: "orders_core.item", Query: "by_key"}
	for _, order := range [][]string{{"partner", "code", "line"}, {"line", "code", "partner"}} {
		world := threePartKeyWorld(order...)
		mappings, err := command.PostgresMappingsFromWorld(world)
		if err != nil {
			t.Fatal(err)
		}
		store, err := saveunit.NewPostgresStore(db, compositeTextKeySemantics{world}, mappings)
		if err != nil {
			t.Fatal(err)
		}
		executor := command.PostgresDataExecutor{World: world, Store: store}
		for _, c := range cases {
			t.Run(strings.Join(order, ",")+"/"+c.name, func(t *testing.T) {
				reset(t)
				for _, operation := range []string{"update", "delete"} {
					in, want := map[string]string{}, ""
					for k, v := range c.in {
						in[k] = v
					}
					suffix := "gone"
					if operation == "update" {
						in["note"], suffix = "after", "after"
					}
					if c.row != 0 {
						want = fmt.Sprintf("%d:%s", c.row, suffix)
					}
					_, err := executor.Execute(ctx, command.Request{Application: "orders", Pattern: core.CanonicalID("orders.item_" + operation), Capability: core.CanonicalID(keyData + "." + operation), Inputs: in})
					got := changed(t)
					t.Logf("OBS|%s|%s|%s|want=%q|got=%q|err=%v", order[0], operation, c.name, want, got, err)
					if got != want {
						t.Errorf("%s changed %q, want %q (err=%v)", operation, got, want, err)
					}
					if (err == nil) != (c.row != 0) {
						t.Errorf("%s err=%v for want %q", operation, err, want)
					}
				}
				if order[0] != "partner" || len(c.in) != 3 {
					return
				}
				reset(t)
				reader := sqlquery.Executor{Provider: environment.ProviderPostgres, Runner: postgresquery.Runner{DB: db}, Realizations: []realization.ContractQuerySQLRealization{{
					Target: target, Provider: environment.ProviderPostgres,
					Source:        "select rid from public.pg_key_items where partner = :partner and code = :code and line = :line",
					Inputs:        []realization.ContractQueryInputParameterMapping{{Input: "partner", Parameter: "partner"}, {Input: "code", Parameter: "code"}, {Input: "line", Parameter: "line"}},
					ResultColumns: []query.ResultColumnMapping{{Column: "rid", Attribute: keyData + ".note"}},
				}}}
				values := map[string]any{}
				for k, v := range c.in {
					values[k] = v
				}
				result, err := reader.ExecuteContractQuery(ctx, target, keyReadContract, values)
				got := 0
				if err == nil && len(result.Rows) == 1 {
					fmt.Sscan(fmt.Sprint(result.Rows[0].Attributes[keyData+".note"]), &got)
				}
				t.Logf("OBS|read|read|%s|want=%d|got=%d|rows=%d|err=%v", c.name, c.row, got, len(result.Rows), err)
				if got != c.row {
					t.Errorf("read returned row %d, want %d (err=%v)", got, c.row, err)
				}
			})
		}
	}
}
