package operations

import (
	"reflect"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// attributeContractWorldWithOrderStatus is the hand-written attribute World with
// one more declaration: an alias type that states no values of its own, and the
// status attribute declared as that alias. The alias refines a type that states
// the vocabulary, so the derived projections must show the inherited values.
func attributeContractWorldWithOrderStatus() ir.World {
	world := attributeContractWorld()
	for i := range world.Semantics {
		if world.Semantics[i].ID != "sales" {
			continue
		}
		world.Semantics[i].Types = append(world.Semantics[i].Types, semantic.Type{
			ID:         "sales.order_status",
			Symbol:     "orderStatus",
			Kind:       semantic.TypeAlias,
			Underlying: "sales.status",
		})
		for j := range world.Semantics[i].Data {
			for k := range world.Semantics[i].Data[j].Attributes {
				if world.Semantics[i].Data[j].Attributes[k].ID == "sales.customer.status" {
					world.Semantics[i].Data[j].Attributes[k].TypeRef = "sales.order_status"
				}
			}
		}
	}
	return world
}

// TestAnAliasWithoutItsOwnValuesShowsTheInheritedVocabulary fixes the reading the
// validation check and the projections share (semantic.EffectiveTypeValues):
// the attribute contract, the form and the API state the vocabulary the alias
// refines, not an empty selection range.
func TestAnAliasWithoutItsOwnValuesShowsTheInheritedVocabulary(t *testing.T) {
	world := attributeContractWorldWithOrderStatus()
	const operationID = "app.create.sales.customer"

	contract, err := BuildOperationContract(world, "app", operationID)
	if err != nil {
		t.Fatalf("build the create contract: %v", err)
	}
	facet := facetOf(t, contract, "status")
	if facet.SelectionRange.State != attributeFacetDeclared ||
		!reflect.DeepEqual(facet.SelectionRange.Values, []string{"open", "closed"}) {
		t.Fatalf("selectionRange=%+v; the alias inherits open, closed", facet.SelectionRange)
	}

	form, err := BuildOperationForm(world, "app", operationID)
	if err != nil {
		t.Fatalf("build the create form: %v", err)
	}
	field := formFieldOf(t, form, "status")
	if !reflect.DeepEqual(field.Values, []string{"open", "closed"}) {
		t.Fatalf("form values=%v; the screen would show no choice", field.Values)
	}

	api, err := BuildOperationAPI(world, "app", operationID)
	if err != nil {
		t.Fatalf("build the create API: %v", err)
	}
	apiFacet := apiFacetOf(t, api, "status")
	if !reflect.DeepEqual(apiFacet.SelectionRange.Values, []string{"open", "closed"}) {
		t.Fatalf("API facet values=%v", apiFacet.SelectionRange.Values)
	}
}

// TestATypeWithItsOwnValuesKeepsThem fixes the other half: an alias that states
// its own vocabulary is not widened by the base type's set.
func TestATypeWithItsOwnValuesKeepsThem(t *testing.T) {
	world := attributeContractWorld()
	contract, err := BuildOperationContract(world, "app", "app.create.sales.customer")
	if err != nil {
		t.Fatalf("build the create contract: %v", err)
	}
	facet := facetOf(t, contract, "status")
	if !reflect.DeepEqual(facet.SelectionRange.Values, []string{"open", "closed"}) {
		t.Fatalf("selectionRange=%+v; sales.status states its own values", facet.SelectionRange)
	}
}
