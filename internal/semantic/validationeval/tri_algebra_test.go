package validationeval_test

import (
	"fmt"
	"testing"

	"tei/internal/semantic/validationeval"
)

// The three-valued answers a row-scoped operator gives (decision sections 6,
// 8.1 and 15.2) form one algebra, and the operations on it are not free
// choices: they are fixed by the definition the evaluator already uses.
//
// The definition: an answer is TriYes when the rule holds under every
// completion of what was not read, TriNo when it fails under every completion,
// and TriMaybe when the completions disagree. The expectations below are
// written from that definition by enumerating the completions. They are not
// read out of TriAnd, TriOr or TriNot, so an operation whose table drifts from
// the definition is caught even though no other test states the definition of
// these three functions.

// completion is one way the unread part of a read could have turned out, as
// the answer the rule takes under it. A certain answer has exactly one
// completion; an unknown one has both.
func completions(answer validationeval.Tri) []validationeval.Result {
	switch answer {
	case validationeval.TriYes:
		return []validationeval.Result{validationeval.ResultSatisfied}
	case validationeval.TriNo:
		return []validationeval.Result{validationeval.ResultNotSatisfied}
	case validationeval.TriMaybe:
		return []validationeval.Result{validationeval.ResultSatisfied, validationeval.ResultNotSatisfied}
	}
	panic(fmt.Sprintf("not a three-valued answer: %d", int(answer)))
}

// agreedAnswer is the answer that states what every completion of answer
// means, or TriMaybe when the completions disagree. This is the definition,
// written once, rather than a restatement of any operation.
func agreedAnswer(meanings map[validationeval.Result]bool) validationeval.Tri {
	if len(meanings) != 1 {
		return validationeval.TriMaybe
	}
	for meaning := range meanings {
		if meaning == validationeval.ResultSatisfied {
			return validationeval.TriYes
		}
	}
	return validationeval.TriNo
}

// table is every combination of two answers, in a stated order, so the
// expected answers below can be given as one literal per row.
var triPairs = [][2]validationeval.Tri{
	{validationeval.TriYes, validationeval.TriYes},
	{validationeval.TriYes, validationeval.TriNo},
	{validationeval.TriYes, validationeval.TriMaybe},
	{validationeval.TriNo, validationeval.TriYes},
	{validationeval.TriNo, validationeval.TriNo},
	{validationeval.TriNo, validationeval.TriMaybe},
	{validationeval.TriMaybe, validationeval.TriYes},
	{validationeval.TriMaybe, validationeval.TriNo},
	{validationeval.TriMaybe, validationeval.TriMaybe},
}

func triWord(t validationeval.Tri) string {
	switch t {
	case validationeval.TriYes:
		return "yes"
	case validationeval.TriNo:
		return "no"
	case validationeval.TriMaybe:
		return "maybe"
	}
	return fmt.Sprintf("Tri(%d)", int(t))
}

// TriAnd is the answer to "both of these hold". The expected column is written
// by hand: satisfied only when both completions satisfy, refuted when either
// is refuted under every completion, and unknown otherwise.
func TestTriAndTruthTable(t *testing.T) {
	want := []validationeval.Tri{
		validationeval.TriYes,   // yes and yes
		validationeval.TriNo,    // yes and no
		validationeval.TriMaybe, // yes and maybe
		validationeval.TriNo,    // no and yes
		validationeval.TriNo,    // no and no
		validationeval.TriNo,    // no and maybe
		validationeval.TriMaybe, // maybe and yes
		validationeval.TriNo,    // maybe and no
		validationeval.TriMaybe, // maybe and maybe
	}
	for i, pair := range triPairs {
		got := validationeval.TriAnd(pair[0], pair[1])
		if got != want[i] {
			t.Fatalf("TriAnd(%s, %s)=%s, want %s", triWord(pair[0]), triWord(pair[1]), triWord(got), triWord(want[i]))
		}
	}
}

// TriOr is the answer to "at least one of these holds". One answer that
// certainly holds settles it, because nothing the other completion turns out
// to be can make a statement that already holds false.
func TestTriOrTruthTable(t *testing.T) {
	want := []validationeval.Tri{
		validationeval.TriYes,   // yes or yes
		validationeval.TriYes,   // yes or no
		validationeval.TriYes,   // yes or maybe
		validationeval.TriYes,   // no or yes
		validationeval.TriNo,    // no or no
		validationeval.TriMaybe, // no or maybe
		validationeval.TriYes,   // maybe or yes
		validationeval.TriMaybe, // maybe or no
		validationeval.TriMaybe, // maybe or maybe
	}
	for i, pair := range triPairs {
		got := validationeval.TriOr(pair[0], pair[1])
		if got != want[i] {
			t.Fatalf("TriOr(%s, %s)=%s, want %s", triWord(pair[0]), triWord(pair[1]), triWord(got), triWord(want[i]))
		}
	}
}

// TriNot swaps the two certain answers and leaves "not known yet" alone.
func TestTriNotTruthTable(t *testing.T) {
	for _, tc := range []struct {
		answer, want validationeval.Tri
	}{
		{validationeval.TriYes, validationeval.TriNo},
		{validationeval.TriNo, validationeval.TriYes},
		{validationeval.TriMaybe, validationeval.TriMaybe},
	} {
		if got := validationeval.TriNot(tc.answer); got != tc.want {
			t.Fatalf("TriNot(%s)=%s, want %s", triWord(tc.answer), triWord(got), triWord(tc.want))
		}
	}
}

// The operations agree with the "every completion agrees" definition when they
// are read as combining the completions of their two answers. This checks the
// tables above against the definition rather than against a second copy of
// the table: for each operation the completions are enumerated, the results
// combined, and the answer the definition gives is compared with the
// operation's answer.
func TestTriOperationsAgreeWithEveryCompletion(t *testing.T) {
	for _, pair := range triPairs {
		left, right := pair[0], pair[1]

		andMeanings := map[validationeval.Result]bool{}
		orMeanings := map[validationeval.Result]bool{}
		for _, a := range completions(left) {
			for _, b := range completions(right) {
				and := validationeval.ResultNotSatisfied
				if a == validationeval.ResultSatisfied && b == validationeval.ResultSatisfied {
					and = validationeval.ResultSatisfied
				}
				andMeanings[and] = true

				or := validationeval.ResultSatisfied
				if a == validationeval.ResultNotSatisfied && b == validationeval.ResultNotSatisfied {
					or = validationeval.ResultNotSatisfied
				}
				orMeanings[or] = true
			}
		}

		if got, want := validationeval.TriAnd(left, right), agreedAnswer(andMeanings); got != want {
			t.Fatalf("TriAnd(%s, %s)=%s, but the completions agree on %s (meanings %v)",
				triWord(left), triWord(right), triWord(got), triWord(want), andMeanings)
		}
		if got, want := validationeval.TriOr(left, right), agreedAnswer(orMeanings); got != want {
			t.Fatalf("TriOr(%s, %s)=%s, but the completions agree on %s (meanings %v)",
				triWord(left), triWord(right), triWord(got), triWord(want), orMeanings)
		}

		notMeanings := map[validationeval.Result]bool{}
		for _, a := range completions(left) {
			negated := validationeval.ResultSatisfied
			if a == validationeval.ResultSatisfied {
				negated = validationeval.ResultNotSatisfied
			}
			notMeanings[negated] = true
		}
		if got, want := validationeval.TriNot(left), agreedAnswer(notMeanings); got != want {
			t.Fatalf("TriNot(%s)=%s, but the completions agree on %s (meanings %v)",
				triWord(left), triWord(got), triWord(want), notMeanings)
		}
	}
}

// A fold keeps the answer under every grouping and under every order of the
// answers, because both operations are associative and commutative. The
// signature of a row implementation is the fold, so a caller that writes the
// rows in a different order must get the same answer (decision section 8.1).
func TestTriFoldIsOrderIndependentForBothOperations(t *testing.T) {
	rows := []validationeval.Tri{
		validationeval.TriYes,
		validationeval.TriMaybe,
		validationeval.TriNo,
		validationeval.TriYes,
	}
	for _, tc := range []struct {
		name     string
		identity validationeval.Tri
		join     func(a, b validationeval.Tri) validationeval.Tri
	}{
		{"and", validationeval.TriYes, validationeval.TriAnd},
		{"or", validationeval.TriNo, validationeval.TriOr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := validationeval.TriFold(tc.identity, tc.join, rows)
			// Every rotation of the rows is the same relation read in another
			// order, so every rotation must give the same answer.
			for shift := 0; shift < len(rows); shift++ {
				rotated := append(append([]validationeval.Tri(nil), rows[shift:]...), rows[:shift]...)
				if got := validationeval.TriFold(tc.identity, tc.join, rotated); got != want {
					t.Fatalf("rotation %d: got %s, want %s (rows %v)", shift, triWord(got), triWord(want), rotated)
				}
			}
			// A grouping is the same relation read in another order too, and
			// the operation is associative: folding the two halves and folding
			// their answers is the same fold.
			left := validationeval.TriFold(tc.identity, tc.join, rows[:2])
			right := validationeval.TriFold(tc.identity, tc.join, rows[2:])
			if got := tc.join(left, right); got != want {
				t.Fatalf("grouped: got %s, want %s", triWord(got), triWord(want))
			}
		})
	}
}

// The identity of a fold is the answer of a relation with no rows, and it is
// the answer the rule's own meaning gives for an empty relation: "every row
// holds" is satisfied by no rows, and "some row holds" is refuted by no rows.
func TestTriFoldIdentityOverNoRows(t *testing.T) {
	if got := validationeval.TriFold(validationeval.TriYes, validationeval.TriAnd, nil); got != validationeval.TriYes {
		t.Fatalf("the empty conjunction is %s, want yes", triWord(got))
	}
	if got := validationeval.TriFold(validationeval.TriNo, validationeval.TriOr, nil); got != validationeval.TriNo {
		t.Fatalf("the empty disjunction is %s, want no", triWord(got))
	}
}

// A fold keeps the two certain answers from cancelling each other into "not
// known yet": a rule that holds under one completion and fails under another
// is unknown, and so is the conjunction of "certainly holds" with "unknown".
// The order the two are met in does not matter.
func TestTriAndWithAnUnknownStaysUnknown(t *testing.T) {
	for _, certain := range []validationeval.Tri{validationeval.TriYes} {
		for _, order := range [][2]validationeval.Tri{{certain, validationeval.TriMaybe}, {validationeval.TriMaybe, certain}} {
			if got := validationeval.TriAnd(order[0], order[1]); got != validationeval.TriMaybe {
				t.Fatalf("TriAnd(%s, %s)=%s, want maybe", triWord(order[0]), triWord(order[1]), triWord(got))
			}
		}
	}
}

var allTri = []validationeval.Tri{
	validationeval.TriYes, validationeval.TriNo, validationeval.TriMaybe,
}

// The three-valued answers are a Kleene algebra: the two certain answers behave
// as the truth values and TriMaybe as "not known yet". The laws below are
// stated over all three answers. They are not free choices of this
// implementation: each one is what "the completions agree" gives when the same
// question is asked in two ways, and a law that fails means a rule written one
// way is answered differently from the same rule written the other way.
func TestTriAlgebraObeysTheKleeneLaws(t *testing.T) {
	and, or, not := validationeval.TriAnd, validationeval.TriOr, validationeval.TriNot
	for _, a := range allTri {
		for _, b := range allTri {
			for _, c := range allTri {
				name := fmt.Sprintf("a=%s b=%s c=%s", triWord(a), triWord(b), triWord(c))
				// Commutativity: the order the two answers are met in does not
				// matter.
				if got, want := and(a, b), and(b, a); got != want {
					t.Fatalf("%s: a and b = %s, b and a = %s", name, triWord(got), triWord(want))
				}
				if got, want := or(a, b), or(b, a); got != want {
					t.Fatalf("%s: a or b = %s, b or a = %s", name, triWord(got), triWord(want))
				}
				// Associativity: a grouping of the row answers does not matter.
				if got, want := and(and(a, b), c), and(a, and(b, c)); got != want {
					t.Fatalf("%s: (a and b) and c = %s, a and (b and c) = %s", name, triWord(got), triWord(want))
				}
				if got, want := or(or(a, b), c), or(a, or(b, c)); got != want {
					t.Fatalf("%s: (a or b) or c = %s, a or (b or c) = %s", name, triWord(got), triWord(want))
				}
				// Distributivity: combining the row answers first and joining
				// afterwards gives the same answer as the other grouping.
				if got, want := and(a, or(b, c)), or(and(a, b), and(a, c)); got != want {
					t.Fatalf("%s: a and (b or c) = %s, (a and b) or (a and c) = %s", name, triWord(got), triWord(want))
				}
				// De Morgan: writing the rule as a negation gives the same
				// answer as writing it over the negated answers.
				if got, want := not(and(a, b)), or(not(a), not(b)); got != want {
					t.Fatalf("%s: not (a and b) = %s, (not a) or (not b) = %s", name, triWord(got), triWord(want))
				}
				// Absorption: asking "a, or a together with b" is asking "a".
				if got, want := or(a, and(a, b)), a; got != want {
					t.Fatalf("%s: a or (a and b) = %s, a = %s", name, triWord(got), triWord(want))
				}
			}
		}
		// Idempotence and double negation.
		if got := and(a, a); got != a {
			t.Fatalf("a=%s: a and a = %s", triWord(a), triWord(got))
		}
		if got := or(a, a); got != a {
			t.Fatalf("a=%s: a or a = %s", triWord(a), triWord(got))
		}
		if got := not(not(a)); got != a {
			t.Fatalf("a=%s: not not a = %s", triWord(a), triWord(got))
		}
	}
}

// The law that tells this algebra from the two-valued one: a question that was
// not answered is not made answerable by asking it both ways. "a or not a" is
// certain only when a is certain, so a rule stated as "the row holds, or the
// row does not hold" is not satisfied by a row nobody read.
//
// This is the law a later change is most likely to break by reasoning in the
// two-valued way. It is stated on its own so that a failure names it.
func TestTriExcludedMiddleIsNotCertainWhenUnread(t *testing.T) {
	for _, a := range []validationeval.Tri{validationeval.TriYes, validationeval.TriNo} {
		if got := validationeval.TriOr(a, validationeval.TriNot(a)); got != validationeval.TriYes {
			t.Fatalf("a=%s is certain, so a or not a must be certain; got %s", triWord(a), triWord(got))
		}
	}
	if got := validationeval.TriOr(validationeval.TriMaybe, validationeval.TriNot(validationeval.TriMaybe)); got != validationeval.TriMaybe {
		t.Fatalf("an unread answer made a or not a certain: got %s", triWord(got))
	}
	// The same statement written the other way: no answer is both certain to
	// hold and certain to fail.
	for _, a := range allTri {
		if got := validationeval.TriAnd(a, validationeval.TriNot(a)); got == validationeval.TriYes {
			t.Fatalf("a=%s: a and not a was certain, which no answer can be", triWord(a))
		}
	}
}
