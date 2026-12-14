package persistence_test

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/realization"
	"tei/internal/environment"
)

// The seam between the declaration language and the observation, pinned from
// both sides in one place.
//
// The semantic model states only on-delete, and internal/semantic's closure test
// fixes that (`TestTheRelationModelHasNoUpdatePolicy`). The persistence
// declaration language likewise has no clause for an update-time action, so a
// realized (desired) foreign key is always silent about updates. An OBSERVED key
// can state what the database enforces, because the catalog reports it.
//
// Together those two facts are why a non-default observed update action must be
// reported as undeclared: the desired side cannot express it, so it can never
// match, and treating it as a change would make TEI rewrite a behaviour no
// declaration mentioned.
func TestTheDeclarationSideIsSilentAboutUpdatesAndTheObservationSideIsNot(t *testing.T) {
	// 1. The persistence declaration language cannot state an update action. A
	// field added here would be a new declaration, and this test would fail so the
	// correspondence check is re-read.
	fields := structFieldNames(persistence.ForeignKeyMapping{})
	for _, name := range fields {
		lower := strings.ToLower(name)
		if strings.Contains(lower, "update") || strings.Contains(lower, "onupd") {
			t.Fatalf("persistence.ForeignKeyMapping gained %q: the declaration language now states an update-time action, so an observed one is no longer undeclared", name)
		}
		if strings.Contains(lower, "ondelete") && name != "OnDelete" {
			t.Fatalf("persistence.ForeignKeyMapping has an unexpected delete field %q", name)
		}
	}

	// 2. A realized (desired) key is therefore silent: its OnUpdate is empty.
	// The mapping below states a delete policy only.
	mapping := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order_line"),
		Database:     core.CanonicalID("sales_core"),
		SemanticData: core.CanonicalID("sales.order_line"),
		Table:        "public.order_lines",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order_line.order_id"), Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
		},
		ForeignKeys: []persistence.ForeignKeyMapping{{
			Name:                 "order_line_order",
			Attributes:           []core.CanonicalID{core.CanonicalID("sales.order_line.order_id")},
			ReferencedMapping:    core.CanonicalID("sales_core.order"),
			ReferencedAttributes: []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
			OnDelete:             "cascade",
		}},
	}
	parent := persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order"),
		Database:     core.CanonicalID("sales_core"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.orders",
		Columns: []persistence.ColumnMapping{
			{Attribute: core.CanonicalID("sales.order.order_id"), Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
		},
		PrimaryKey: []core.CanonicalID{core.CanonicalID("sales.order.order_id")},
	}
	policy, err := realization.PolicyFor(environment.ProviderPostgres)
	if err != nil {
		t.Fatalf("policy: %v", err)
	}
	realized, err := persistence.RealizeDesired([]persistence.Mapping{mapping, parent},
		"sales_core", policy)
	if err != nil {
		t.Fatalf("realize: %v", err)
	}
	var found bool
	for _, table := range realized.Tables {
		for _, fk := range table.ForeignKeys {
			found = true
			if fk.OnDelete != "cascade" {
				t.Fatalf("realized on-delete = %q, want the stated policy", fk.OnDelete)
			}
			if fk.OnUpdate != "" {
				t.Fatalf("realized on-update = %q: the declaration language states no update action", fk.OnUpdate)
			}
		}
	}
	if !found {
		t.Fatal("the realization produced no foreign key")
	}

	// 3. The observation side can state it, because physical.ForeignKey has the
	// field. A name-only closure here would hide the difference the catalog
	// reports.
	physicalFields := structFieldNames(physical.ForeignKey{})
	if !contains(physicalFields, "OnUpdate") {
		t.Fatalf("physical.ForeignKey fields=%v: the observation cannot state an update action", physicalFields)
	}
	if !contains(physicalFields, "OnDelete") {
		t.Fatalf("physical.ForeignKey fields=%v: the observation cannot state a delete action", physicalFields)
	}
	// The two sides are distinguishable by that one field: a desired key is silent
	// and an observed key may not be.
	observed := physical.ForeignKey{OnUpdate: physical.OnDeleteCascade}
	if physical.EffectiveForeignKeyAction(observed.OnUpdate) == physical.OnDeleteNoAction {
		t.Fatal("an observed ON UPDATE CASCADE normalizes to NO ACTION")
	}
	if physical.EffectiveForeignKeyAction(physical.ForeignKey{}.OnUpdate) != physical.OnDeleteNoAction {
		t.Fatal("a silent desired key does not normalize to NO ACTION")
	}
}

func structFieldNames(value any) []string {
	t := reflect.TypeOf(value)
	names := make([]string, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		names = append(names, t.Field(i).Name)
	}
	return names
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
