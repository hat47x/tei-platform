package goemit_test

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/semantic"
)

func atLeastInput() goemit.Rule {
	const operator = "stock.at_least_reserved"
	const floor = "stock.stock_item.reserved"
	return goemit.Rule{
		Validation: semantic.Validation{
			ID: "stock.stock_item.on_hand_at_least_reserved", Kind: semantic.ValidationOperator,
			Attribute: "stock.stock_item.on_hand", Operator: operator,
			Inputs: []semantic.ValidationInputAssignment{{Name: "floor", Value: floor}},
		},
		AttributeType: "std.decimal",
		AtLeast: &goemit.AtLeastBinding{
			Operator: semantic.Operator{
				ID: operator, Input: semantic.OperatorInputNumber,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputNumber},
					{Name: "floor", Type: semantic.OperatorInputNumber},
				},
			},
			Implementation: "tei.number.at-least", FloorAttribute: floor, FloorAttributeType: "std.integer",
		},
	}
}

func TestEmitAtLeast(t *testing.T) {
	rule := atLeastInput()
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	const file = "on_hand_at_least_reserved_at_least.go"
	if len(out.Trace) != 1 || out.Trace[0].File != file ||
		out.Trace[0].AtLeastFloor != rule.AtLeast.FloorAttribute || out.Trace[0].Parameter != "read" {
		t.Fatalf("unexpected trace: %+v", out.Trace)
	}
	lines, err := out.TraceLines(goemit.Writer)
	if err != nil || len(lines) != 2 ||
		lines[0].Role != "decision" || lines[0].Symbol != out.Trace[0].Decision ||
		lines[1].Role != "check" || lines[1].Symbol != out.Trace[0].Check {
		t.Fatalf("unexpected trace lines: %+v (%v)", lines, err)
	}
	source := out.File(file)
	if formatted, err := format.Source(source); err != nil || !bytes.Equal(source, formatted) {
		t.Fatalf("invalid or unformatted Go: %s (%v)", source, err)
	}
	for _, id := range []string{string(rule.Validation.ID), string(rule.Validation.Attribute), string(rule.AtLeast.FloorAttribute)} {
		if !strings.Contains(string(source), id) {
			t.Errorf("generated comment omits %s", id)
		}
	}
	if out.File("integer.go") == nil {
		t.Fatal("integer floor did not emit the integer parser")
	}
	files := goemittest.Files(out)
	files["at_least_test.go"] = fmt.Appendf(nil, `package generated
import ("math/big"; "testing")
func TestAtLeastNil(t *testing.T) {
	n := big.NewRat(1, 1)
	if %[1]s(nil, n) != Undecided || %[1]s(n, nil) != Undecided {
		t.Fatal("a missing operand must be undecided")
	}
}
`, out.Trace[0].Check)
	goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
}

func TestEmitRefusesInvalidAtLeast(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*goemit.Rule)
	}{
		{"wrong implementation", func(r *goemit.Rule) { r.AtLeast.Implementation = "tei.number.every-at-least" }},
		{"wrong operator", func(r *goemit.Rule) { r.AtLeast.Operator.ID = "stock.other" }},
		{"missing floor", func(r *goemit.Rule) { r.Validation.Inputs = nil }},
		{"wrong floor", func(r *goemit.Rule) { r.Validation.Inputs[0].Value = "stock.stock_item.other" }},
		{"explicit value", func(r *goemit.Rule) {
			r.Validation.Inputs = append(r.Validation.Inputs, semantic.ValidationInputAssignment{Name: "value", Value: string(r.Validation.Attribute)})
		}},
		{"floor assignment mapping", func(r *goemit.Rule) { r.Validation.Inputs[0].AbsentAs = "zero" }},
		{"floor declaration mapping", func(r *goemit.Rule) { r.AtLeast.Operator.Inputs[1].AbsentAs = "zero" }},
		{"wrong signature order", func(r *goemit.Rule) {
			in := r.AtLeast.Operator.Inputs
			in[0], in[1] = in[1], in[0]
		}},
		{"row input", func(r *goemit.Rule) { r.AtLeast.Operator.Inputs[1].OfEachRow = true }},
		{"relation rule", func(r *goemit.Rule) { r.Validation.Relation = "stock.ledger.items" }},
		{"non-numeric value", func(r *goemit.Rule) { r.AttributeType = "std.text" }},
		{"non-numeric floor", func(r *goemit.Rule) { r.AtLeast.FloorAttributeType = "std.text" }},
		{"control character", func(r *goemit.Rule) { r.Validation.Attribute += "\n" }},
		{"within binding", func(r *goemit.Rule) { r.Within = &goemit.WithinBinding{} }},
		{"presence binding", func(r *goemit.Rule) { r.Presence = &goemit.PresenceBinding{} }},
		{"non-negative binding", func(r *goemit.Rule) { r.NonNegative = true }},
		{"at-most binding", func(r *goemit.Rule) { r.AtMost = &goemit.AtMostBinding{} }},
		{"non-operator rule", func(r *goemit.Rule) { r.Validation.Kind = semantic.ValidationPositive }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := atLeastInput()
			tc.edit(&rule)
			out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
			if len(out.Diagnostics) != 1 || out.Diagnostics[0].Code != goemit.CodeInvalidRuleShape ||
				len(out.Files) != 0 || len(out.Trace) != 0 {
				t.Fatalf("expected invalid rule shape and no output, got %+v", out)
			}
		})
	}
}
