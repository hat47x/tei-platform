package validationeval_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Section 8.7 fixes how a value-absent mapping declared on a typed input is
// handed to the implementation: the implementation that declared the name is the
// one that knows which type the name denotes, so it answers with a
// semantic.OperatorValue, not a number. The evaluator asks it only when the
// record holds no value, never when a value was not read.
//
// The expectations are read from that rule, not from the code: a deadline with no
// day is read as the day the implementation names, and a day that was not read
// keeps its own reason.
func notBeforeWithTypedAbsence(names map[string]semantic.CalendarDate) validationeval.OperatorImplementation {
	implementation := notBefore()
	implementation.AbsentValue = func(mapping string) (*semantic.OperatorValue, bool) {
		day, ok := names[mapping]
		if !ok {
			return nil, false
		}
		return &semantic.OperatorValue{Date: &day}, true
	}
	return implementation
}

func decideWithMapping(t *testing.T, rule semantic.Validation, shipped, deadline validationeval.DateReading, implementation validationeval.OperatorImplementation) validationeval.Decision {
	t.Helper()
	source := &dayOperatorSource{
		readings: map[string]validationeval.DateReading{
			"sales.order_line.shipped_at":  shipped,
			"sales.order_line.deadline_at": deadline,
		},
		attempts: map[string]string{
			"sales.order_line.shipped_at":  "read-1",
			"sales.order_line.deadline_at": "read-1",
		},
	}
	decision, err := validationeval.Decide(rule, source, validationeval.Operators{
		Declared:        []semantic.Operator{notBeforeContract()},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	return decision
}

// A deadline with no day, read under the mapping the rule named, is the day the
// implementation states: 2026-04-10 is not before 2026-04-05, so the rule holds.
func TestATypedAbsentMappingIsReadAsTheValueTheImplementationNames(t *testing.T) {
	rule := notBeforeRule()
	rule.Inputs = []semantic.ValidationInputAssignment{
		{Name: "deadline", Value: "sales.order_line.deadline_at", AbsentAs: "open"},
	}
	decision := decideWithMapping(t, rule,
		validationeval.DateReading{State: validationeval.ValuePresent, Value: day(2026, 4, 10)},
		validationeval.DateReading{State: validationeval.ValueNull},
		notBeforeWithTypedAbsence(map[string]semantic.CalendarDate{"open": day(2026, 4, 5)}))
	if decision.Result != validationeval.ResultSatisfied || decision.Undecided != nil {
		t.Fatalf("decision=%+v, want satisfied from the mapped day", decision)
	}
}

// A day before the mapped deadline refutes the rule: the mapped day is a real day
// the implementation compared, not a value that made the rule hold.
func TestATypedAbsentMappingPutsTheValueIntoTheComparison(t *testing.T) {
	rule := notBeforeRule()
	rule.Inputs = []semantic.ValidationInputAssignment{
		{Name: "deadline", Value: "sales.order_line.deadline_at", AbsentAs: "open"},
	}
	decision := decideWithMapping(t, rule,
		validationeval.DateReading{State: validationeval.ValuePresent, Value: day(2026, 4, 1)},
		validationeval.DateReading{State: validationeval.ValueNull},
		notBeforeWithTypedAbsence(map[string]semantic.CalendarDate{"open": day(2026, 4, 5)}))
	if decision.Result != validationeval.ResultNotSatisfied {
		t.Fatalf("decision=%+v, want not-satisfied from the mapped day", decision)
	}
}

// An implementation that cannot read the name the rule used leaves the absence
// with its own reason: it is not read as a value nobody stated.
func TestAnUnknownTypedMappingKeepsTheAbsenceUndecided(t *testing.T) {
	rule := notBeforeRule()
	rule.Inputs = []semantic.ValidationInputAssignment{
		{Name: "deadline", Value: "sales.order_line.deadline_at", AbsentAs: "open"},
	}
	decision := decideWithMapping(t, rule,
		validationeval.DateReading{State: validationeval.ValuePresent, Value: day(2026, 4, 10)},
		validationeval.DateReading{State: validationeval.ValueNull},
		notBeforeWithTypedAbsence(map[string]semantic.CalendarDate{"zero": day(2026, 4, 5)}))
	if decision.Result != "" || decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNull {
		t.Fatalf("decision=%+v, want undecided value-null", decision)
	}
}

// A day that was not read is unknown, not absent: the mapping is not applied, so
// the reason stays the reader's own (decision section 5).
func TestATypedAbsentMappingIsNeverAppliedToAValueNotRead(t *testing.T) {
	rule := notBeforeRule()
	rule.Inputs = []semantic.ValidationInputAssignment{
		{Name: "deadline", Value: "sales.order_line.deadline_at", AbsentAs: "open"},
	}
	decision := decideWithMapping(t, rule,
		validationeval.DateReading{State: validationeval.ValuePresent, Value: day(2026, 4, 10)},
		validationeval.DateReading{State: validationeval.ValueNotFetched},
		notBeforeWithTypedAbsence(map[string]semantic.CalendarDate{"open": day(2026, 4, 5)}))
	if decision.Result != "" || decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("decision=%+v, want undecided value-not-fetched", decision)
	}
}

// The subject never carries an assignment, so its mapping is the declaration's
// (decision sections 5 and 8.7): the declaration states `absent as open` on the
// subject and the implementation's name decides the day.
func TestATypedAbsentMappingOfTheSubjectIsReadFromTheDeclaration(t *testing.T) {
	contract := notBeforeContract()
	contract.Inputs[0].AbsentAs = "open"
	rule := notBeforeRule()
	decision := decideWithMappingContract(t, rule, contract,
		validationeval.DateReading{State: validationeval.ValueNull},
		validationeval.DateReading{State: validationeval.ValuePresent, Value: day(2026, 4, 5)},
		notBeforeWithTypedAbsence(map[string]semantic.CalendarDate{"open": day(2026, 4, 10)}))
	if decision.Result != validationeval.ResultSatisfied || decision.Undecided != nil {
		t.Fatalf("decision=%+v, want satisfied from the mapped subject day", decision)
	}
}

func decideWithMappingContract(t *testing.T, rule semantic.Validation, contract semantic.Operator, shipped, deadline validationeval.DateReading, implementation validationeval.OperatorImplementation) validationeval.Decision {
	t.Helper()
	source := &dayOperatorSource{
		readings: map[string]validationeval.DateReading{
			"sales.order_line.shipped_at":  shipped,
			"sales.order_line.deadline_at": deadline,
		},
		attempts: map[string]string{
			"sales.order_line.shipped_at":  "read-1",
			"sales.order_line.deadline_at": "read-1",
		},
	}
	decision, err := validationeval.Decide(rule, source, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	return decision
}
