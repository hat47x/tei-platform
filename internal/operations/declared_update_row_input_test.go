package operations

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// A request to the declared route states attributes only, so a Capability that
// takes the row itself is never satisfied there. The published document and the
// form say so; the same operation with attribute inputs says nothing.
func TestARowInputIsReportedAsNotSendableOnTheDeclaredRoute(t *testing.T) {
	for name, tc := range map[string]struct {
		inputs []semantic.Parameter
		want   []string
	}{
		"attributes":         {[]semantic.Parameter{{Name: "order_id", Type: "std.code"}, {Name: "memo", Type: "std.text"}}, nil},
		"the row":            {[]semantic.Parameter{{Name: "order", Type: "sales.order"}}, []string{"order"}},
		"the row and a memo": {[]semantic.Parameter{{Name: "order", Type: "sales.order"}, {Name: "memo", Type: "std.text"}}, []string{"order"}},
		"another data's row": {[]semantic.Parameter{{Name: "order_id", Type: "std.code"}, {Name: "customer", Type: "sales.customer"}}, []string{"customer"}},
		"both rows":          {[]semantic.Parameter{{Name: "order", Type: "sales.order"}, {Name: "customer", Type: "sales.customer"}}, []string{"customer", "order"}},
		// A request field of the same name fills the input.
		"named like a stated attribute": {[]semantic.Parameter{{Name: "order_id", Type: "sales.order"}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			world := updateInputBindingWorld(tc.inputs, nil)
			declareCustomer(&world)
			assertRowInputGaps(t, world, "order_entry.update.sales.order", tc.want)
		})
	}
}

func TestARowInputIsReportedForADeclaredCreateToo(t *testing.T) {
	const op = "order_entry.create.sales.order"
	for name, tc := range map[string]struct {
		inputs []semantic.Parameter
		onHost bool
		want   []string
	}{
		"attributes":         {[]semantic.Parameter{{Name: "order_id", Type: "std.code"}}, true, nil},
		"the row and a memo": {[]semantic.Parameter{{Name: "order", Type: "sales.order"}, {Name: "memo", Type: "std.text"}}, true, []string{"order"}},
		"the row only":       {[]semantic.Parameter{{Name: "order", Type: "sales.order"}}, true, []string{"order"}},
		"another data's row": {[]semantic.Parameter{{Name: "customer", Type: "sales.customer"}}, true, []string{"customer"}},
		"both rows":          {[]semantic.Parameter{{Name: "order", Type: "sales.order"}, {Name: "customer", Type: "sales.customer"}}, true, []string{"customer", "order"}},
		// Another Host runs this route, so nothing is said about its request.
		"another host's route": {[]semantic.Parameter{{Name: "order", Type: "sales.order"}}, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			world := routeBasisOverriddenCreateWorld("/orders/register")
			declareCustomer(&world)
			capabilities := world.Semantics[0].Capabilities
			capabilities[len(capabilities)-1].Inputs = tc.inputs
			// A create reaches the Host only when one record pattern runs it.
			if tc.onHost {
				world.Applications[1].Patterns = append(world.Applications[1].Patterns, application.Pattern{
					ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order",
					Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: "sales.order.register"}}},
				})
			}
			assertRowInputGaps(t, world, op, tc.want)
		})
	}
}

func declareCustomer(world *ir.World) {
	world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{ID: "sales.customer"})
}

// assertRowInputGaps expects both published documents to name the same inputs.
func assertRowInputGaps(t *testing.T, world ir.World, op core.CanonicalID, want []string) {
	t.Helper()
	api, err := BuildOperationAPI(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	form, err := BuildOperationForm(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	var inAPI, inForm []string
	for _, gap := range api.Unresolved {
		if gap.Reason == ReasonRowInputNotInRequest {
			inAPI = append(inAPI, gap.Subject)
		}
	}
	for _, message := range form.Messages {
		if message.Kind == ReasonRowInputNotInRequest {
			name, _, _ := strings.Cut(message.Message, ":")
			inForm = append(inForm, name)
		}
	}
	sort.Strings(inAPI)
	sort.Strings(inForm)
	if !slices.Equal(inAPI, want) || !slices.Equal(inForm, want) {
		t.Fatalf("operation-api: %v; operation-form: %v; want %v", inAPI, inForm, want)
	}
}
