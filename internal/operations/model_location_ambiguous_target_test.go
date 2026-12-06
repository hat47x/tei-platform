package operations

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// A target declared more than once has no single referent, so a link to it must
// not read `resolved:true`. Before this guard, `byKey` silently kept the first
// declaration: a capability input naming a twice-declared Data answered
// `resolved:true`, while `model locate` on that same Data answered
// SUBJECT_AMBIGUOUS. The same ID was resolved or refused depending on which
// command asked (#6723 review).
func TestLocateLeavesAReferenceToADuplicatedSubjectUnresolved(t *testing.T) {
	world := linkWorld()
	// Declare sales.order a second time. The two are the same Qualified ID and
	// the same kind, which is exactly the case the catalog marks Ambiguous and
	// refuses to locate. The second declaration carries no attribute, so the
	// attribute-level link below still has exactly one referent.
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
		ID: "sales.order", Symbol: "orderAgain",
	})

	// The payload that names the duplicated Data must not resolve.
	capability := locate(t, world, sourceindex.Subject{Kind: "semantic-capability", ID: "sales.order.submit"}, 50)
	inputs, _ := linksOf(capability, LinkRoleCapabilityInput)
	if len(inputs) != 1 {
		t.Fatalf("a declared input was dropped: %+v", capability.Outgoing)
	}
	if inputs[0].Resolved {
		t.Fatalf("a reference to a twice-declared subject must not resolve: %+v", inputs[0])
	}
	if inputs[0].To != (sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}) {
		t.Fatalf("the ambiguous target was retargeted: %+v", inputs[0])
	}

	// The rule that constrains the duplicated Data's attribute is a different
	// case: the attribute itself is still declared once, so that link stays
	// resolved even though its parent Data is duplicated.
	rule := locate(t, world, sourceindex.Subject{Kind: "semantic-validation", ID: "sales.order.quantity_positive"}, 50)
	outgoing, _ := linksOf(rule, LinkRoleValidationAttribute)
	if len(outgoing) != 1 {
		t.Fatalf("the constrained attribute was dropped: %+v", rule.Outgoing)
	}
	if !outgoing[0].Resolved {
		t.Fatalf("a singly-declared attribute must still resolve: %+v", outgoing[0])
	}

	// Locating the duplicated subject itself is refused, which is the answer
	// the link now agrees with.
	if _, failure := LocateInCatalog(
		CatalogWorld(world, sourceindex.Index{}, "", "world", "source"), world,
		sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}, 50,
	); failure == nil || failure.Code != LocationCodeSubjectAmbiguous {
		t.Fatalf("locating a twice-declared subject: %+v", failure)
	}
}
