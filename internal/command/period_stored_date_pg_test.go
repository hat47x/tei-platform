package command

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/application"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// The stored date is compared by the same UPDATE that moves it, and both the
// date that was read and the new one have to be in an open half (#6058).
func TestASplitPeriodUpdateIsBoundToTheStoredDateInPostgres(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.versioned_orders without the explicit disposable database confirmation")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	drop := func() { _, _ = db.ExecContext(ctx, `drop table if exists public.versioned_orders cascade`) }
	drop()
	t.Cleanup(drop)
	if _, err := db.ExecContext(ctx, `create table public.versioned_orders (
		order_id bigint primary key, status varchar(32) not null, order_date date not null,
		payment_instruction text, revision bigint not null)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := db.ExecContext(ctx, `insert into public.versioned_orders values (9001, 'open', '2026-12-07', null, 1)`); err != nil {
		t.Fatalf("seed: %v", err)
	}

	// The fixture drops the example's period; declare a split one that refuses
	// updates and give the update its business date input.
	world := loadVersionedStoreWorld(t)
	for i := range world.Semantics {
		if world.Semantics[i].ID != "sales" {
			continue
		}
		world.Semantics[i].Periods = []semantic.Period{{
			ID: "sales.period", Data: "sales.order", BusinessDate: "sales.order.order_date",
			States: []string{"open", "closed"}, ClosedRejects: []string{"update"}, ClosingDay: 20,
		}}
		for j := range world.Semantics[i].Capabilities {
			if world.Semantics[i].Capabilities[j].ID == versionTestUpdate {
				world.Semantics[i].Capabilities[j].Inputs = append(world.Semantics[i].Capabilities[j].Inputs,
					semantic.Parameter{Name: "order_date", Type: "std.date"})
			}
		}
	}
	for i := range world.Applications {
		for j := range world.Applications[i].Patterns {
			pattern := &world.Applications[i].Patterns[j]
			if pattern.ID != versionTestPattern {
				continue
			}
			for k := range pattern.Interaction.Commands {
				if pattern.Interaction.Commands[k].Capability == versionTestUpdate {
					pattern.Interaction.Commands[k].Inputs = append(pattern.Interaction.Commands[k].Inputs,
						application.CommandInputBinding{Name: "order_date", Attribute: "sales.order.order_date"})
				}
			}
		}
	}
	var period *semantic.Period
	for i := range world.Semantics {
		if len(world.Semantics[i].Periods) > 0 {
			period = &world.Semantics[i].Periods[0]
		}
	}
	mappings, err := PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, WorldSemantics{World: world}, mappings)
	if err != nil {
		t.Fatalf("create the store: %v", err)
	}
	invoker := Invoker{
		World:      world,
		Executor:   PostgresDataExecutor{World: world, Store: store},
		UnitOfWork: &MemoryUnitOfWork{},
		Authorizer: AllowListAuthorizer{versionTestUpdate},
	}
	stored := func() (date string) {
		if err := db.QueryRowContext(ctx, `select order_date::text from public.versioned_orders where order_id = 9001`).Scan(&date); err != nil {
			t.Fatalf("read: %v", err)
		}
		return
	}
	first, second := "2026-12-07", "2026-12-25"
	for _, step := range []struct {
		name     string
		closed   string
		newDate  string
		expected map[string]*string
		code     string
		after    string
		// correctionOnly refuses the update through `correction via` alone.
		correctionOnly bool
	}{
		{"a closed row named with an open date", "sales.period#1", second, nil, "COMMAND_RESOURCE_CONFLICT", first, false},
		{"a row moved out of a closed half", "sales.period#1", second, map[string]*string{"order_date": &first}, "COMMAND_PERIOD_CLOSED", first, false},
		{"a row moved into a closed half", "sales.period#2", second, map[string]*string{"order_date": &first}, "COMMAND_PERIOD_CLOSED", first, false},
		{"a read date that is not the stored one", "", second, map[string]*string{"order_date": &second}, "COMMAND_RESOURCE_CONFLICT", first, false},
		{"two names stating different dates", "sales.period#1", second, map[string]*string{"order_date": &first, "sales.order.order_date": &second}, "INVALID_COMMAND_INPUT", first, false},
		{"a closed row that only the correction declaration protects", "sales.period#1", second, nil, "COMMAND_RESOURCE_CONFLICT", first, true},
		{"a move between open halves", "", second, map[string]*string{"sales.order.order_date": &first}, "", second, false},
	} {
		periods := NewMemoryPeriodState()
		if step.closed != "" {
			periods.SetScopeClosed(step.closed, true)
		}
		invoker.Periods = periods
		period.ClosedRejects, period.Correction = []string{"update"}, ""
		if step.correctionOnly {
			period.ClosedRejects, period.Correction = nil, versionTestCancel
		}
		var revision string
		if err := db.QueryRowContext(ctx, `select revision::text from public.versioned_orders where order_id = 9001`).Scan(&revision); err != nil {
			t.Fatalf("read the revision: %v", err)
		}
		_, err := invoker.Invoke(ctx, Request{
			Application: versionTestApplication, Pattern: versionTestPattern, Capability: versionTestUpdate,
			Inputs:        map[string]string{"order_id": "9001", "status": "open", "order_date": step.newDate},
			ExpectedState: step.expected, ExpectedVersion: &revision,
		})
		code := ""
		if err != nil {
			code = executionCode(t, err)
		}
		if code != step.code || stored() != step.after {
			t.Errorf("%s: code=%q stored=%s, want %q %s (%v)", step.name, code, stored(), step.code, step.after, err)
		}
	}
}
