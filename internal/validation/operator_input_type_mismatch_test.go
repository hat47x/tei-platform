package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// A rule's subject supplies its operator's first input. An attribute of the
// wrong type is refused here, because the reader refuses it and the whole read
// then fails: measured, a `truth` operator over a `std.date` attribute passed
// validate and then failed the read with VIEW_EXECUTION_FAILED ("... is declared
// as a calendar date, which is not read as truth") (#4359).
//
// The expectation is written from that reader's own guard, not from this
// change: the readers of a truth, a text and a value of any type read every
// attribute that is not a calendar date, and the day reader reads only an
// attribute declared as a calendar date.
func validateInputTypeWorld(attribute map[core.CanonicalID]core.CanonicalID, input semantic.OperatorInput) ir.World {
	dataAttrs := []semantic.Attribute{}
	for id, typeRef := range attribute {
		dataAttrs = append(dataAttrs, semantic.Attribute{ID: id, Symbol: "probe", TypeRef: typeRef})
	}
	return ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Types: []semantic.Type{
			{ID: "std.money", Symbol: "money", Kind: semantic.TypePrimitive},
			{ID: "std.date", Symbol: "date", Kind: semantic.TypePrimitive},
			{ID: "std.code", Symbol: "code", Kind: semantic.TypePrimitive},
		},
		Data: []semantic.Data{{
			ID: "sales.order_line", Symbol: "order_line", Attributes: dataAttrs,
		}},
		Operators: []semantic.Operator{{
			ID: "sales.probe", Symbol: "probe", Input: input, InputName: "value",
		}},
		Validations: []semantic.Validation{{
			ID: "sales.order_line.probe_rule", Kind: semantic.ValidationOperator,
			Attribute: "sales.order_line.probe", Operator: "sales.probe",
		}},
	}}}
}

func firstInputTypeMismatch(t *testing.T, world ir.World) string {
	t.Helper()
	for _, diagnostic := range validateSemanticBusinessValidations(world) {
		if diagnostic.Code == "SEMANTIC_VALIDATION_OPERATOR_INPUT_TYPE_MISMATCH" {
			return diagnostic.Message
		}
	}
	return ""
}

func TestADateInputOverAnotherTypeIsRefused(t *testing.T) {
	world := validateInputTypeWorld(map[core.CanonicalID]core.CanonicalID{
		"sales.order_line.probe": "std.money",
	}, semantic.OperatorInputDate)
	message := firstInputTypeMismatch(t, world)
	if message == "" {
		t.Fatal("a date input written over a money attribute was accepted")
	}
	if !strings.Contains(message, "std.money") || !strings.Contains(message, "date") {
		t.Fatalf("the refusal does not name both types: %s", message)
	}
}

func TestATruthTextOrAnyInputOverADateIsRefused(t *testing.T) {
	for _, input := range []semantic.OperatorInput{
		semantic.OperatorInputTruth, semantic.OperatorInputText, semantic.OperatorInputAny,
	} {
		world := validateInputTypeWorld(map[core.CanonicalID]core.CanonicalID{
			"sales.order_line.probe": "std.date",
		}, input)
		message := firstInputTypeMismatch(t, world)
		if message == "" {
			t.Fatalf("a %s input written over a date attribute was accepted", input)
		}
		if !strings.Contains(message, "std.date") {
			t.Fatalf("the refusal does not name the attribute's type for %s: %s", input, message)
		}
	}
}

// The three types the readers do not refuse stay accepted: a truth, a text and
// a value of any type are read from a money attribute, so refusing them here
// would refuse a Workspace whose read succeeds.
func TestATruthTextOrAnyInputOverAMoneyAttributeIsAccepted(t *testing.T) {
	for _, input := range []semantic.OperatorInput{
		semantic.OperatorInputTruth, semantic.OperatorInputText, semantic.OperatorInputAny,
	} {
		world := validateInputTypeWorld(map[core.CanonicalID]core.CanonicalID{
			"sales.order_line.probe": "std.money",
		}, input)
		if message := firstInputTypeMismatch(t, world); message != "" {
			t.Fatalf("a %s input over a money attribute was refused: %s", input, message)
		}
	}
}

// A day is read from an attribute declared as a calendar date, so that pair
// stays accepted.
func TestADateInputOverADateAttributeIsAccepted(t *testing.T) {
	world := validateInputTypeWorld(map[core.CanonicalID]core.CanonicalID{
		"sales.order_line.probe": "std.date",
	}, semantic.OperatorInputDate)
	if message := firstInputTypeMismatch(t, world); message != "" {
		t.Fatalf("a date input over a date attribute was refused: %s", message)
	}
}
