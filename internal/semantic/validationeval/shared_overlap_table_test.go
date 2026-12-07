package validationeval_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/overlapexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The shared table is the hand-written answer table the C generator also
// reads. The evaluator must agree with every row: the same reading gives the
// same answer on both paths.

const (
	overlapRelation = core.CanonicalID("organization.members")
	overlapStarts   = core.CanonicalID("organization.membership.starts_on")
	overlapEnds     = core.CanonicalID("organization.membership.ends_on")
	overlapPerson   = core.CanonicalID("organization.membership.person")
)

func sharedOverlapRule(openEnded, grouped bool) semantic.Validation {
	rule := semantic.Validation{
		ID:        "organization.membership.periods_do_not_overlap",
		Symbol:    "periods_do_not_overlap",
		Kind:      semantic.ValidationNoOverlap,
		Attribute: overlapStarts,
		Compared:  overlapEnds,
		Relation:  overlapRelation,
		OpenEnded: openEnded,
	}
	if grouped {
		rule.GroupBy = overlapPerson
	}
	return rule
}

// periodCaseOf parses one row of the shared table: "start,end,group".
func periodCaseOf(row string) (validationeval.PeriodRow, bool) {
	parts := strings.Split(row, ",")
	if len(parts) != 3 {
		return validationeval.PeriodRow{}, false
	}
	start := periodReading(parts[0])
	end := periodReading(parts[1])
	group := keyReadingOf(parts[2])
	return validationeval.PeriodRow{Start: start, End: end, Group: group}, true
}

func periodReading(text string) validationeval.DateReading {
	switch text {
	case "NULL":
		return validationeval.DateReading{State: validationeval.ValueNull}
	case "?":
		return validationeval.DateReading{State: validationeval.ValueNotFetched}
	}
	date, err := semantic.ParseCalendarDate(text)
	if err != nil {
		panic(err)
	}
	return validationeval.DateReading{State: validationeval.ValuePresent, Value: date}
}

func keyReadingOf(text string) validationeval.KeyReading {
	switch text {
	case "NULL":
		return validationeval.KeyReading{State: validationeval.ValueNull}
	case "?":
		return validationeval.KeyReading{State: validationeval.ValueNotFetched}
	}
	return validationeval.KeyReading{State: validationeval.ValuePresent, Key: text}
}

type overlapSource struct {
	rows    []validationeval.PeriodRow
	partial bool
}

func (s *overlapSource) ReadRelationPeriods(relation, start, end, group core.CanonicalID) (validationeval.PeriodRowsReading, error) {
	coverage := validationeval.CoverageComplete
	if s.partial {
		coverage = validationeval.CoveragePartial
	}
	return validationeval.PeriodRowsReading{Coverage: coverage, Rows: s.rows}, nil
}

func (s *overlapSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, nil
}

func (s *overlapSource) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func TestSharedOverlapTableAgreesWithTheEvaluator(t *testing.T) {
	for _, tc := range overlapexpectations.Cases() {
		t.Run(tc.Name, func(t *testing.T) {
			rows := make([]validationeval.PeriodRow, 0, len(tc.Rows))
			for _, row := range tc.Rows {
				parsed, ok := periodCaseOf(row)
				if !ok {
					t.Fatalf("bad row %q", row)
				}
				rows = append(rows, parsed)
			}
			source := &overlapSource{rows: rows, partial: tc.Partial}
			got, err := validationeval.Decide(sharedOverlapRule(tc.OpenEnded, tc.Grouped), source, validationeval.Operators{})
			if err != nil {
				t.Fatalf("Decide: %v", err)
			}
			var reason validationeval.UndecidedReason
			var about core.CanonicalID
			if got.Undecided != nil {
				reason = got.Undecided.Reason
				about = got.Undecided.Attribute
				if about == "" {
					about = got.Undecided.Relation
				}
			}
			if tc.WantUndecided != "" {
				if got.Result != "" || reason != validationeval.UndecidedReason(tc.WantUndecided) {
					t.Fatalf("result=%q reason=%q, want undecided/%s", got.Result, reason, tc.WantUndecided)
				}
				wantAbout := tc.WantAbout
				if about != core.CanonicalID(wantAbout) {
					t.Fatalf("about=%q, want %q", about, wantAbout)
				}
				return
			}
			if got.Result != validationeval.Result(tc.WantResult) || got.Undecided != nil {
				t.Fatalf("result=%q reason=%q, want %q", got.Result, reason, tc.WantResult)
			}
		})
	}
}
