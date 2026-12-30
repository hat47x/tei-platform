package command

import (
	"context"
	"strings"
	"testing"

	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// A period split by a closing day is chosen by the business date, so the date a
// change supplies must be the one the stored row has. Otherwise a row in the
// closed half is changed by naming a date in the open half (#6058).
func TestAClosedHalfIsNotOpenedByNamingAnotherDate(t *testing.T) {
	for _, kind := range []semantic.DataEffectKind{semantic.DataEffectUpdate, semantic.DataEffectDelete} {
		world := splitPeriodWorld(20)
		world.Semantics[0].Capabilities[0].Effect.Kind = kind
		world.Semantics[0].Periods[0].ClosedRejects = []string{string(kind)}
		store := NewMemoryStore()
		key := recordKeyFields(map[string]string{"order": "ORD-1"}, []string{"order"})
		seeded := map[core.CanonicalID]string{"sales.order.order_id": "ORD-1", "sales.order.order_date": "2026-05-10"}
		if err := store.ApplyRecord(&semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order"}, key,
			map[string]string{"order": "ORD-1", "order_date": "2026-05-10"}, seeded); err != nil {
			t.Fatal(err)
		}
		invoker := Invoker{
			Authorizer: ReferenceAuthorizer{},
			World:      world,
			Executor:   ReferenceDataExecutor{World: world, Store: store, KeyFields: []string{"order"}},
			Periods:    halfState{closed: map[string]bool{"sales.period#1": true}},
		}
		stored := func() string {
			record, _ := store.Get("sales.order", key)
			return record["order_date"]
		}

		_, err := invoker.Invoke(context.Background(), splitRequest("2026-05-25"))
		if err == nil || stored() != "2026-05-10" {
			t.Fatalf("%s: a date in the open half changed a row of the closed half: err=%v stored=%q", kind, err, stored())
		}
		if code := executionCode(t, err); code != "COMMAND_RESOURCE_CONFLICT" {
			t.Fatalf("%s: code=%s", kind, code)
		}

		// Stating the stored date as what was read does not move the row out either.
		moved := splitRequest("2026-05-25")
		read := "2026-05-10"
		moved.ExpectedState = map[string]*string{"order_date": &read}
		_, err = invoker.Invoke(context.Background(), moved)
		if code := executionCode(t, err); code != "COMMAND_PERIOD_CLOSED" {
			t.Fatalf("%s: code=%s", kind, code)
		}

		// With the half open, the stored date still has to be named.
		invoker.Periods = halfState{closed: map[string]bool{}}
		if _, err := invoker.Invoke(context.Background(), splitRequest("2026-05-10")); err != nil {
			t.Fatalf("%s: the stored date was refused: %v", kind, err)
		}

		// The correction capability the period names is the way through the
		// closure, so no comparison is added to it.
		world.Semantics[0].Periods[0].Correction = "sales.submit"
		invoker.Periods = halfState{closed: map[string]bool{"sales.period#1": true}}
		if kind == semantic.DataEffectUpdate {
			if _, err := invoker.Invoke(context.Background(), splitRequest("2026-05-25")); err != nil {
				t.Fatalf("the correction was compared with the stored date: %v", err)
			}
		}
	}
}

// The date the Invoker adds guards the row, but nobody read it. An update of a
// Data without a version is still refused until it states the date it read; a
// version or a delete needs no such statement, and the guard stays on both.
func TestTheAddedPeriodDateIsNotAReadValue(t *testing.T) {
	const date = core.CanonicalID("sales.order.order_date")
	stored, version := "2026-05-10", "1"
	for name, tc := range map[string]struct {
		kind      semantic.DataEffectKind
		versioned bool
		expected  map[string]*string
		refused   bool
		compared  string
	}{
		"nothing read":            {semantic.DataEffectUpdate, false, nil, true, ""},
		"the canonical name":      {semantic.DataEffectUpdate, false, map[string]*string{string(date): &stored}, false, stored},
		"the local name":          {semantic.DataEffectUpdate, false, map[string]*string{"order_date": &stored}, false, stored},
		"the version was read":    {semantic.DataEffectUpdate, true, nil, false, "2026-05-25"},
		"a delete writes nothing": {semantic.DataEffectDelete, false, nil, false, "2026-05-25"},
	} {
		world := splitPeriodWorld(20)
		effect := world.Semantics[0].Capabilities[0].Effect
		effect.Kind = tc.kind
		world.Semantics[0].Periods[0].ClosedRejects = []string{string(tc.kind)}
		mapping := persistence.Mapping{SemanticData: "sales.order", PrimaryKey: []core.CanonicalID{"sales.order.order_id"},
			Columns: []persistence.ColumnMapping{{Attribute: "sales.order.order_id"}, {Attribute: date}}}
		request := splitRequest("2026-05-25")
		request.ExpectedState = tc.expected
		if tc.versioned {
			world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes, semantic.Attribute{ID: "sales.order.revision"})
			mapping.VersionAttribute = "sales.order.revision"
			mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{Attribute: "sales.order.revision"})
			request.ExpectedVersion = &version
		}
		world.Persistence = []persistence.Mapping{mapping}
		plan, err := applicationview.BuildCommandPlan(world, request.Application, request.Pattern, request.Capability, request.Inputs)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := (Invoker{World: world, Periods: halfState{}}).requireStoredDate(context.Background(), &request, plan); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		change, err := postgresEntityChange(world, effect, map[core.CanonicalID]string{"sales.order.order_id": "ORD-1", date: "2026-05-25"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		err = applyPostgresExpectations(world, effect, change, request, nil)
		if tc.refused {
			if err == nil || !strings.Contains(err.Error(), "does not state the value read for sales.order.order_date") {
				t.Errorf("%s: err=%v, want the missing read refused", name, err)
			}
			continue
		}
		if err != nil || change.ExpectedState[date] != tc.compared {
			t.Errorf("%s: compared=%q err=%v, want %q", name, change.ExpectedState[date], err, tc.compared)
		}
	}
}
