package operations

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// Every link role must be produced by at least one declaration in the fixture
// World, and the produced edge must name the endpoints the declaration names.
//
// The earlier version of this check compared `coverage.derived` against
// `LinkRoleValues()`, which is circular: both sides are built from the same
// list, so deleting a family from the walk left the test green as long as the
// advertisement was shortened with it (independent review of #6727). This table
// is written by hand from `linkWorld`'s declarations; it fails when a family
// stops producing an edge, when the edge points somewhere else, and when a role
// is advertised without an edge behind it.
func linkWorldWithNamedDateInput() ir.World {
	world := linkWorld()
	ns := &world.Semantics[0]
	ns.Operators = []semantic.Operator{{
		ID: "sales.before", Input: semantic.OperatorInputDate,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputDate},
			{Name: "cutoff", Type: semantic.OperatorInputDate},
		},
	}}
	ns.Validations = append(ns.Validations, semantic.Validation{
		ID: "sales.order.shipped_before_cutoff", Kind: semantic.ValidationOperator,
		Attribute: "sales.order.shipped_on", Operator: "sales.before",
		Inputs: []semantic.ValidationInputAssignment{{Name: "cutoff", Value: "sales.order.deadline_on"}},
	})
	return world
}

func TestEveryAdvertisedRoleProducesItsDeclaredEdge(t *testing.T) {
	world := linkWorldWithNamedDateInput()
	want := []struct {
		role     string
		from     sourceindex.Subject
		to       sourceindex.Subject
		resolved bool
	}{
		// Data-side families.
		{LinkRoleAttributeType,
			sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"},
			sourceindex.Subject{Kind: "semantic-type", ID: "std.decimal"}, false},
		{LinkRoleRelationTarget,
			sourceindex.Subject{Kind: "semantic-relation", ID: "sales.order.lines"},
			sourceindex.Subject{Kind: "semantic-data", ID: "sales.order_line"}, true},
		// Rule families.
		{LinkRoleValidationAttribute,
			sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"},
			sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.quantity"}, true},
		{LinkRoleValidationRelation,
			sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.lines.line_no_unique"},
			sourceindex.Subject{Kind: "semantic-relation", ID: "sales.order.lines"}, true},
		{LinkRoleValidationCompared,
			sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.shipped_not_after_deadline"},
			sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.deadline_on"}, true},
		{LinkRoleValidationGroupBy,
			sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.lot_no_overlap"},
			sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.lot"}, true},
		{LinkRoleValidationInputAttribute,
			sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.shipped_before_cutoff"},
			sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.deadline_on"}, true},
		// Capability families.
		{LinkRoleCapabilityInput,
			sourceindex.Subject{Kind: "semantic-capability", ID: "sales.order.submit"},
			sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, true},
		{LinkRoleCapabilityOutput,
			sourceindex.Subject{Kind: "semantic-capability", ID: "sales.order.submit"},
			sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, true},
		{LinkRoleCapabilityOutcome,
			sourceindex.Subject{Kind: "semantic-capability", ID: "sales.order.submit"},
			sourceindex.Subject{Kind: "semantic-data", ID: "sales.order_line"}, true},
		// Type family.
		{LinkRoleTypeUnderlying,
			sourceindex.Subject{Kind: "semantic-type", ID: "sales.order_id"},
			sourceindex.Subject{Kind: "semantic-type", ID: "std.identifier"}, false},
		// Application families.
		{LinkRoleApplicationSemantic,
			sourceindex.Subject{Kind: "application", ID: "order_entry"},
			sourceindex.Subject{Kind: "semantic", ID: "sales"}, true},
		{LinkRoleApplicationValidation,
			sourceindex.Subject{Kind: "application", ID: "order_entry"},
			sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"}, true},
		// Relation-key families.
		{LinkRoleRelationKeySource,
			sourceindex.Subject{Kind: "semantic-relation", ID: "sales.order.lines"},
			sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.line_no"}, true},
		{LinkRoleRelationKeyTarget,
			sourceindex.Subject{Kind: "semantic-relation", ID: "sales.order.lines"},
			sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order_line.line_no"}, true},
		// Pattern families. The fixture declares one pattern per kind of
		// target so each role has an edge of its own.
		{LinkRolePatternData,
			sourceindex.Subject{Kind: "application-pattern", ID: "order_entry.order_record"},
			sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, true},
	}
	// The three pattern roles the fixture does not declare must still be
	// advertised: the list of walked roles is not limited to the edges this
	// fixture happens to produce.
	advertised := map[string]bool{}
	for _, family := range locate(t, world, sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, 50).Coverage.Derived {
		advertised[family] = true
	}
	for _, role := range []string{LinkRolePatternRelation, LinkRolePatternQuery, LinkRolePatternCapability} {
		if !advertised[role] {
			t.Fatalf("role %q is walked but not advertised: %+v", role, advertised)
		}
	}

	edges := declaredLinks(world, catalogEntriesBySubject(world), nil)
	for _, expected := range want {
		if !advertised[expected.role] {
			t.Fatalf("role %q produces an edge but is not advertised in coverage.derived", expected.role)
		}
		found := false
		for _, edge := range edges {
			if edge.Role != expected.role {
				continue
			}
			if edge.From != expected.from || edge.To != expected.to {
				continue
			}
			if edge.Resolved != expected.resolved {
				t.Fatalf("%s %v -> %v resolved=%v, want %v",
					expected.role, expected.from, expected.to, edge.Resolved, expected.resolved)
			}
			found = true
		}
		if !found {
			t.Fatalf("role %q has no edge %v -> %v", expected.role, expected.from, expected.to)
		}
	}
}

// catalogEntriesBySubject is the byKey map LocateInCatalog builds. The fixture
// declares no duplicated subject, so resolution is decided by catalog
// membership alone and the duplicate set can be nil.
func catalogEntriesBySubject(world ir.World) map[sourceindex.Subject]ModelCatalogEntry {
	catalog := CatalogWorld(world, sourceindex.Index{}, "", "world", "source")
	byKey := map[sourceindex.Subject]ModelCatalogEntry{}
	for _, entry := range catalog.Entries {
		if _, seen := byKey[entry.Subject]; !seen {
			byKey[entry.Subject] = entry
		}
	}
	return byKey
}

// A normalized World can come from a non-Markdown source. It must not pick
// one of two operator declarations or one of two targets even if they agree.
func TestNamedRuleInputKeepsAmbiguousReferencesUnresolved(t *testing.T) {
	for _, tc := range []struct {
		name          string
		makeAmbiguous func(*semantic.Namespace)
	}{
		{"operator", func(ns *semantic.Namespace) { ns.Operators = append(ns.Operators, ns.Operators[0]) }},
		{"target", func(ns *semantic.Namespace) {
			ns.Data[0].Attributes = append(ns.Data[0].Attributes, ns.Data[0].Attributes[2])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := linkWorldWithNamedDateInput()
			tc.makeAmbiguous(&world.Semantics[0])
			rule := sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.shipped_before_cutoff"}
			result := locate(t, world, rule, 50)
			links, _ := linksOf(result, LinkRoleValidationInputAttribute)
			want := ModelLocationLink{Role: LinkRoleValidationInputAttribute, From: rule,
				To: sourceindex.Subject{Kind: "semantic-attribute", ID: "sales.order.deadline_on"}, InputName: "cutoff", Resolved: false}
			if len(links) != 1 || links[0] != want {
				t.Fatalf("got %+v; want the written unresolved reference %+v", links, want)
			}
		})
	}
}
