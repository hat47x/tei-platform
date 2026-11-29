package validationeval_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// absentValueSource reads the subject's text and reports, for the other
// attribute, the state this test asks for, so the typed absent reader can be
// exercised for a value the record certainly does not hold and for one nobody
// read.
type absentValueSource struct {
	subject validationeval.TextReading
	other   validationeval.TextReading
}

func (s absentValueSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{State: validationeval.ValueNotFetched}, nil
}

func (s absentValueSource) ReadRelationKeys(_, _ core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func (s absentValueSource) ReadText(attribute core.CanonicalID) (validationeval.TextReading, error) {
	if attribute == "sales.order_line.note" {
		return s.other, nil
	}
	return s.subject, nil
}

func (s absentValueSource) ReadDate(core.CanonicalID) (validationeval.DateReading, error) {
	return validationeval.DateReading{State: validationeval.ValuePresent}, nil
}

// ReadAttempt states one attempt for every attribute: the subject and the
// assigned input come from the same snapshot, which is what a single decision
// needs (decision section 14.2).
func (s absentValueSource) ReadAttempt(core.CanonicalID) (string, bool) {
	return "one-snapshot", true
}

// TestATypedAbsentValueIsReadUnderTheMapping pins decision section 8.7: a typed
// input the record certainly holds no value for is read under the mapping the
// declaration names, through OperatorImplementation.AbsentValue, and the value
// it returns carries the type the mapping means. A mapping nobody can read
// leaves the rule undecided rather than reading the absence as the zero of the
// type.
func TestATypedAbsentValueIsReadUnderTheMapping(t *testing.T) {
	absentText := "unknown"
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.code_known",
		Input:    semantic.OperatorInputText,
		Values: func(values map[string]semantic.OperatorValue) (bool, error) {
			return values["other"].Text != nil && *values["other"].Text == absentText, nil
		},
		AbsentValue: func(mapping string) (*semantic.OperatorValue, bool) {
			if mapping != "unknown" {
				return nil, false
			}
			text := absentText
			return &semantic.OperatorValue{Text: &text}, true
		},
	}
	contract := semantic.Operator{
		ID: "sales.code_known", Symbol: "code_known",
		Input: semantic.OperatorInputText, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText, AbsentAs: "unknown"},
		},
	}
	rule := semantic.Validation{
		ID: "sales.order_line.code_is_known", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.item_code", Operator: "sales.code_known",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order_line.note", AbsentAs: "unknown"},
		},
	}
	decision, err := validationeval.Decide(rule, absentValueSource{
		subject: validationeval.TextReading{State: validationeval.ValuePresent, Value: "A-100"},
		other:   validationeval.TextReading{State: validationeval.ValueNull},
	}, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("result=%q, undecided=%+v; want satisfied from the mapped text", decision.Result, decision.Undecided)
	}
}

// A mapping the implementation cannot read leaves the rule undecided with the
// record's own reason, rather than reading the absence as an empty text.
func TestATypedAbsentMappingNobodyReadsStaysUndecided(t *testing.T) {
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.code_known",
		Input:    semantic.OperatorInputText,
		Values: func(values map[string]semantic.OperatorValue) (bool, error) {
			return true, nil
		},
		AbsentValue: func(mapping string) (*semantic.OperatorValue, bool) {
			return nil, false
		},
	}
	contract := semantic.Operator{
		ID: "sales.code_known", Symbol: "code_known",
		Input: semantic.OperatorInputText, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText},
		},
	}
	rule := semantic.Validation{
		ID: "sales.order_line.code_is_known", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.item_code", Operator: "sales.code_known",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order_line.note", AbsentAs: "unknown"},
		},
	}
	decision, err := validationeval.Decide(rule, absentValueSource{
		subject: validationeval.TextReading{State: validationeval.ValuePresent, Value: "A-100"},
		other:   validationeval.TextReading{State: validationeval.ValueNull},
	}, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	if decision.Result != "" {
		t.Fatalf("result=%q, want no result", decision.Result)
	}
	if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNull {
		t.Fatalf("undecided=%+v, want reason %q", decision.Undecided, validationeval.UndecidedValueNull)
	}
}

// A value nobody read is never read under a mapping: section 5 keeps "no value"
// and "not read" apart, and a mapping makes a value only out of the first.
func TestATypedAbsentValueIsNotAppliedToAValueNobodyRead(t *testing.T) {
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.code_known",
		Input:    semantic.OperatorInputText,
		Values: func(values map[string]semantic.OperatorValue) (bool, error) {
			return true, nil
		},
		AbsentValue: func(mapping string) (*semantic.OperatorValue, bool) {
			text := "unknown"
			return &semantic.OperatorValue{Text: &text}, true
		},
	}
	contract := semantic.Operator{
		ID: "sales.code_known", Symbol: "code_known",
		Input: semantic.OperatorInputText, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText},
		},
	}
	rule := semantic.Validation{
		ID: "sales.order_line.code_is_known", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.item_code", Operator: "sales.code_known",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order_line.note", AbsentAs: "unknown"},
		},
	}
	decision, err := validationeval.Decide(rule, absentValueSource{
		subject: validationeval.TextReading{State: validationeval.ValuePresent, Value: "A-100"},
		other:   validationeval.TextReading{State: validationeval.ValueNotFetched},
	}, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	if decision.Result != "" {
		t.Fatalf("result=%q, want no result", decision.Result)
	}
	if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("undecided=%+v, want reason %q", decision.Undecided, validationeval.UndecidedValueNotFetched)
	}
}
