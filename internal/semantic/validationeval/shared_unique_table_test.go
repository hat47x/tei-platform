package validationeval_test

import (
	"testing"

	"tei/internal/codegen/uniqueexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The shared table is the hand-written answer table the C generator also
// reads. The evaluator must agree with every row: the same reading gives the
// same answer on both paths.

const uniqueRelation = core.CanonicalID("sales.order.lines")
const uniqueAttribute = core.CanonicalID("sales.order_line.line_number")

func uniqueRule() semantic.Validation {
	return semantic.Validation{
		ID:        "sales.order.lines.line_number_unique",
		Symbol:    "line_number_unique",
		Kind:      semantic.ValidationRelationUnique,
		Attribute: uniqueAttribute,
		Relation:  uniqueRelation,
	}
}

func keyReading(text string) validationeval.KeyReading {
	switch text {
	case "NULL":
		return validationeval.KeyReading{State: validationeval.ValueNull}
	case "?":
		return validationeval.KeyReading{State: validationeval.ValueNotFetched}
	}
	return validationeval.KeyReading{State: validationeval.ValuePresent, Key: text}
}

func relationOf(rows []string, partial bool) validationeval.RelationReading {
	coverage := validationeval.CoverageComplete
	if partial {
		coverage = validationeval.CoveragePartial
	}
	keys := make([]validationeval.KeyReading, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, keyReading(row))
	}
	return validationeval.RelationReading{Coverage: coverage, Keys: keys}
}

type uniqueSource struct {
	relation validationeval.RelationReading
}

func (s *uniqueSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, nil
}

func (s *uniqueSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	if relation != uniqueRelation || attribute != uniqueAttribute {
		return validationeval.RelationReading{}, nil
	}
	return s.relation, nil
}

func TestSharedUniqueTableAgreesWithTheEvaluator(t *testing.T) {
	for _, tc := range uniqueexpectations.Cases() {
		t.Run(tc.Name, func(t *testing.T) {
			source := &uniqueSource{relation: relationOf(tc.Rows, tc.Partial)}
			got, err := validationeval.Decide(uniqueRule(), source, validationeval.Operators{})
			if err != nil {
				t.Fatalf("Decide: %v", err)
			}
			var reason validationeval.UndecidedReason
			if got.Undecided != nil {
				reason = got.Undecided.Reason
			}
			if tc.WantUndecided != "" {
				if got.Result != "" || reason != validationeval.UndecidedReason(tc.WantUndecided) {
					t.Fatalf("result=%q reason=%q, want undecided/%s", got.Result, reason, tc.WantUndecided)
				}
				return
			}
			if got.Result != validationeval.Result(tc.WantResult) || got.Undecided != nil {
				t.Fatalf("result=%q reason=%q, want %q", got.Result, reason, tc.WantResult)
			}
		})
	}
}
