package validationgen_test

import (
	"fmt"
	"math/big"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// These expected results belong to the authored order-line example. Keep
// this table when adding a generated implementation and use it for both paths.
func TestWithinCodegenAcceptanceBaseline(t *testing.T) {
	const (
		valueID  = "sales.order_line.quantity"
		highID   = "sales.order_line.max_quantity"
		mappedID = "sales.order_line.quantity_within_limit"
		strictID = "sales.order_line.quantity_within_limit_strict"
	)
	loaded, err := workspace.Load(filepath.Join("testdata", "within"))
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		t.Fatalf("authored workspace has errors: %+v", diagnostics)
	}
	var operators validationeval.Operators
	rules := map[core.CanonicalID]semantic.Validation{}
	for _, ns := range loaded.World.Semantics {
		operators.Declared = append(operators.Declared, ns.Operators...)
		for _, rule := range ns.Validations {
			rules[rule.ID] = rule
		}
	}
	if len(loaded.OperatorImplementations) != 1 ||
		loaded.OperatorImplementations[0].Operator != "sales.within" ||
		loaded.OperatorImplementations[0].Implementation != "tei.number.within" {
		t.Fatalf("unexpected Workspace implementation selection: %+v", loaded.OperatorImplementations)
	}
	selection := loaded.OperatorImplementations[0]
	operators.Implementations, err = validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: core.MustCanonicalID(selection.Operator), Implementation: selection.Implementation}},
		validationeval.BuiltinImplementations(), nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []core.CanonicalID{mappedID, strictID} {
		rule, ok := rules[id]
		if !ok || rule.Kind != semantic.ValidationOperator || rule.Operator != "sales.within" || rule.Attribute != valueID {
			t.Fatalf("wrong loaded rule for %s: %+v", id, rule)
		}
	}
	present := func(spelling string) validationeval.NumberReading {
		t.Helper()
		number, ok := new(big.Rat).SetString(spelling)
		if !ok {
			t.Fatalf("invalid expected case input %q", spelling)
		}
		return validationeval.NumberReading{State: validationeval.ValuePresent, Value: number}
	}
	null := validationeval.NumberReading{State: validationeval.ValueNull}
	unread := validationeval.NumberReading{State: validationeval.ValueNotFetched}

	for _, tc := range []struct {
		name          string
		value         string
		high          validationeval.NumberReading
		highAttempt   string
		rule          core.CanonicalID
		result        validationeval.Result
		undecided     validationeval.UndecidedReason
		errorContains string
	}{
		{name: "inclusive low", value: "0", high: present("2.5"), highAttempt: "a", rule: mappedID, result: validationeval.ResultSatisfied},
		{name: "inclusive high", value: "2.5", high: present("2.5"), highAttempt: "a", rule: mappedID, result: validationeval.ResultSatisfied},
		{name: "just above high", value: "2.5000000000000000001", high: present("2.5"), highAttempt: "a", rule: mappedID, result: validationeval.ResultNotSatisfied},
		{name: "below low", value: "-1", high: present("2.5"), highAttempt: "a", rule: mappedID, result: validationeval.ResultNotSatisfied},
		{name: "mapped null includes zero", value: "0", high: null, highAttempt: "a", rule: mappedID, result: validationeval.ResultSatisfied},
		{name: "mapped null excludes positive", value: "0.1", high: null, highAttempt: "a", rule: mappedID, result: validationeval.ResultNotSatisfied},
		{name: "null without a rule mapping", value: "0", high: null, highAttempt: "a", rule: strictID, undecided: validationeval.UndecidedValueNull},
		{name: "unread cannot use the mapping", value: "0", high: unread, highAttempt: "a", rule: mappedID, undecided: validationeval.UndecidedValueNotFetched},
		{name: "reversed bounds", value: "0", high: present("-1"), highAttempt: "a", rule: mappedID, errorContains: "the range specification is wrong"},
		{name: "read attempt unavailable", value: "0", high: present("2.5"), rule: mappedID, undecided: validationeval.UndecidedReadAttemptUnknown},
		{name: "mixed read attempts", value: "0", high: present("2.5"), highAttempt: "b", rule: mappedID, errorContains: "cannot mix read attempts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := withinSource{
				readings: map[core.CanonicalID]validationeval.NumberReading{valueID: present(tc.value), highID: tc.high},
				attempts: map[core.CanonicalID]string{valueID: "a", highID: tc.highAttempt},
			}
			got, err := validationeval.Decide(rules[tc.rule], source, operators)
			if tc.errorContains != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorContains) || got.Result != "" || got.Undecided != nil {
					t.Fatalf("expected failure %q without a decision, got %+v, %v", tc.errorContains, got, err)
				}
				return
			}
			if err != nil || got.Result != tc.result {
				t.Fatalf("decision=%+v, err=%v, want result %q", got, err, tc.result)
			}
			if tc.undecided == "" {
				if got.Undecided != nil {
					t.Fatalf("decided case has an undecided reason: %+v", got.Undecided)
				}
			} else if got.Undecided == nil || got.Undecided.Reason != tc.undecided {
				t.Fatalf("undecided=%+v, want reason %s", got.Undecided, tc.undecided)
			}
		})
	}

	t.Run("emitter still refuses this operator", func(t *testing.T) {
		out := goemit.Emit(goemit.Input{PackageName: "main", Rules: []goemit.Rule{{
			Validation: rules[mappedID], AttributeType: "std.decimal",
		}}})
		if len(out.Files) != 0 || len(out.Trace) != 0 || len(out.Diagnostics) != 1 ||
			out.Diagnostics[0].Code != goemit.CodeUnsupportedKind || out.Diagnostics[0].Element != mappedID {
			t.Fatalf("expected an explicit refusal without generated files or trace: %+v", out)
		}
	})
}

type withinSource struct {
	readings map[core.CanonicalID]validationeval.NumberReading
	attempts map[core.CanonicalID]string
}

func (s withinSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	reading, ok := s.readings[attribute]
	if !ok {
		return validationeval.NumberReading{}, fmt.Errorf("unexpected Attribute read: %s", attribute)
	}
	return reading, nil
}

func (s withinSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, fmt.Errorf("unexpected relation read: %s / %s", relation, attribute)
}

func (s withinSource) ReadAttempt(attribute core.CanonicalID) (string, bool) {
	attempt := s.attempts[attribute]
	return attempt, attempt != ""
}
