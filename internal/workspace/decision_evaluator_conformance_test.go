package workspace

import (
	"testing"

	"tei/internal/decisiontable"
	"tei/internal/semantic"
	"tei/internal/syntax"
)

// A decision table is decided in two places.
//
//   - internal/decisiontable decides the rows a real-database read holds
//     (internal/driver/validationread/decision.go calls it).
//   - this package decides the record a business reader writes on the command
//     line, and the table the generator lowers.
//
// The two carry the same meaning in two implementations. A policy or a
// condition was added to one and not the other, and a `first` table read over
// real rows was refused while the same table answered on the command line
// (plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md §75). This file
// holds the two to the same answers, so that the next change to one that is not
// made in the other fails here rather than in a read nobody ran.
//
// The expected answers are written here from the tables, and each case states
// what both evaluators must answer. The two are asked the same question and must
// agree with the reading in this file, not with each other alone: two evaluators
// that agree on a wrong answer would pass a comparison and fail a reader.

// conformanceCase is one record and what both evaluators must make of it.
type conformanceCase struct {
	name   string
	table  DecisionTable
	record DecisionRecord
	// outcome, row and answer are what a business reader would write down.
	outcome string
	row     int
	answer  string
	rows    []int
}

// conformanceTables returns the tables the two evaluators are held to. Each is
// written from a table a business reader would recognise: a number range, a
// text, and the two hit policies the syntax reads.
func conformanceTables(t *testing.T) []conformanceCase {
	t.Helper()
	// Two rows that both accept a weight of 8: the overlap is the case where
	// the policies differ, so it is the case worth holding both to.
	bounded := func(policy string) DecisionTable {
		return DecisionTable{
			Operator:  "sales.shipping_band",
			File:      "semantic/sales/shipping.tei.md",
			HitPolicy: syntax.DecisionHitPolicy(policy),
			Inputs: []DecisionInput{
				{Name: "weight", Input: conformanceNumberInput("weight")},
			},
			Rows: []DecisionTableRow{
				{Conditions: []DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange(t, "0", "10")}}, Answer: "light"},
				{Conditions: []DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange(t, "5", "20")}}, Answer: "heavy"},
			},
		}
	}

	// A text condition, so the conformance covers more than one input kind.
	textPolicy := DecisionTable{
		Operator:  "sales.member_band",
		File:      "semantic/sales/member.tei.md",
		HitPolicy: syntax.DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			{Name: "member_class", Input: conformanceTextInput("member_class")},
			{Name: "purchase_amount", Input: conformanceNumberInput("purchase_amount")},
		},
		Rows: []DecisionTableRow{
			{
				Conditions: []DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange(t, "0", "10000")},
				},
				Answer: "0",
			},
			{
				Conditions: []DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "premium"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange(t, "0", "")},
				},
				Answer: "10",
			},
		},
	}

	one := func(v DecisionInputValue) DecisionRecord {
		return DecisionRecord{"weight": v}
	}
	two := func(member string, amount DecisionInputValue) DecisionRecord {
		return DecisionRecord{
			"member_class":    {State: DecisionValuePresent, Text: member},
			"purchase_amount": amount,
		}
	}

	return []conformanceCase{
		// unique: exactly one row, no row, and the overlap that is a conflict.
		{name: "unique/matched", table: bounded("unique"), record: one(conformanceNumber(t, "2")), outcome: "matched", row: 1, answer: "light", rows: []int{1}},
		{name: "unique/outside", table: bounded("unique"), record: one(conformanceNumber(t, "15")), outcome: "matched", row: 2, answer: "heavy", rows: []int{2}},
		{name: "unique/no-match", table: bounded("unique"), record: one(conformanceNumber(t, "100")), outcome: "no-match"},
		{name: "unique/conflict", table: bounded("unique"), record: one(conformanceNumber(t, "8")), outcome: "conflict", rows: []int{1, 2}},
		// undecided: a value the record does not hold, and one nobody read.
		{name: "unique/null", table: bounded("unique"), record: one(DecisionInputValue{State: DecisionValueNull}), outcome: "undecided"},
		{name: "unique/unread", table: bounded("unique"), record: one(DecisionInputValue{State: DecisionValueNotFetched}), outcome: "undecided"},
		// first: the earlier row answers, and the later one is still reported.
		{name: "first/overlap", table: bounded("first"), record: one(conformanceNumber(t, "8")), outcome: "matched", row: 1, answer: "light", rows: []int{1, 2}},
		{name: "first/outside", table: bounded("first"), record: one(conformanceNumber(t, "2")), outcome: "matched", row: 1, answer: "light", rows: []int{1}},
		// A text and a number, so the comparison covers both readings.
		{name: "text/standard", table: textPolicy, record: two("standard", conformanceNumber(t, "5000")), outcome: "matched", row: 1, answer: "0", rows: []int{1}},
		{name: "text/premium", table: textPolicy, record: two("premium", conformanceNumber(t, "99999")), outcome: "matched", row: 2, answer: "10", rows: []int{2}},
		{name: "text/no-match", table: textPolicy, record: two("gold", conformanceNumber(t, "5000")), outcome: "no-match"},
	}
}

// Both evaluators answer every conformance case the same way, and the way the
// case states.
func TestTheTwoEvaluatorsAnswerTheSameWay(t *testing.T) {
	for _, tc := range conformanceTables(t) {
		t.Run(tc.name, func(t *testing.T) {
			workspaceAnswer, err := ApplyDecisionTable(tc.table, tc.record)
			if err != nil {
				t.Fatalf("the Workspace evaluator refused the case: %v", err)
			}
			sharedAnswer, err := decisiontable.ApplyDecisionTable(tc.table.AsDecisionTable(), sharedRecord(tc.record))
			if err != nil {
				t.Fatalf("the shared evaluator refused the case: %v", err)
			}
			// The reading in this file comes first: both must match it.
			assertConformanceAnswer(t, "Workspace", string(workspaceAnswer.Outcome), workspaceAnswer.Row, workspaceAnswer.Answer, workspaceAnswer.Rows, tc)
			assertConformanceAnswer(t, "shared", string(sharedAnswer.Outcome), sharedAnswer.Row, sharedAnswer.Answer, sharedAnswer.Rows, tc)
		})
	}
}

// assertConformanceAnswer holds one evaluator to the case's reading.
func assertConformanceAnswer(t *testing.T, who, outcome string, row int, answer string, rows []int, tc conformanceCase) {
	t.Helper()
	if outcome != tc.outcome {
		t.Fatalf("%s answered %q, want %q", who, outcome, tc.outcome)
	}
	if row != tc.row {
		t.Fatalf("%s answered row %d, want %d", who, row, tc.row)
	}
	if answer != tc.answer {
		t.Fatalf("%s answered %q, want %q", who, answer, tc.answer)
	}
	if len(rows) != len(tc.rows) {
		t.Fatalf("%s reported rows %v, want %v", who, rows, tc.rows)
	}
	for i := range rows {
		if rows[i] != tc.rows[i] {
			t.Fatalf("%s reported rows %v, want %v", who, rows, tc.rows)
		}
	}
}

// A policy the syntax reads but one evaluator refuses is the failure §75 was
// about. This case states that both accept every policy the syntax reads, so a
// policy added to the syntax and to one evaluator fails here.
func TestBothEvaluatorsAcceptEveryPolicyTheSyntaxReads(t *testing.T) {
	for _, policy := range []syntax.DecisionHitPolicy{
		syntax.DecisionHitPolicyUnique,
		syntax.DecisionHitPolicyFirst,
	} {
		table := DecisionTable{
			Operator:  "sales.shipping_band",
			HitPolicy: policy,
			Inputs:    []DecisionInput{{Name: "weight", Input: conformanceNumberInput("weight")}},
			Rows: []DecisionTableRow{
				{Conditions: []DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange(t, "0", "10")}}, Answer: "light"},
			},
		}
		record := DecisionRecord{"weight": conformanceNumber(t, "2")}
		if _, err := ApplyDecisionTable(table, record); err != nil {
			t.Fatalf("the Workspace evaluator refused %q, which the syntax reads: %v", policy, err)
		}
		if _, err := decisiontable.ApplyDecisionTable(table.AsDecisionTable(), sharedRecord(record)); err != nil {
			t.Fatalf("the shared evaluator refused %q, which the syntax reads: %v", policy, err)
		}
	}
}

// sharedRecord states the same record in the shared package's type, so the two
// evaluators are asked about one record and not two that happen to look alike.
func sharedRecord(record DecisionRecord) decisiontable.DecisionRecord {
	out := make(decisiontable.DecisionRecord, len(record))
	for name, value := range record {
		out[name] = decisiontable.DecisionInputValue{
			State:  decisiontable.DecisionInputValueState(value.State),
			Number: value.Number,
			Text:   value.Text,
			Truth:  value.Truth,
		}
	}
	return out
}

// conformanceNumber states a present number value.
func conformanceNumber(t *testing.T, text string) DecisionInputValue {
	t.Helper()
	number, err := semantic.ParseOperatorCaseValue(text)
	if err != nil {
		t.Fatalf("number %q: %v", text, err)
	}
	return DecisionInputValue{State: DecisionValuePresent, Number: number}
}

// conformanceRange states a closed range, with no upper bound when upper is "".
func conformanceRange(t *testing.T, lower, upper string) syntax.DecisionRange {
	t.Helper()
	value := syntax.DecisionRange{LowerClosed: true, UpperClosed: upper != ""}
	parsed, err := semantic.ParseOperatorCaseValue(lower)
	if err != nil {
		t.Fatalf("lower %q: %v", lower, err)
	}
	value.Lower = parsed
	if upper != "" {
		parsed, err := semantic.ParseOperatorCaseValue(upper)
		if err != nil {
			t.Fatalf("upper %q: %v", upper, err)
		}
		value.Upper = parsed
	}
	return value
}

// conformanceNumberInput declares a number input.
func conformanceNumberInput(name string) semantic.OperatorInputDeclaration {
	return semantic.OperatorInputDeclaration{Name: name, Type: semantic.OperatorInputNumber}
}

// conformanceTextInput declares a text input.
func conformanceTextInput(name string) semantic.OperatorInputDeclaration {
	return semantic.OperatorInputDeclaration{Name: name, Type: semantic.OperatorInputText}
}
