//go:build !tei_repair_only

package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// The first Web template pairs each line and its rule answers by the same
// read's array position. Verify the alignment contract independently of the
// values in the fixture, including failures that template indexing would
// otherwise misrender or panic on.
func TestReadRowAnswerAlignmentRejectsAbsentExtraAndReorderedAnswers(t *testing.T) {
	rows := []semanticRowProjection{{}, {}}
	cases := []struct {
		name    string
		rows    []semanticRowProjection
		answers []rowAnswerProjection
		want    string
	}{
		{name: "empty read", rows: nil, answers: nil},
		{name: "two aligned rows", rows: rows, answers: []rowAnswerProjection{{RowIndex: 0}, {RowIndex: 1}}},
		{name: "missing second answer", rows: rows, answers: []rowAnswerProjection{{RowIndex: 0}}, want: "read has 2 rows but 1 answer rows"},
		{name: "extra answer", rows: rows, answers: []rowAnswerProjection{{RowIndex: 0}, {RowIndex: 1}, {RowIndex: 2}}, want: "read has 2 rows but 3 answer rows"},
		{name: "swapped answers", rows: rows, answers: []rowAnswerProjection{{RowIndex: 1}, {RowIndex: 0}}, want: "answer at position 0 belongs to position 1"},
		{name: "duplicate index", rows: rows, answers: []rowAnswerProjection{{RowIndex: 0}, {RowIndex: 0}}, want: "answer at position 1 belongs to position 0"},
		{name: "negative index", rows: rows, answers: []rowAnswerProjection{{RowIndex: -1}, {RowIndex: 1}}, want: "answer at position 0 belongs to position -1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := requireReadRowAnswerAlignment(tc.rows, tc.answers)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("aligned read was rejected: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

// TestReadScenarioAnswersEveryDeclaredRulePerLine pins the row answers this
// fixture produces.
//
// The expected answers below are written from the declared rules and the
// fixture values, not copied from the run: quantity_positive asks whether
// quantity is positive and line_number_positive asks whether line_number is
// positive, so both lines of order 1001 satisfy both. line_number_unique is a
// rule about the whole relation, which stays undecided while the read cannot
// certify it saw every row.
func TestReadScenarioAnswersEveryDeclaredRulePerLine(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspacePath(t))
	if err != nil {
		t.Fatal(err)
	}
	runner := newReferenceReadScenarioRunner(loaded.World)

	result, err := runner.Run(context.Background(), readScenarioInput{
		From:     "2026-09-18T08:30:00Z",
		RowIndex: 0,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.OrderLineRows) != 2 {
		t.Fatalf("order-line rows=%d", len(result.OrderLineRows))
	}
	if len(result.RowAnswers) != len(result.OrderLineRows) {
		t.Fatalf("row answers=%d for %d rows", len(result.RowAnswers), len(result.OrderLineRows))
	}

	want := map[string]string{
		"sales.order_line.quantity_positive":    "satisfied",
		"sales.order_line.line_number_positive": "satisfied",
	}
	for index, row := range result.RowAnswers {
		if row.RowIndex != index {
			t.Fatalf("row %d is labelled %d", index, row.RowIndex)
		}
		if err := checkDecidedRowAnswers(row.Answers, want); err != nil {
			t.Fatalf("row %d: %v", index, err)
		}
	}

	// A relation-wide rule is not satisfied by finding no duplicate in a
	// partial read; it is undecided, and says why.
	if len(result.RelationAnswers) != 1 {
		t.Fatalf("relation answers=%+v; the Application declares 1 relation rule", result.RelationAnswers)
	}
	line := result.RelationAnswers[0]
	if !strings.Contains(line, "sales.order.lines.line_number_unique") ||
		!strings.Contains(line, "undecided") {
		t.Fatalf("relation answer=%q", line)
	}
}

// checkDecidedRowAnswers checks the exact rule ID set, not just its size.
// It is a test helper for fixtures with decided answers and no reason.
func checkDecidedRowAnswers(answers []ruleAnswerProjection, want map[string]string) error {
	if len(answers) != len(want) {
		return fmt.Errorf("got %d answers, want %d", len(answers), len(want))
	}
	seen := make(map[string]bool, len(want))
	for _, answer := range answers {
		expected, ok := want[answer.Rule]
		if !ok {
			return fmt.Errorf("unexpected rule %q", answer.Rule)
		}
		if seen[answer.Rule] {
			return fmt.Errorf("duplicate rule %q", answer.Rule)
		}
		seen[answer.Rule] = true
		if answer.Result != expected {
			return fmt.Errorf("rule %s: got %q want %q", answer.Rule, answer.Result, expected)
		}
		if answer.Reason != "" {
			return fmt.Errorf("decided rule %s carries a reason %q", answer.Rule, answer.Reason)
		}
	}
	return nil
}

func TestCheckDecidedRowAnswers(t *testing.T) {
	want := map[string]string{"quantity": "satisfied", "price": "not-satisfied"}
	quantity := ruleAnswerProjection{Rule: "quantity", Result: "satisfied"}
	price := ruleAnswerProjection{Rule: "price", Result: "not-satisfied"}
	for _, tc := range []struct {
		name    string
		answers []ruleAnswerProjection
		valid   bool
	}{
		{"aligned", []ruleAnswerProjection{quantity, price}, true},
		{"reordered", []ruleAnswerProjection{price, quantity}, true},
		{"missing", []ruleAnswerProjection{quantity}, false},
		{"duplicate replaces missing", []ruleAnswerProjection{quantity, quantity}, false},
		{"unknown replaces missing", []ruleAnswerProjection{quantity, {Rule: "other", Result: "satisfied"}}, false},
		{"wrong result", []ruleAnswerProjection{quantity, {Rule: "price", Result: "satisfied"}}, false},
		{"unexpected reason", []ruleAnswerProjection{quantity, {Rule: "price", Result: "not-satisfied", Reason: "unexpected"}}, false},
		{"extra", []ruleAnswerProjection{quantity, price, price}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkDecidedRowAnswers(tc.answers, want)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, err=%v", tc.valid, err)
			}
		})
	}
}
