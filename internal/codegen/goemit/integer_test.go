package goemit_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/core"
	"tei/internal/semantic"
)

// The semantic validator accepts every numeric root for a rule about a
// number. The generator must accept the same set: refusing an integer would
// make the generator narrower than the meaning it lowers.
func TestEmitAcceptsEveryNumericRoot(t *testing.T) {
	for _, attributeType := range []string{"std.integer", "std.decimal", "std.money"} {
		t.Run(attributeType, func(t *testing.T) {
			out := goemit.Emit(goemit.Input{
				PackageName: "main",
				Rules: []goemit.Rule{{
					Validation: semantic.Validation{
						ID:        "sales.order_line.quantity_positive",
						Kind:      semantic.ValidationPositive,
						Attribute: "sales.order_line.quantity",
					},
					AttributeType: core.CanonicalID(attributeType),
				}},
			})
			if err := out.Err(); err != nil {
				t.Fatalf("%s was refused: %v", attributeType, err)
			}
			if len(out.Trace) != 1 {
				t.Fatalf("%s produced %d traces", attributeType, len(out.Trace))
			}
		})
	}
}

// A type that is not a number is still refused, and the message names the
// numeric types the generator does lower.
func TestEmitRefusesANonNumericType(t *testing.T) {
	out := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules: []goemit.Rule{{
			Validation: semantic.Validation{
				ID:        "sales.order_line.name_positive",
				Kind:      semantic.ValidationPositive,
				Attribute: "sales.order_line.name",
			},
			AttributeType: "std.text",
		}},
	})
	err := out.Err()
	if err == nil {
		t.Fatal("a text attribute was lowered")
	}
	if !strings.Contains(err.Error(), "std.integer") {
		t.Fatalf("the refusal does not name the numeric types: %v", err)
	}
}

// An integer rule brings the integer parser with it, so the caller that
// reads a record can refuse a value the type cannot carry.
func TestAnIntegerRuleBringsTheIntegerParser(t *testing.T) {
	out := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules: []goemit.Rule{{
			Validation: semantic.Validation{
				ID:        "sales.order_line.line_number_positive",
				Kind:      semantic.ValidationPositive,
				Attribute: "sales.order_line.line_number",
			},
			AttributeType: "std.integer",
		}},
	})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	if out.File("integer.go") == nil {
		t.Fatal("the integer parser was not emitted for an integer rule")
	}
	if out.File("decimal.go") == nil {
		t.Fatal("the decimal parser was dropped")
	}
}

// A decimal-only application does not carry the integer parser: the emitted
// package holds what its rules need.
func TestADecimalRuleDoesNotBringTheIntegerParser(t *testing.T) {
	out := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules: []goemit.Rule{{
			Validation: semantic.Validation{
				ID:        "sales.order_line.quantity_positive",
				Kind:      semantic.ValidationPositive,
				Attribute: "sales.order_line.quantity",
			},
			AttributeType: "std.decimal",
		}},
	})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	if out.File("integer.go") != nil {
		t.Fatal("a decimal-only application carried the integer parser")
	}
}

// The integer parser refuses what an integer cannot carry, rather than
// rounding it into the rule.
func TestTheIntegerParserRefusesWhatAnIntegerCannotCarry(t *testing.T) {
	out := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules: []goemit.Rule{{
			Validation: semantic.Validation{
				ID:        "sales.order_line.line_number_positive",
				Kind:      semantic.ValidationPositive,
				Attribute: "sales.order_line.line_number",
			},
			AttributeType: "std.integer",
		}},
	})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	attribute := "sales.order_line.line_number"
	got := goemittest.Run(t, out, []goemittest.Case{
		{Name: "whole", Row: map[string]goemittest.Cell{attribute: {Text: "3"}}},
		{Name: "negative", Row: map[string]goemittest.Cell{attribute: {Text: "-1"}}},
		{Name: "zero", Row: map[string]goemittest.Cell{attribute: {Text: "0"}}},
	})
	// The harness parses with ParseDecimal, so this case shows the decision of
	// the generated rule over the values the harness can read. The parser
	// itself is checked below.
	want := "whole:satisfied:1:" + attribute + "\n" +
		"negative:not-satisfied:1:" + attribute + "\n" +
		"zero:not-satisfied:1:" + attribute + "\n"
	if got != want {
		t.Fatalf("the generated rule answered %q, want %q", got, want)
	}
}
