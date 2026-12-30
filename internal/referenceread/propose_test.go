package referenceread

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/ir"
)

// The three states of a proposed value stay apart, and a row that does not show
// the selected key proposes nothing.
func TestProposeKeepsNoValueApartFromNotReturned(t *testing.T) {
	outputs := []application.InteractionLookupOutput{{SourceAttribute: "r.a", Item: "d.a"}, {SourceAttribute: "r.b", Item: "d.b"}, {SourceAttribute: "r.c", Item: "d.c"}}
	read := Result{RowCount: 1, Keys: []Key{{MatchedInRow: true}}, Rows: []map[string]any{{"r.a": "x", "r.b": nil}}}
	proposal, err := Propose(read, "p", outputs)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{LookupValue, LookupNoValue, LookupNotReturned} {
		if proposal.Items[i].State != want {
			t.Fatalf("item %d: %s, want %s", i, proposal.Items[i].State, want)
		}
	}
	read.Keys[0].MatchedInRow = false
	if _, err := Propose(read, "p", outputs); err == nil {
		t.Fatal("a row without the selected key proposed values")
	}
}

// An Environment that does not bind the reference's datasource to a PostgreSQL
// instance of that database is refused.
func TestInstanceNeedsTheDatasourceBound(t *testing.T) {
	datasource := application.DatabaseRequirement{Alias: "main"}
	env := environment.Environment{ID: "dev",
		Instances: []environment.DatabaseInstance{{ID: "i", Provider: environment.ProviderPostgres, Definition: "db"}},
		Bindings:  []environment.ApplicationDatabaseBinding{{Application: "app", Alias: "main", Instance: "i"}}}
	world := ir.World{Environments: []environment.Environment{env}}
	if _, err := Instance(world, "app", "dev", datasource, core.CanonicalID("db")); err != nil {
		t.Fatal(err)
	}
	if _, err := Instance(world, "app", "dev", datasource, "other"); err == nil {
		t.Fatal("another database was accepted")
	}
	world.Environments[0].Bindings = nil
	if _, err := Instance(world, "app", "dev", datasource, "db"); err == nil {
		t.Fatal("an unbound datasource was accepted")
	}
}
