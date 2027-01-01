package workspace

import (
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic/validationeval"
)

func TestDerivationPreservesObservedUndecidedCauses(t *testing.T) {
	loaded, err := Load(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	var table DecisionTable
	for _, candidate := range loaded.DecisionTables {
		if candidate.Operator == "governance.exception_coverage" {
			table = candidate
			break
		}
	}
	// Keep this test independent of the approval and cancellation derivations.
	var period []DecisionDerivation
	for _, d := range table.Derivations {
		if d.Input == "exception_in_period" {
			period = append(period, d)
		}
	}
	first := core.CanonicalID("governance.exception.valid_from_not_after_evaluated_on")
	last := core.CanonicalID("governance.exception.evaluated_on_not_after_valid_to")
	wantRules := []core.CanonicalID{first, last}
	if len(period) != 1 || !reflect.DeepEqual(period[0].Rules, wantRules) {
		t.Fatalf("unexpected period declaration: %+v", period)
	}
	table.Derivations = period
	const (
		start = "governance.exception.valid_from"
		end   = "governance.exception.valid_to"
		day   = "governance.exception.evaluated_on"
	)
	cause := func(rule core.CanonicalID, attr core.CanonicalID, reason validationeval.UndecidedReason) DerivedUndecidedReason {
		return DerivedUndecidedReason{Rule: rule, Cause: validationeval.Undecided{Reason: reason, Attribute: attr}}
	}
	cases := []struct {
		name      string
		record    Record
		want      string
		evaluated []core.CanonicalID
		reasons   []DerivedUndecidedReason
	}{
		{
			name:      "evaluation day not fetched",
			record:    Record{start: "2026-04-01", end: "2026-06-30"},
			evaluated: wantRules,
			reasons: []DerivedUndecidedReason{
				cause(first, day, validationeval.UndecidedValueNotFetched),
				cause(last, day, validationeval.UndecidedValueNotFetched),
			},
		},
		{
			name:      "evaluation day read as null",
			record:    Record{start: "2026-04-01", end: "2026-06-30", day: ""},
			evaluated: wantRules,
			reasons: []DerivedUndecidedReason{
				cause(first, day, validationeval.UndecidedValueNull),
				cause(last, day, validationeval.UndecidedValueNull),
			},
		},
		{
			name:      "both endpoints unread",
			record:    Record{day: "2026-05-01"},
			evaluated: wantRules,
			reasons: []DerivedUndecidedReason{
				cause(first, start, validationeval.UndecidedValueNotFetched),
				cause(last, end, validationeval.UndecidedValueNotFetched),
			},
		},
		{
			name:      "unread followed by false",
			record:    Record{end: "2026-04-30", day: "2026-05-01"},
			want:      "false",
			evaluated: wantRules,
		},
		{
			name:      "short circuit leaves invalid end unvisited",
			record:    Record{start: "2026-06-01", end: "2026-02-30", day: "2026-05-01"},
			want:      "false",
			evaluated: []core.CanonicalID{first},
		},
		{
			name:      "both rules satisfied",
			record:    Record{start: "2026-04-01", end: "2026-06-30", day: "2026-05-01"},
			want:      "true",
			evaluated: wantRules,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values, derived, err := DeriveInputs(loaded, table, tc.record)
			if err != nil {
				t.Fatal(err)
			}
			input := derivedInput(t, derived, "exception_in_period")
			if value, filled := values[input.Input]; value != tc.want || filled != (tc.want != "") || input.Value != tc.want {
				t.Fatalf("values=%v input=%+v, want %q", values, input, tc.want)
			}
			if !reflect.DeepEqual(input.Rules, wantRules) {
				t.Fatalf("declared rules=%v, want %v", input.Rules, wantRules)
			}
			if !reflect.DeepEqual(input.EvaluatedRules, tc.evaluated) {
				t.Fatalf("evaluated rules=%v, want %v", input.EvaluatedRules, tc.evaluated)
			}
			if !reflect.DeepEqual(input.UndecidedReasons, tc.reasons) {
				t.Fatalf("reasons=%+v, want %+v", input.UndecidedReasons, tc.reasons)
			}
			if (input.Undecided != "") != (tc.want == "") {
				t.Fatalf("legacy reason=%q, want presence only for undecided", input.Undecided)
			}
		})
	}
}
