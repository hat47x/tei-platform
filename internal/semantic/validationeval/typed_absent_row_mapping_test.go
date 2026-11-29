package validationeval_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Section 8.7 fixes how a `absent as <name>` declared on a typed input is read.
// A row-scoped input reads a column of rows, so the mapping is applied row by
// row: only the rows that hold no value are read under the name the
// implementation declared, and a row nobody read keeps its own state.
//
// The expectations are written from the operator's meaning (every row's day is
// not before its deadline's day) and from the decision, not from the code.
func nullDay() validationeval.RowValueReading {
	return validationeval.RowValueReading{State: validationeval.ValueNull}
}

func everyNotBeforeWithOpenDeadline(t *testing.T, contract semantic.Operator) validationeval.OperatorImplementation {
	t.Helper()
	implementations := shippedEveryNotBefore(t, contract)
	if len(implementations) != 1 {
		t.Fatalf("expected one shipped implementation, got %d", len(implementations))
	}
	shipped := implementations[0]
	implementation := validationeval.OperatorImplementation{
		Operator:    shipped.Operator,
		Input:       shipped.Input,
		ValueRows:   shipped.ValueRows,
		AbsentValue: shipped.AbsentValue,
	}
	return implementation
}

// A deadline row that holds no day is read as `open`, the day the shipped
// implementation states for that name, so the row is compared against it.
func TestARowScopedTypedInputReadsItsAbsentMappingPerRow(t *testing.T) {
	contract := everyNotBeforeContract(true)
	contract.Inputs[1].AbsentAs = "open"
	rule := everyNotBeforeRule
	// The rule names the mapping the declaration offers. A declaration alone is
	// a name the rule MAY ask for, not a mapping every rule reads (decision
	// section 8.1's table); the rule naming it is what makes it effective.
	rule.Inputs = []semantic.ValidationInputAssignment{
		{Name: "deadline", Value: string(deadlineOn), AbsentAs: "open"},
	}
	source := &dayRowsSource{
		coverage: validationeval.CoverageComplete,
		columns: map[core.CanonicalID][]validationeval.RowValueReading{
			deliveredOn: dayColumn("2026-04-01", "2026-04-05"),
			deadlineOn:  {nullDay(), dayColumn("2026-04-05")[0]},
		},
	}
	decision, err := validationeval.Decide(rule, source, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{everyNotBeforeWithOpenDeadline(t, contract)},
	})
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	// Row 1's deadline is read as the open day (9999-12-31), so 2026-04-01 is not
	// before it; row 2's own deadline is 2026-04-05, which 2026-04-05 meets.
	if decision.Result != validationeval.ResultSatisfied || decision.Undecided != nil {
		t.Fatalf("decision=%+v, want satisfied from the mapped deadline row", decision)
	}
}

// A row nobody read is unknown, not absent: the mapping does not fill it, so the
// row keeps its own reason.
func TestARowScopedTypedMappingNeverFillsARowNotRead(t *testing.T) {
	contract := everyNotBeforeContract(true)
	contract.Inputs[1].AbsentAs = "open"
	rule := everyNotBeforeRule
	rule.Inputs = []semantic.ValidationInputAssignment{
		{Name: "deadline", Value: string(deadlineOn)},
	}
	source := &dayRowsSource{
		coverage: validationeval.CoverageComplete,
		columns: map[core.CanonicalID][]validationeval.RowValueReading{
			deliveredOn: dayColumn("2026-04-01"),
			deadlineOn:  {unreadDay()},
		},
	}
	decision, err := validationeval.Decide(rule, source, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{everyNotBeforeWithOpenDeadline(t, contract)},
	})
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	if decision.Result != "" || decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNotFetched {
		t.Fatalf("decision=%+v, want undecided value-not-fetched", decision)
	}
}

// The rule may name the mapping instead of the declaration, exactly as the
// one-record path does (section 5's table).
func TestARowScopedTypedMappingNamedByTheRuleIsRead(t *testing.T) {
	contract := everyNotBeforeContract(true)
	rule := everyNotBeforeRule
	rule.Inputs = []semantic.ValidationInputAssignment{
		{Name: "deadline", Value: string(deadlineOn), AbsentAs: "open"},
	}
	source := &dayRowsSource{
		coverage: validationeval.CoverageComplete,
		columns: map[core.CanonicalID][]validationeval.RowValueReading{
			deliveredOn: dayColumn("2026-04-01"),
			deadlineOn:  {nullDay()},
		},
	}
	decision, err := validationeval.Decide(rule, source, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{everyNotBeforeWithOpenDeadline(t, contract)},
	})
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("decision=%+v, want satisfied from the rule's mapped deadline", decision)
	}
}
