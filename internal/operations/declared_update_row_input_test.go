package operations

import (
	"testing"

	"tei/internal/application"
	"tei/internal/semantic"
)

// A request to the declared route states attributes only, so a Capability that
// takes the row itself is never satisfied there. The published document and the
// form say so; the same operation with attribute inputs says nothing.
func TestARowInputIsReportedAsNotSendableOnTheDeclaredRoute(t *testing.T) {
	const reason = "row-input-not-in-request"
	for name, tc := range map[string]struct {
		inputs []semantic.Parameter
		want   int
	}{
		"attributes":         {[]semantic.Parameter{{Name: "order_id", Type: "std.code"}, {Name: "memo", Type: "std.text"}}, 0},
		"the row":            {[]semantic.Parameter{{Name: "order", Type: "sales.order"}}, 1},
		"the row and a memo": {[]semantic.Parameter{{Name: "order", Type: "sales.order"}, {Name: "memo", Type: "std.text"}}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			world := updateInputBindingWorld(tc.inputs, nil)
			api, err := BuildOperationAPI(world, "order_entry", "order_entry.update.sales.order")
			if err != nil {
				t.Fatal(err)
			}
			got := 0
			for _, gap := range api.Unresolved {
				if gap.Reason == reason && gap.Subject == "order" {
					got++
				}
			}
			if got != tc.want {
				t.Fatalf("operation-api: %d, want %d: %v", got, tc.want, api.Unresolved)
			}
			form, err := BuildOperationForm(world, "order_entry", "order_entry.update.sales.order")
			if err != nil {
				t.Fatal(err)
			}
			got = 0
			for _, message := range form.Messages {
				if message.Kind == reason {
					got++
				}
			}
			if got != tc.want {
				t.Fatalf("operation-form: %d, want %d: %v", got, tc.want, form.Messages)
			}
		})
	}
}

func TestARowInputIsReportedForADeclaredCreateToo(t *testing.T) {
	const op = "order_entry.create.sales.order"
	world := routeBasisOverriddenCreateWorld("/orders/register")
	// A create reaches the Host only when one record pattern runs it.
	world.Applications[1].Patterns = append(world.Applications[1].Patterns, application.Pattern{
		ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: "sales.order.register"}}},
	})
	api, err := BuildOperationAPI(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	form, err := BuildOperationForm(world, "order_entry", op)
	if err != nil {
		t.Fatal(err)
	}
	inAPI, inForm := false, false
	for _, gap := range api.Unresolved {
		inAPI = inAPI || gap.Reason == "row-input-not-in-request" && gap.Subject == "order"
	}
	for _, message := range form.Messages {
		inForm = inForm || message.Kind == "row-input-not-in-request"
	}
	if !inAPI || !inForm {
		t.Fatalf("operation-api: %t %v; operation-form: %t %v", inAPI, api.Unresolved, inForm, form.Messages)
	}
}
