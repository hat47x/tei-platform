package validationeval_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// `plan/NOW.md` road item 5 and decision section 8.7: a typed input may declare
// `absent as <name>`, and the implementation that declared the name reads it.
// The name states the type as well as the value, so an implementation that names
// another type than the input's declaration cannot answer for it.
//
// The expectations below are written from section 8.7 and from section 5's
// table: a mapping applies only to a value the record certainly does not hold,
// and a value nobody read is never rewritten.

// twoTextSource answers the subject's text and the assigned column's state
// separately, so a test can say the assigned column certainly holds no value
// while the subject holds one.
type twoTextSource struct {
	subject   string
	other     validationeval.ValueState
	otherText string
}

func (s twoTextSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{State: validationeval.ValueNotFetched}, nil
}

func (s twoTextSource) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func (s twoTextSource) ReadAttempt(core.CanonicalID) (string, bool) { return "one-read", true }

func (s twoTextSource) ReadText(attribute core.CanonicalID) (validationeval.TextReading, error) {
	if attribute == "sales.order_line.other_code" {
		if s.other != validationeval.ValuePresent {
			return validationeval.TextReading{State: s.other}, nil
		}
		return validationeval.TextReading{State: validationeval.ValuePresent, Value: s.otherText}, nil
	}
	return validationeval.TextReading{State: validationeval.ValuePresent, Value: s.subject}, nil
}

// textSameAs is the shipped implementation of "the two texts are the same",
// with the `empty` absent mapping (decision section 8.7).
func textSameAs(t *testing.T) validationeval.OperatorImplementation {
	t.Helper()
	for _, implementation := range validationeval.BuiltinImplementations() {
		if implementation.ID != "tei.text.same-as" {
			continue
		}
		if implementation.AbsentValue == nil {
			t.Fatal("tei.text.same-as states no absent mapping, so a typed absence cannot be read")
		}
		return validationeval.OperatorImplementation{
			Operator:    "sales.same_text",
			Input:       semantic.OperatorInputText,
			Values:      implementation.Values,
			AbsentValue: implementation.AbsentValue,
		}
	}
	t.Fatal("tei.text.same-as is not a shipped implementation")
	return validationeval.OperatorImplementation{}
}

func textSameAsContract(mapping string) semantic.Operator {
	return semantic.Operator{
		ID: "sales.same_text", Symbol: "same_text",
		Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText, AbsentAs: mapping},
		},
	}
}

func textSameAsRule(mapping string) semantic.Validation {
	return semantic.Validation{
		ID: "sales.order_line.code_same", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.item_code", Operator: "sales.same_text",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order_line.other_code", AbsentAs: mapping},
		},
	}
}

func decideTextSame(t *testing.T, source twoTextSource) validationeval.Decision {
	t.Helper()
	decision, err := validationeval.Decide(textSameAsRule("empty"), source, validationeval.Operators{
		Declared:        []semantic.Operator{textSameAsContract("empty")},
		Implementations: []validationeval.OperatorImplementation{textSameAs(t)},
	})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	return decision
}

// A record that certainly holds no text is read as the empty text under the
// `empty` mapping, so the comparison is decided rather than left undecided.
func TestATextAbsentMappingIsReadAsTheEmptyText(t *testing.T) {
	// The subject holds "A-100" and the assigned column holds no value: the
	// mapping reads it as the empty text, which is not "A-100", so the rule is
	// decided (not satisfied) instead of undecided.
	decision := decideTextSame(t, twoTextSource{subject: "A-100", other: validationeval.ValueNull})
	if decision.Result != validationeval.ResultNotSatisfied {
		t.Fatalf("decision=%+v, want not-satisfied from the empty text", decision)
	}
	if decision.Undecided != nil {
		t.Fatalf("the mapping did not apply: %v", decision.Undecided)
	}
}

// The mapping does not rewrite a value nobody read: an unread column stays
// undecided with the reader's own reason (section 5).
func TestAnUnreadTextIsNotReadAsTheAbsentMapping(t *testing.T) {
	decision := decideTextSame(t, twoTextSource{subject: "A-100", other: validationeval.ValueNotFetched})
	if decision.Result != "" || decision.Undecided == nil ||
		decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("decision=%+v, want undecided value-not-fetched", decision)
	}
}

// A record that holds a text is read as that text, not as the mapping.
func TestAPresentTextIsNotReplacedByTheMapping(t *testing.T) {
	decision := decideTextSame(t, twoTextSource{
		subject: "A-100", other: validationeval.ValuePresent, otherText: "A-100",
	})
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("decision=%+v, want satisfied from the equal texts", decision)
	}
}

// A mapping name the implementation does not state leaves the absence undecided:
// the rule asked for a reading the implementation never declared, and the
// absence is not read as a value neither of them wrote.
func TestANameTheImplementationDoesNotStateLeavesTheAbsenceUndecided(t *testing.T) {
	contract := textSameAsContract("missing")
	rule := textSameAsRule("missing")
	implementation := textSameAs(t)
	decision, err := validationeval.Decide(rule, twoTextSource{subject: "A-100", other: validationeval.ValueNull},
		validationeval.Operators{
			Declared:        []semantic.Operator{contract},
			Implementations: []validationeval.OperatorImplementation{implementation},
		})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if decision.Result != "" || decision.Undecided == nil ||
		decision.Undecided.Reason != validationeval.UndecidedValueNull {
		t.Fatalf("decision=%+v, want undecided value-null", decision)
	}
}

// An implementation that answers the name with a value of another type than the
// input's declaration is refused: reading an `empty` text as a day would answer
// a question about a value the record never held.
func TestAMappingOfAnotherTypeIsRefused(t *testing.T) {
	contract := textSameAsContract("empty")
	rule := textSameAsRule("empty")
	implementation := textSameAs(t)
	implementation.AbsentValue = func(string) (*semantic.OperatorValue, bool) {
		day, err := semantic.ParseCalendarDate("2026-04-01")
		if err != nil {
			return nil, false
		}
		return &semantic.OperatorValue{Date: &day}, true
	}
	_, err := validationeval.Decide(rule, twoTextSource{subject: "A-100", other: validationeval.ValueNull},
		validationeval.Operators{
			Declared:        []semantic.Operator{contract},
			Implementations: []validationeval.OperatorImplementation{implementation},
		})
	if err == nil {
		t.Fatal("a day was handed to a text input as its absent value")
	}
	if !strings.Contains(err.Error(), "declared as text") {
		t.Fatalf("the refusal is not the evaluator's type check: %v", err)
	}
}
