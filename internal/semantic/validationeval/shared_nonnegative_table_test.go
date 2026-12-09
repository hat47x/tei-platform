package validationeval_test

import (
	"math/big"
	"testing"

	"tei/internal/codegen/nonnegativeexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The shared table is the hand-written answer table the C generator also
// reads. The evaluator must agree with every row: the same reading gives the
// same answer on both paths. The readings are stateful, so not-fetched and
// null are distinguishable — a legacy Source cannot tell them apart.

const nnOperator = core.CanonicalID("sales.non_negative")
const nnAttribute = core.CanonicalID("sales.order_line.discount")

func nnRule() semantic.Validation {
	return semantic.Validation{
		ID: "sales.order_line.discount_non_negative", Symbol: "discount_non_negative",
		Kind: semantic.ValidationOperator, Attribute: nnAttribute, Operator: nnOperator,
	}
}

type nnSource struct {
	state validationeval.ValueState
	value *big.Rat
}

func (s *nnSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{State: s.state, Value: s.value}, nil
}

func (s *nnSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func TestSharedNonNegativeTableAgreesWithTheEvaluator(t *testing.T) {
	implementation := validationeval.OperatorImplementation{
		Operator: nnOperator, Input: semantic.OperatorInputNumber,
		Number: func(value *big.Rat) (bool, error) { return value.Sign() >= 0, nil },
	}
	declared := []semantic.Operator{{ID: nnOperator, Symbol: "non_negative", Input: semantic.OperatorInputNumber}}
	for _, tc := range nonnegativeexpectations.Cases() {
		t.Run(tc.Name, func(t *testing.T) {
			source := &nnSource{state: validationeval.ValuePresent}
			switch tc.Value {
			case "NULL":
				source.state = validationeval.ValueNull
			case "?":
				source.state = validationeval.ValueNotFetched
			default:
				source.value = mustRat(t, tc.Value)
			}
			got, err := validationeval.Decide(nnRule(), source, validationeval.Operators{
				Declared:        declared,
				Implementations: []validationeval.OperatorImplementation{implementation},
			})
			if err != nil {
				t.Fatalf("Decide: %v", err)
			}
			var reason validationeval.UndecidedReason
			if got.Undecided != nil {
				reason = got.Undecided.Reason
			}
			if got.Result != validationeval.Result(tc.WantResult) || reason != validationeval.UndecidedReason(tc.WantUndecided) {
				t.Fatalf("reading %s: result=%q reason=%q, want %q/%q", tc.Value, got.Result, reason, tc.WantResult, tc.WantUndecided)
			}
		})
	}
}

func mustRat(t *testing.T, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("bad decimal text %q", text)
	}
	return value
}
