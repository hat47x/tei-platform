package syntax

import "testing"

// A decision answer kind is what a reader branches on when it interprets the
// answer cell, so each declared word is a contract. The repository's constant
// coverage ratchet needs a test that names each one.
func TestDecisionAnswerKindsAreTheDeclaredWords(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind DecisionAnswerKind
		want string
	}{
		{"number", DecisionAnswerNumber, "number"},
		{"text", DecisionAnswerText, "text"},
		{"truth", DecisionAnswerTruth, "truth"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if string(tc.kind) != tc.want {
				t.Fatalf("kind = %q, want %q", string(tc.kind), tc.want)
			}
		})
	}
}
