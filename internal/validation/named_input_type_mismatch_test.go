package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// A rule's named inputs read columns of the record, so an input of a kind that
// column cannot supply fails the whole read. Measured on main 3d269e59b9: a
// `number` input assigned a `std.code` column, and a `truth` input assigned a
// `std.date` column, both passed validate and then failed the read with
// VIEW_EXECUTION_FAILED (#4359).
//
// The expectations are written from the readers' own guards: the day reader
// reads only a calendar date, the truth, text and any readers read any
// attribute that is not a calendar date, and the number reader reads only a
// number.
func namedInputWorld(attributeType core.CanonicalID, inputs []semantic.OperatorInputDeclaration, assignment string) ir.World {
	// The subject's own type is chosen so its own check passes, and the only
	// mismatch left is the named input's column.
	subjectType := core.CanonicalID("std.money")
	switch inputs[0].Type {
	case semantic.OperatorInputDate:
		subjectType = core.CanonicalID("std.date")
	case semantic.OperatorInputTruth:
		subjectType = core.CanonicalID("std.money") // a truth is read from any non-date attribute
	}
	return ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Types: []semantic.Type{
			{ID: "std.money", Symbol: "money", Kind: semantic.TypePrimitive},
			{ID: "std.date", Symbol: "date", Kind: semantic.TypePrimitive},
			{ID: "std.code", Symbol: "code", Kind: semantic.TypePrimitive},
		},
		Data: []semantic.Data{{
			ID: "sales.order_line", Symbol: "order_line",
			Attributes: []semantic.Attribute{
				{ID: "sales.order_line.probe", Symbol: "probe", TypeRef: subjectType},
				{ID: "sales.order_line.other", Symbol: "other", TypeRef: attributeType},
			},
		}},
		Operators: []semantic.Operator{{
			ID: "sales.two", Symbol: "two", Input: inputs[0].Type, InputName: inputs[0].Name,
			Inputs: inputs,
		}},
		Validations: []semantic.Validation{{
			ID: "sales.order_line.probe_rule", Kind: semantic.ValidationOperator,
			Attribute: "sales.order_line.probe", Operator: "sales.two",
			Inputs: []semantic.ValidationInputAssignment{{Name: "other", Value: assignment}},
		}},
	}}}
}

func codesOf(world ir.World) map[string]string {
	out := map[string]string{}
	for _, diagnostic := range validateSemanticBusinessValidations(world) {
		out[diagnostic.Code] = diagnostic.Message
	}
	return out
}

func TestANumberInputAssignedACodeColumnIsRefused(t *testing.T) {
	world := namedInputWorld("std.code", []semantic.OperatorInputDeclaration{
		{Name: "value", Type: semantic.OperatorInputNumber},
		{Name: "other", Type: semantic.OperatorInputNumber},
	}, "sales.order_line.other")
	codes := codesOf(world)
	message, ok := codes["SEMANTIC_VALIDATION_OPERATOR_INPUT_REQUIRES_NUMERIC_ATTRIBUTE"]
	if !ok {
		t.Fatalf("a number input over a code column was accepted: %v", codes)
	}
	if !strings.Contains(message, "std.code") {
		t.Fatalf("the refusal does not name the column's type: %s", message)
	}
}

func TestATruthInputAssignedADateColumnIsRefused(t *testing.T) {
	world := namedInputWorld("std.date", []semantic.OperatorInputDeclaration{
		// The subject's own input is a truth over a money column, which the
		// readers accept, so the only mismatch is the named input's column.
		{Name: "value", Type: semantic.OperatorInputTruth},
		{Name: "other", Type: semantic.OperatorInputTruth},
	}, "sales.order_line.other")
	codes := codesOf(world)
	if _, ok := codes["SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH"]; !ok {
		t.Fatalf("a truth input over a date column was accepted: %v", codes)
	}
}

func TestADateInputAssignedACodeColumnIsRefused(t *testing.T) {
	world := namedInputWorld("std.code", []semantic.OperatorInputDeclaration{
		{Name: "value", Type: semantic.OperatorInputDate},
		{Name: "other", Type: semantic.OperatorInputDate},
	}, "sales.order_line.other")
	codes := codesOf(world)
	if _, ok := codes["SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH"]; !ok {
		t.Fatalf("a date input over a code column was accepted: %v", codes)
	}
}

// A truth input over a money column is read by its reader, so validate must not
// refuse the pair.
func TestATruthInputAssignedAMoneyColumnIsAccepted(t *testing.T) {
	world := namedInputWorld("std.money", []semantic.OperatorInputDeclaration{
		{Name: "value", Type: semantic.OperatorInputTruth},
		{Name: "other", Type: semantic.OperatorInputTruth},
	}, "sales.order_line.other")
	if message, ok := codesOf(world)["SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH"]; ok {
		t.Fatalf("a truth input over a money column was refused: %s", message)
	}
}

// A date input over a date column is the pair the day reader reads.
func TestADateInputAssignedADateColumnIsAccepted(t *testing.T) {
	world := namedInputWorld("std.date", []semantic.OperatorInputDeclaration{
		{Name: "value", Type: semantic.OperatorInputDate},
		{Name: "other", Type: semantic.OperatorInputDate},
	}, "sales.order_line.other")
	if message, ok := codesOf(world)["SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH"]; ok {
		t.Fatalf("a date input over a date column was refused: %s", message)
	}
}
