package validationeval_test

import (
	"math/big"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Decision section 8.7: a value-absent mapping (`absent as <name>`) is read by
// the implementation that decides the input, and the mapping also decides the
// type of the value it names. The evaluator asks the implementation only for an
// input that certainly held no value; a value nobody read keeps its own reason.
//
// The expectations come from that decision, not from the code.
func TestATypedAbsentMappingIsReadByTheImplementation(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.same_text", Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText, AbsentAs: "empty"},
		},
		AbsentAs: "empty",
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.same_text",
		Input:    semantic.OperatorInputText,
		Values: func(values map[string]semantic.OperatorValue) (bool, error) {
			value, other := values["value"], values["other"]
			if value.Text == nil || other.Text == nil {
				return false, nil
			}
			return *value.Text == *other.Text, nil
		},
		AbsentValue: func(mapping string) (*semantic.OperatorValue, bool) {
			if mapping != "empty" {
				return nil, false
			}
			empty := ""
			return &semantic.OperatorValue{Text: &empty}, true
		},
	}
	rule := semantic.Validation{
		ID: "sales.order.code_is_empty", Kind: semantic.ValidationOperator,
		Attribute: "sales.order.external_id", Operator: "sales.same_text",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order.backup_code", AbsentAs: "empty"},
		},
	}
	operators := validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	}

	// The backup code holds the empty text and the subject holds the empty text,
	// so the rule holds. The value is read through the mapping, not left undecided.
	decision, err := validationeval.Decide(rule, textPairSource{subject: "", other: textEmpty}, operators)
	if err != nil {
		t.Fatalf("a declared mapping was refused: %v", err)
	}
	if decision.Undecided != nil {
		t.Fatalf("a certainly absent value stayed undecided: %q", decision.Undecided.Reason)
	}
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("result=%q, want satisfied: the mapping names the empty text", decision.Result)
	}

	// A value nobody read is not absent, so the mapping is not applied and the
	// reason stays its own.
	decision, err = validationeval.Decide(rule, textPairSource{subject: "", other: textNotFetched}, operators)
	if err != nil {
		t.Fatalf("a declared mapping was refused: %v", err)
	}
	if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("an unread value was read under the mapping: %+v", decision)
	}
}

// A mapping whose type is not the input's type is refused rather than handed to
// the implementation: the mapping names a value of the input's kind.
func TestATypedAbsentMappingOfAnotherTypeIsRefused(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.same_text", Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText, AbsentAs: "zero"},
		},
	}
	zero := new(big.Rat)
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.same_text",
		Input:    semantic.OperatorInputText,
		Values: func(map[string]semantic.OperatorValue) (bool, error) {
			t.Fatal("an implementation was asked about a mapping of another type")
			return false, nil
		},
		AbsentValue: func(mapping string) (*semantic.OperatorValue, bool) {
			if mapping != "zero" {
				return nil, false
			}
			return &semantic.OperatorValue{Number: zero}, true
		},
	}
	rule := semantic.Validation{
		ID: "sales.order.code_is_zero", Kind: semantic.ValidationOperator,
		Attribute: "sales.order.external_id", Operator: "sales.same_text",
		Relation: "sales.order.backup",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order.backup_code", AbsentAs: "zero"},
		},
	}
	_, err := validationeval.Decide(rule, textPairSource{subject: "", other: textEmpty},
		validationeval.Operators{Declared: []semantic.Operator{contract},
			Implementations: []validationeval.OperatorImplementation{implementation}})
	if err == nil {
		t.Fatal("a mapping naming a number for a text input was accepted")
	}
}

const (
	textEmpty      = "empty"
	textNotFetched = "not-fetched"
)

// textPairSource reports a text for the subject and the second attribute. The
// second reading is the state this test asks about.
type textPairSource struct {
	subject string
	other   string
}

func (s textPairSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, nil
}

func (s textPairSource) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func (s textPairSource) ReadAttempt(core.CanonicalID) (string, bool) { return "one-read", true }

func (s textPairSource) ReadText(attribute core.CanonicalID) (validationeval.TextReading, error) {
	if attribute == "sales.order.backup_code" {
		switch s.other {
		case textEmpty:
			// The record holds no text. The mapping the declaration states is
			// what turns this into the empty text; the reader reports only that
			// nothing is there.
			return validationeval.TextReading{State: validationeval.ValueNull}, nil
		case textNotFetched:
			return validationeval.TextReading{State: validationeval.ValueNotFetched}, nil
		}
		return validationeval.TextReading{}, nil
	}
	text := s.subject
	return validationeval.TextReading{State: validationeval.ValuePresent, Value: text}, nil
}
