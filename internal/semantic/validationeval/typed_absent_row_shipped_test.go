package validationeval_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The row forms of the shipped text and truth implementations read the same
// names as their one-record forms (decision section 8.7): a row with no text
// holds the text of length zero, and a row with no truth does not hold true. A
// name an implementation does not state is refused, so an absence keeps its own
// reason rather than becoming a value nobody declared.
func TestTheShippedRowImplementationsReadTheirTypedAbsentNames(t *testing.T) {
	for _, tc := range []struct {
		name           string
		implementation string
		mapping        string
		check          func(*testing.T, *semantic.OperatorValue)
	}{
		{
			name: "text row form reads empty", implementation: "tei.text.every-same-as", mapping: "empty",
			check: func(t *testing.T, value *semantic.OperatorValue) {
				if value.Text == nil || *value.Text != "" {
					t.Fatalf("empty did not read as the empty text: %+v", value)
				}
			},
		},
		{
			name: "truth row form reads false", implementation: "tei.truth.every-is-true", mapping: "false",
			check: func(t *testing.T, value *semantic.OperatorValue) {
				if value.Truth == nil || *value.Truth {
					t.Fatalf("false did not read as the truth false: %+v", value)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolved, err := validationeval.ResolveImplementations(
				[]validationeval.ImplementationSelection{{Operator: "sales.row", Implementation: tc.implementation}},
				validationeval.BuiltinImplementations(), nil)
			if err != nil {
				t.Fatalf("the shipped implementation did not resolve: %v", err)
			}
			if resolved[0].AbsentValue == nil {
				t.Fatalf("%s states no typed absence reader", tc.implementation)
			}
			value, ok := resolved[0].AbsentValue(tc.mapping)
			if !ok || value == nil {
				t.Fatalf("%s did not read %q", tc.implementation, tc.mapping)
			}
			tc.check(t, value)
			if _, ok := resolved[0].AbsentValue("zero"); ok {
				t.Fatalf("%s read a name it does not state", tc.implementation)
			}
		})
	}
}

var _ = core.CanonicalID("")
