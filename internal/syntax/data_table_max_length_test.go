package syntax

import "testing"

// A max-length cell is a positive whole number or empty ("not stated"); nothing
// else is read as a width (#1935).
func TestDataTableMaxLengthCell(t *testing.T) {
	parse := func(cell string) (DataTableAuthoring, error) {
		return ParseDataTable(MarkdownTable{
			Words:  []MarkdownCell{{Text: "data"}, {Text: "Order"}, {Text: "in"}, {Text: "sales"}},
			Header: []MarkdownCell{{Text: "attribute"}, {Text: "type"}, {Text: "max-length"}},
			Rows:   [][]MarkdownCell{{{Text: "code"}, {Text: "std.text"}, {Text: cell}}},
		})
	}
	got, err := parse("20")
	if err != nil || got.Value.Attributes[0].MaxLength == nil || *got.Value.Attributes[0].MaxLength != 20 {
		t.Fatalf("20 was not read: %+v %v", got.Value.Attributes, err)
	}
	got, err = parse("")
	if err != nil || got.Value.Attributes[0].MaxLength != nil {
		t.Fatalf("an empty cell must state nothing: %v", err)
	}
	for _, bad := range []string{"0", "-1", "2.5", "many"} {
		if _, err := parse(bad); err == nil {
			t.Errorf("max-length %q was accepted", bad)
		}
	}
}
