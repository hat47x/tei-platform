package validationeval_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The row implementations that answer "every row ..." combine one answer per
// row. Each of them wrote that combination as its own loop. The loops agree
// today, and a test that claimed otherwise would be wrong: every one of them
// keeps its "not known yet" answer exactly when the combined answer is still
// TriYes, which is the truth table of TriAnd.
//
// The loops are still three copies of one truth table, and only one of them is
// exercised by a test that states what the table is. The cases below are
// written from the rule's meaning, not from the loop: a relation that holds a
// row refuting "every row ..." beside a row nobody read is refuted in both
// orders, because a refutation that was seen settles the rule whatever else is
// unknown (decision section 6). They are measured against the shipped
// implementations, so a fold that starts from the wrong answer, or that joins
// the rows with anything other than TriAnd, fails here whatever the loop it
// replaced did.

func shippedImplementation(t *testing.T, id string) validationeval.NamedImplementation {
	t.Helper()
	for _, implementation := range validationeval.BuiltinImplementations() {
		if implementation.ID == id {
			return implementation
		}
	}
	t.Fatalf("the shipped implementation %s is missing", id)
	return validationeval.NamedImplementation{}
}

func textCellFold(value string) validationeval.RowValueReading {
	text := value
	return validationeval.RowValueReading{
		State: validationeval.ValuePresent,
		Value: semantic.OperatorValue{Text: &text},
	}
}

var unreadCell = validationeval.RowValueReading{State: validationeval.ValueNotFetched}

func truthCellValue(truth bool) validationeval.RowValueReading {
	held := truth
	return validationeval.RowValueReading{
		State: validationeval.ValuePresent,
		Value: semantic.OperatorValue{Truth: &held},
	}
}

func presenceColumn(states ...validationeval.ValueState) []validationeval.PresenceReading {
	out := make([]validationeval.PresenceReading, 0, len(states))
	for _, state := range states {
		out = append(out, validationeval.PresenceReading{State: state})
	}
	return out
}

// TestEveryRowImplementationsDoNotDependOnTheRowOrder fixes the answer of each
// "every row ..." implementation under both orders of the same rows. A rule
// that the rows refute and a row that was not read are the two states whose
// combination the old loops disagreed on.
func TestEveryRowImplementationsDoNotDependOnTheRowOrder(t *testing.T) {
	for _, tc := range []struct {
		name            string
		implementation  string
		first, second   []validationeval.RowValueReading
		presenceFirst   []validationeval.PresenceReading
		presenceSecond  []validationeval.PresenceReading
		answerByReading bool
	}{
		{
			// tei.text.every-non-empty: an empty text refutes the rule.
			name:           "every-non-empty: refuted then unread, and the other way round",
			implementation: "tei.text.every-non-empty",
			first:          []validationeval.RowValueReading{textCellFold(""), unreadCell},
			second:         []validationeval.RowValueReading{unreadCell, textCellFold("")},
		},
		{
			// tei.truth.every-is-false: a true value refutes the rule.
			name:           "every-is-false: refuted then unread, and the other way round",
			implementation: "tei.truth.every-is-false",
			first:          []validationeval.RowValueReading{truthCellValue(true), unreadCell},
			second:         []validationeval.RowValueReading{unreadCell, truthCellValue(true)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			implementation := shippedImplementation(t, tc.implementation)
			if implementation.ValueRows == nil {
				t.Fatalf("%s states no row form", tc.implementation)
			}
			theAnswer := func(column []validationeval.RowValueReading) validationeval.Tri {
				t.Helper()
				answer, err := implementation.ValueRows(map[string][]validationeval.RowValueReading{"value": column})
				if err != nil {
					t.Fatalf("read %v: %v", column, err)
				}
				return answer
			}
			first := theAnswer(tc.first)
			second := theAnswer(tc.second)
			if first != second {
				t.Fatalf("the same rows answer %s and %s in the two orders; the answer must not depend on the order the rows were read in (decision section 8.1)",
					triWord(first), triWord(second))
			}
			// Both orders hold a row that refutes the rule and a row nobody
			// read. A refutation that was seen settles the rule whatever else
			// is unknown, so the answer is "no" in both.
			if first != validationeval.TriNo {
				t.Fatalf("a witnessed refutation beside a row nobody read answered %s, want no", triWord(first))
			}
		})
	}
}

// TestEveryAbsentDoesNotDependOnTheRowOrder is the same statement for the
// presence row form: a row that holds a value refutes "every row is absent",
// and a row nobody read leaves it unknown. The refutation that was seen
// settles it.
func TestEveryAbsentDoesNotDependOnTheRowOrder(t *testing.T) {
	implementation := shippedImplementation(t, "tei.presence.every-absent")
	if implementation.PresenceRows == nil {
		t.Fatal("every-absent states no row form")
	}
	theAnswer := func(column []validationeval.PresenceReading) validationeval.Tri {
		t.Helper()
		answer, err := implementation.PresenceRows(map[string][]validationeval.PresenceReading{"value": column})
		if err != nil {
			t.Fatalf("read %v: %v", column, err)
		}
		return answer
	}
	refutedThenUnread := theAnswer(presenceColumn(validationeval.ValuePresent, validationeval.ValueNotFetched))
	unreadThenRefuted := theAnswer(presenceColumn(validationeval.ValueNotFetched, validationeval.ValuePresent))
	if refutedThenUnread != unreadThenRefuted {
		t.Fatalf("the same rows answer %s and %s in the two orders (decision section 8.1)",
			triWord(refutedThenUnread), triWord(unreadThenRefuted))
	}
	if refutedThenUnread != validationeval.TriNo {
		t.Fatalf("a witnessed value beside a row nobody read answered %s, want no", triWord(refutedThenUnread))
	}
}

// The empty relation is the fold's identity: "every row ..." is satisfied by
// no rows. This was true before the fold and must stay true through it, so a
// refactor that starts the fold from the wrong answer is caught.
func TestEveryRowImplementationHoldsOverNoRows(t *testing.T) {
	for _, tc := range []struct {
		implementation string
		column         map[string][]validationeval.RowValueReading
	}{
		{"tei.text.every-non-empty", map[string][]validationeval.RowValueReading{"value": nil}},
		{"tei.truth.every-is-false", map[string][]validationeval.RowValueReading{"value": nil}},
	} {
		implementation := shippedImplementation(t, tc.implementation)
		answer, err := implementation.ValueRows(tc.column)
		if err != nil {
			t.Fatalf("%s over no rows: %v", tc.implementation, err)
		}
		if answer != validationeval.TriYes {
			t.Fatalf("%s over no rows answered %s, want yes", tc.implementation, triWord(answer))
		}
	}
	implementation := shippedImplementation(t, "tei.presence.every-absent")
	answer, err := implementation.PresenceRows(map[string][]validationeval.PresenceReading{"value": nil})
	if err != nil {
		t.Fatalf("every-absent over no rows: %v", err)
	}
	if answer != validationeval.TriYes {
		t.Fatalf("every-absent over no rows answered %s, want yes", triWord(answer))
	}
}
