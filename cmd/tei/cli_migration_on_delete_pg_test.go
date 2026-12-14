package main

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A delete-action change is visible to the diff, but the CLI's planning entry
// point cannot turn it into a plan file: changing an action needs the observed
// constraint dropped and the declared one added, and adding a constraint to an
// existing table requires a live existing-data observation that
// `migration.Plan` (the path `plan-migration` uses) does not collect.
//
// This test pins that boundary by name, so the refusal cannot quietly become a
// silent no-op. The apply itself is exercised through the observation-aware
// entry point in the provider package
// (TestTheObservedDeleteActionIsComparedAndChangedByARealPlan).
func TestPlanningADeleteActionChangeNeedsTheObservationAwareEntryPoint(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ON_DELETE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ON_DELETE_PG_DSN unset")
	}
	if os.Getenv("TEI_ON_DELETE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the on-delete tables without the explicit disposable "+
			"database confirmation (want TEI_ON_DELETE_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	drops := []string{
		"drop table if exists public.plan_child",
		"drop table if exists public.plan_parent",
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})
	for _, statement := range []string{
		`create table public.plan_parent ("id" bigint primary key)`,
		`create table public.plan_child (
			"id" bigint primary key,
			"parent_id" bigint not null,
			constraint plan_child_parent_fk foreign key ("parent_id") references public.plan_parent ("id")
		)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	reader := postgres.SQLCatalogReader{DB: db}
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(databaseName),
		Definition: core.MustCanonicalID(databaseName),
		Provider:   environment.ProviderPostgres,
	}
	observed, err := postgres.Provider{Catalog: reader}.Introspect(ctx, instance)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}

	desired := observed
	desired.Tables = append([]physical.Table(nil), observed.Tables...)
	for i := range desired.Tables {
		if desired.Tables[i].Name != "plan_child" {
			continue
		}
		desired.Tables[i].ForeignKeys = append([]physical.ForeignKey(nil), desired.Tables[i].ForeignKeys...)
		for j := range desired.Tables[i].ForeignKeys {
			desired.Tables[i].ForeignKeys[j].OnDelete = physical.OnDeleteCascade
		}
	}
	diff, err := schemadiff.Compare(desired.Normalize(), observed.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	// The difference is visible to the diff: this is the part that used to read
	// as "no change".
	if len(diff.Changes) != 2 ||
		diff.Changes[0].Kind != schemadiff.DropForeignKey ||
		diff.Changes[1].Kind != schemadiff.AddForeignKey {
		t.Fatalf("changes=%#v, want the drop and the add", diff.Changes)
	}

	// The observation-free planning entry refuses, naming the observation it
	// needs. That refusal is the boundary, not a silent success.
	_, err = migration.Plan("tei_three_element.1", core.CanonicalID(databaseName),
		"", diff, environment.ProviderPostgres)
	if err == nil {
		t.Fatal("the observation-free plan accepted an add to an existing table")
	}
	if !strings.Contains(err.Error(), "existing-data observation") {
		t.Fatalf("the refusal does not name the missing observation: %v", err)
	}

	// The observation-aware entry point does produce the plan, and its
	// statements are the drop of the observed key followed by the add that
	// carries the declared action.
	observation, err := postgres.Provider{Catalog: reader}.ObserveConstraintData(ctx,
		postgres.SchemaObservation{Snapshot: observed, PartitionObservationComplete: true}, diff)
	if err != nil {
		t.Fatalf("observe constraint data: %v", err)
	}
	definition, err := migration.PlanPostgresWithObservation("tei_three_element.1",
		core.CanonicalID(databaseName), observed.Fingerprint, diff, observation)
	if err != nil {
		t.Fatalf("the observation-aware plan failed: %v", err)
	}
	// The plan is the two schema steps plus the verify step every plan ends with.
	if len(definition.Steps) != 3 {
		t.Fatalf("steps=%d, want the drop, the add and the verify", len(definition.Steps))
	}
	if definition.Steps[0].Change == nil || definition.Steps[0].Change.Kind != schemadiff.DropForeignKey {
		t.Fatalf("the first step is not the drop: %+v", definition.Steps[0])
	}
	if definition.Steps[1].Change == nil || definition.Steps[1].Change.Kind != schemadiff.AddForeignKey {
		t.Fatalf("the second step is not the add: %+v", definition.Steps[1])
	}
	// The drop carries the observed name, so the plan names what the database has.
	if got := definition.Steps[0].Change.ForeignKey.Name; got != "plan_child_parent_fk" {
		t.Fatalf("the drop names %q, want the observed name", got)
	}
}
