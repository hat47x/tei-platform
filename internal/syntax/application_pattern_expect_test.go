package syntax

import "testing"

// A command can declare the values its caller read before the change separately
// from the capability inputs it writes. The declaration keeps the parameter
// name the caller uses and marks the binding as expected state.
func TestParseCommandExpectationBinding(t *testing.T) {
	src := `pattern order_entry.line_update record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            expect expected_unit_price sales.order_line.unit_price
        }
    }
}`
	got, err := NewParser(src).ParseApplicationPattern()
	if err != nil {
		t.Fatalf("parse pattern: %v", err)
	}
	if got.Interaction == nil || len(got.Interaction.Commands) != 1 {
		t.Fatalf("pattern=%#v", got)
	}
	inputs := got.Interaction.Commands[0].Inputs
	if len(inputs) != 2 {
		t.Fatalf("command inputs=%#v, want one input and one expectation", inputs)
	}
	if inputs[0].Name != "order_line_id" || inputs[0].Expected {
		t.Fatalf("first binding=%#v, want the ordinary input", inputs[0])
	}
	if inputs[1].Name != "expected_unit_price" || inputs[1].Attribute != "sales.order_line.unit_price" || !inputs[1].Expected {
		t.Fatalf("second binding=%#v, want expected_unit_price -> sales.order_line.unit_price marked expected", inputs[1])
	}
}
