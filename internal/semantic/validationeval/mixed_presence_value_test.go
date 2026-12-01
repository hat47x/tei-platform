package validationeval_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// A contract that declares both a presence input and a value input is not a
// signature this evaluator can answer: the presence path asks the reader
// whether EVERY input holds a value, so a `number` input would be answered
// "holds a value" with its value never read.
//
// Measured before this refusal: the mixed contract passed the shape check and a
// number input beside a presence input was decided as presence. The expected
// behaviour is a refusal that names the input that cannot share the signature.
func TestAMixedPresenceAndValueContractIsRefused(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.target_at_least", Symbol: "target_at_least",
		Input: semantic.OperatorInputPresence,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "target", Type: semantic.OperatorInputPresence},
			{Name: "limit", Type: semantic.OperatorInputNumber},
		},
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.target_at_least",
		Input:    semantic.OperatorInputPresence,
		Presence: func(map[string]bool) (bool, error) { return true, nil },
	}
	err := validationeval.CheckImplementationMatchesContract(contract, implementation)
	if err == nil {
		t.Fatal("a contract mixing presence with a value input was accepted")
	}
	// The refusal names the input the author has to change, and the type it is
	// declared with, so the message points at the declaration rather than at
	// the evaluator.
	for _, want := range []string{`"limit"`, "number", "presence"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal does not name %q: %v", want, err)
		}
	}
}

// The same refusal comes from the rule path, not only from the declarative
// check: a selected implementation of the wrong shape never decides the rule.
func TestAMixedPresenceAndValueRuleIsNotDecided(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.target_at_least", Symbol: "target_at_least",
		Input: semantic.OperatorInputPresence,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "target", Type: semantic.OperatorInputPresence},
			{Name: "limit", Type: semantic.OperatorInputNumber},
		},
	}
	asked := false
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.target_at_least",
		Input:    semantic.OperatorInputPresence,
		Presence: func(map[string]bool) (bool, error) {
			asked = true
			return true, nil
		},
	}
	rule := semantic.Validation{
		ID: "sales.order_line.target_stated", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.unit_price", Operator: "sales.target_at_least",
		Inputs: []semantic.ValidationInputAssignment{{Name: "limit", Value: "5"}},
	}
	decision, err := validationeval.Decide(rule, refusingTypeSource{}, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err == nil {
		if decision.Result != "" {
			t.Fatalf("the mixed rule was decided as %q", decision.Result)
		}
		t.Fatal("the mixed rule was not refused")
	}
	if asked {
		t.Fatal("the implementation was asked about a signature it cannot answer")
	}
}

// A row signature must be checked before the implementation is asked about
// examples, including an explicitly empty collection. The first input's
// type is not the type of every input.
func TestARowSignatureMixingPresenceAndValuesIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name   string
		inputs []semantic.OperatorInputDeclaration
	}{
		{"row-and-record", []semantic.OperatorInputDeclaration{
			{Name: "target", Type: semantic.OperatorInputPresence, OfEachRow: true},
			{Name: "limit", Type: semantic.OperatorInputNumber},
		}},
		{"two-rows", []semantic.OperatorInputDeclaration{
			{Name: "target", Type: semantic.OperatorInputPresence, OfEachRow: true},
			{Name: "limit", Type: semantic.OperatorInputNumber, OfEachRow: true},
		}},
		{"number-first", []semantic.OperatorInputDeclaration{
			{Name: "limit", Type: semantic.OperatorInputNumber, OfEachRow: true},
			{Name: "target", Type: semantic.OperatorInputPresence, OfEachRow: true},
		}},
	} {
		for _, example := range []struct {
			name string
			rows []semantic.OperatorRowCase
		}{
			{"no-examples", nil},
			{"empty-collection", []semantic.OperatorRowCase{{Rows: []map[string]string{}, Answer: semantic.OperatorRowSatisfied}}},
			{"unread", []semantic.OperatorRowCase{{Rows: []map[string]string{{"target": "not-fetched", "limit": "not-fetched"}}, Answer: semantic.OperatorRowSatisfied}}},
			{"values", []semantic.OperatorRowCase{{Rows: []map[string]string{{"target": "present", "limit": "5"}}, Answer: semantic.OperatorRowSatisfied}}},
		} {
			t.Run(tc.name+"/"+example.name, func(t *testing.T) {
				contract := semantic.Operator{
					ID: "sales.target_at_least", Symbol: "target_at_least",
					Input: tc.inputs[0].Type, Inputs: tc.inputs, RowCases: example.rows,
				}
				calls := 0
				implementation := validationeval.OperatorImplementation{
					Operator: contract.ID, Input: contract.Input,
					PresenceRows: func(map[string][]validationeval.PresenceReading) (validationeval.Tri, error) {
						calls++
						return validationeval.TriYes, nil
					},
				}
				err := validationeval.CheckImplementationMatchesContract(contract, implementation)
				if err == nil || !strings.Contains(err.Error(), `"limit"`) || !strings.Contains(err.Error(), "number") || !strings.Contains(err.Error(), "presence") {
					t.Fatalf("expected a mixed signature refusal naming limit/number/presence, got %v", err)
				}
				if calls != 0 {
					t.Fatal("an implementation was asked about an incompatible signature")
				}
			})
		}
	}
}

// A reader that records every attempted access. A malformed signature must
// be refused before a rule asks about either a value or its Read Attempt.
type incompatibleRowSignatureSource struct {
	reads int
}

func (s *incompatibleRowSignatureSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	s.reads++
	return validationeval.NumberReading{}, failureOf("unexpected number read")
}

func (s *incompatibleRowSignatureSource) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	s.reads++
	return validationeval.RelationReading{}, failureOf("unexpected relation read")
}

func (s *incompatibleRowSignatureSource) ReadAttempt(core.CanonicalID) (string, bool) {
	s.reads++
	return "unexpected-read", true
}

func (s *incompatibleRowSignatureSource) ReadRelationPresence(core.CanonicalID, core.CanonicalID) (validationeval.PresenceRowsReading, error) {
	s.reads++
	return validationeval.PresenceRowsReading{}, failureOf("unexpected presence read")
}

func (s *incompatibleRowSignatureSource) ReadRelationNumbers(core.CanonicalID, core.CanonicalID) (validationeval.NumberRowsReading, error) {
	s.reads++
	return validationeval.NumberRowsReading{}, failureOf("unexpected number rows read")
}

// The declaration check is also a boundary of Decide, not just validation of
// examples. No provider read or operator answer is qualified by this signature.
func TestIncompatibleRowSignaturesDoNotReadBusinessData(t *testing.T) {
	for _, tc := range []struct {
		name   string
		first  semantic.OperatorInput
		second semantic.OperatorInput
		reason string
	}{
		{"presence-and-number", semantic.OperatorInputPresence, semantic.OperatorInputNumber, "cannot share one signature"},
		{"number-and-text", semantic.OperatorInputNumber, semantic.OperatorInputText, "decides rows as decimals"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contract := semantic.Operator{
				ID: "sales.incompatible_rows", Symbol: "incompatible_rows", Input: tc.first,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: tc.first, OfEachRow: true},
					{Name: "other", Type: tc.second, OfEachRow: true},
				},
			}
			rule := semantic.Validation{
				ID: "sales.order.lines.incompatible", Kind: semantic.ValidationOperator,
				Attribute: "sales.order_line.unit_price", Operator: contract.ID,
				Relation: "sales.order.lines",
				Inputs:   []semantic.ValidationInputAssignment{{Name: "other", Value: "sales.order_line.item_code"}},
			}
			source := &incompatibleRowSignatureSource{}
			calls := 0
			implementation := validationeval.OperatorImplementation{Operator: contract.ID, Input: contract.Input}
			if tc.first == semantic.OperatorInputPresence {
				implementation.PresenceRows = func(map[string][]validationeval.PresenceReading) (validationeval.Tri, error) {
					calls++
					return validationeval.TriYes, nil
				}
			} else {
				implementation.NumberRows = func(map[string][]validationeval.NumberReading) (validationeval.Tri, error) {
					calls++
					return validationeval.TriYes, nil
				}
			}
			decision, err := validationeval.Decide(rule, source, validationeval.Operators{
				Declared: []semantic.Operator{contract}, Implementations: []validationeval.OperatorImplementation{implementation},
			})
			if err == nil || !strings.Contains(err.Error(), tc.reason) || !strings.Contains(err.Error(), "other") {
				t.Fatalf("expected signature refusal for other, got %+v, %v", decision, err)
			}
			if decision.Result != "" || decision.Undecided != nil || source.reads != 0 || calls != 0 {
				t.Fatalf("incompatible signature reached evaluation: decision=%+v reads=%d calls=%d", decision, source.reads, calls)
			}
		})
	}
}
