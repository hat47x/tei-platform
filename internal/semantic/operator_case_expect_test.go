package semantic

import "testing"

// Section 8.7 gives an example's answer a third state; the case's own JSON form
// keeps the two-value shape, so the third answer is carried by Expected.
func TestOperatorCaseAnswerKeepsTheTwoValueJSONForm(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    OperatorCase
		want OperatorExpect
	}{
		{"two-value satisfied", OperatorCase{Value: "5", Satisfied: true}, OperatorExpectSatisfied},
		{"two-value not-satisfied", OperatorCase{Value: "-1", Satisfied: false}, OperatorExpectNotSatisfied},
		{"undecided", OperatorCase{Expected: OperatorExpectUndecided}, OperatorExpectUndecided},
	} {
		if got := tc.c.Answer(); got != tc.want {
			t.Fatalf("%s: Answer()=%q, want %q", tc.name, got, tc.want)
		}
	}
	if !OperatorExpectUndecided.Valid() || !OperatorExpectSatisfied.Valid() || !OperatorExpectNotSatisfied.Valid() {
		t.Fatal("a stated answer is not valid")
	}
	if OperatorExpect("maybe").Valid() {
		t.Fatal("an answer the design does not give was accepted")
	}
}
