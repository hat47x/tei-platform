package operations

import (
	"testing"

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
