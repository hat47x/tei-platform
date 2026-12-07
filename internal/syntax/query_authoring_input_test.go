package syntax_test

import (
	"testing"

	"tei/internal/syntax"
)

func TestParseQueryAuthoringInputs(t *testing.T) {
	src := `query order_entry.recent_orders {
    input status std.code
    datasource sales
    sql postgres file "recent_orders.sql"
}`
	got, err := syntax.NewParser(src).ParseQueryAuthoring("order_entry")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Value.Inputs) != 1 || got.Value.Inputs[0].Name != "status" || got.Value.Inputs[0].Type != "std.code" {
		t.Fatalf("inputs=%#v", got.Value.Inputs)
	}
	if got.Value.Inputs[0].Optional {
		t.Fatalf("a plain input is read as optional: %#v", got.Value.Inputs[0])
	}
}

func TestParseQueryAuthoringOptionalInput(t *testing.T) {
	src := `query shop_catalog.catalog {
    input category std.identifier optional
    datasource shop
    sql postgres file "catalog.sql"
}`
	got, err := syntax.NewParser(src).ParseQueryAuthoring("shop_catalog")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Value.Inputs) != 1 {
		t.Fatalf("inputs=%#v", got.Value.Inputs)
	}
	input := got.Value.Inputs[0]
	if input.Name != "category" || input.Type != "std.identifier" {
		t.Fatalf("input=%#v", input)
	}
	if !input.Optional {
		t.Fatalf("an input written `optional` is not read as optional: %#v", input)
	}
}

func TestParseQueryAuthoringMixedInputs(t *testing.T) {
	src := `query shop_catalog.catalog {
    input category std.identifier optional
    input listed_only std.boolean
    datasource shop
    sql postgres file "catalog.sql"
}`
	got, err := syntax.NewParser(src).ParseQueryAuthoring("shop_catalog")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Value.Inputs) != 2 {
		t.Fatalf("inputs=%#v", got.Value.Inputs)
	}
	if !got.Value.Inputs[0].Optional {
		t.Fatalf("the first input should be optional: %#v", got.Value.Inputs[0])
	}
	if got.Value.Inputs[1].Optional {
		t.Fatalf("the second input should be required: %#v", got.Value.Inputs[1])
	}
}

func TestParseQueryAuthoringOptionalNeedsTypeBeforeIt(t *testing.T) {
	// `optional` is a marker after the type, not a type of its own: an input
	// line that names only `optional` is refused rather than accepted with an
	// empty type.
	src := `query shop_catalog.catalog {
    input category optional
    datasource shop
    sql postgres file "catalog.sql"
}`
	if _, err := syntax.NewParser(src).ParseQueryAuthoring("shop_catalog"); err == nil {
		t.Fatal("an input line without a type was accepted")
	}
}
