package workspace

import (
	"math/big"
	"math/rand"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// A gap shows a record no row answers. These tests hold it to that: the
// expected records are written from the tables by hand, and each one is then
// given to the table, which must answer no-match.

// gapWitnesses lists the records of the gaps the way validate writes them.
func gapWitnesses(findings []DecisionFinding) []string {
	var out []string
	for _, finding := range findings {
		if finding.Kind != DecisionFindingGap {
			continue
		}
		var parts []string
		for _, value := range finding.Witness {
			parts = append(parts, value.Input+" = "+value.Value)
		}
		out = append(out, strings.Join(parts, ", "))
	}
	return out
}

func TestDecisionGapShowsARecordNoRowAnswers(t *testing.T) {
	cases := []struct {
		name string
		mark string
		rows string
		want string
	}{
		{
			name: "the rows start one above the stated range",
			mark: "within purchase_amount 0 ..",
			rows: "| 1 ..< 10 | 0 |\n| 10 .. | 5 |\n",
			want: "0.5",
		},
		{
			name: "the rows start less than one above the stated range",
			mark: "within purchase_amount 0 ..",
			rows: "| 0.5 .. | 0 |\n",
			want: "0.25",
		},
		{
			name: "the stated range starts below zero",
			mark: "within purchase_amount -0.5 ..",
			rows: "| 0 .. | 0 |\n",
			want: "-0.25",
		},
		{
			name: "the stated range ends before the rows start",
			mark: "within purchase_amount 0 .. 50",
			rows: "| 1000 .. | 0 |\n",
			want: "25",
		},
		{
			name: "the lowest row is not the first row",
			mark: "within purchase_amount 0 ..",
			rows: "| 10 .. | 5 |\n| 1 ..< 10 | 0 |\n",
			want: "0.5",
		},
		{
			name: "a hole between two rows",
			rows: "| 0 .. 1 | 0 |\n| 2 .. | 5 |\n",
			want: "1.5",
		},
		{
			name: "the rows stop",
			rows: "| 0 .. 2.5 | 0 |\n",
			want: "3.5",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			markdown := "<!-- tei: decision of sales.rate unique " + tc.mark + " -->\n" +
				"| purchase_amount | answer |\n| --- | --- |\n" + tc.rows
			loaded, err := Load(domainWorkspace(t, markdown))
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			table := loaded.DecisionTables[0]
			got := gapWitnesses(AnalyzeDecisionTable(table))
			if len(got) != 1 || got[0] != "purchase_amount = "+tc.want {
				t.Fatalf("gaps = %q, want the one record %s", got, tc.want)
			}
			wantNoMatch(t, table, map[string]string{"purchase_amount": tc.want})
		})
	}
}

// Rows that write different ranges of one number can answer the same record,
// so a gap of one group is only what the rows of every group leave out.
func TestDecisionGapLeavesOutWhatRowsOfOtherGroupsAnswer(t *testing.T) {
	cases := []struct {
		name string
		rows string
		want []string
		// tried are records inside the shown ranges, ends included where the
		// range includes them.
		tried [][2]string
	}{
		{
			name:  "another row answers the whole gap",
			rows:  "| \"a\" | 0 ..< 10 | 0 ..< 100 | 1 |\n| \"a\" | 10 .. | 0 .. | 2 |\n",
			want:  []string{`member_class = "a", quantity = [0, 10), unit_price = 101`},
			tried: [][2]string{{"0", "101"}, {"9.9", "101"}},
		},
		{
			name: "another row answers part of the gap",
			rows: "| \"a\" | 0 ..< 10 | 0 ..< 100 | 1 |\n| \"a\" | 10 .. | 50 .. | 2 |\n",
			want: []string{
				`member_class = "a", quantity = 11, unit_price = [0, 50)`,
				`member_class = "a", quantity = [0, 10), unit_price = 101`,
			},
			tried: [][2]string{{"11", "0"}, {"11", "49.9"}, {"0", "101"}, {"9.9", "101"}},
		},
		{
			name:  "a row for another text answers none of the gap",
			rows:  "| \"a\" | 0 ..< 10 | 0 .. | 1 |\n| \"b\" | 0 .. | 0 .. | 2 |\n",
			want:  []string{`member_class = "a", quantity = 11, unit_price = [0, +inf)`},
			tried: [][2]string{{"11", "0"}, {"11", "5000"}},
		},
		{
			name: "two rows together answer the whole gap",
			rows: "| \"a\" | 0 ..< 10 | 0 .. | 1 |\n| \"a\" | 10 .. | 0 ..< 30 | 2 |\n| \"a\" | 10 .. | 30 .. | 3 |\n",
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			markdown := "<!-- tei: decision of sales.discount unique -->\n" +
				"| member_class | quantity | unit_price | answer |\n| --- | --- | --- | --- |\n" + tc.rows
			loaded, err := Load(multiNumberWorkspace(t, markdown))
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			table := loaded.DecisionTables[0]
			got := gapWitnesses(AnalyzeDecisionTable(table))
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("gaps = %q, want %q", got, tc.want)
			}
			for _, pair := range tc.tried {
				wantNoMatch(t, table, map[string]string{"member_class": "a", "quantity": pair[0], "unit_price": pair[1]})
			}
		})
	}
}

// Every number of a gap is written as a decimal, because `tei decide` reads no
// fraction: the other number input and the message as well as the proved one.
func TestDecisionGapWritesEveryNumberAsADecimal(t *testing.T) {
	cases := []struct {
		name     string
		rows     string
		want     []string
		messages []string
		tried    [][2]string
	}{
		{
			name:     "the other number is one value",
			rows:     "| \"a\" | 0.5 | 0 .. 10 | 0 |\n",
			want:     []string{`member_class = "a", quantity = 1.5, unit_price = [0, 10]`, `member_class = "a", quantity = 0.5, unit_price = 11`},
			messages: []string{"above 0.5;", "above 10;"},
			tried:    [][2]string{{"1.5", "0"}, {"1.5", "10"}, {"0.5", "11"}},
		},
		{
			name:     "the other number is a range",
			rows:     "| \"a\" | 0.5 .. 2.5 | 0 .. | 0 |\n| \"a\" | 2.5 .. | 0 .. 0.25 | 0 |\n",
			want:     []string{`member_class = "a", quantity = 3.5, unit_price = (0.25, +inf)`, `member_class = "a", quantity = (2.5, +inf), unit_price = 1.25`},
			messages: []string{"above 2.5;", "above 0.25;"},
			tried:    [][2]string{{"3.5", "0.26"}, {"2.6", "1.25"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			markdown := "<!-- tei: decision of sales.discount unique -->\n" +
				"| member_class | quantity | unit_price | answer |\n| --- | --- | --- | --- |\n" + tc.rows
			loaded, err := Load(multiNumberWorkspace(t, markdown))
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			table := loaded.DecisionTables[0]
			findings := AnalyzeDecisionTable(table)
			got := gapWitnesses(findings)
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("gaps = %q, want %q", got, tc.want)
			}
			var messages string
			for _, finding := range findings {
				messages += finding.Message + "\n"
			}
			for _, want := range tc.messages {
				if !strings.Contains(messages, want) {
					t.Fatalf("messages = %q, want one to say %q", messages, want)
				}
			}
			for _, pair := range tc.tried {
				wantNoMatch(t, table, map[string]string{"member_class": "a", "quantity": pair[0], "unit_price": pair[1]})
			}
		})
	}
}

func wantNoMatch(t *testing.T, table DecisionTable, values map[string]string) {
	t.Helper()
	record := DecisionRecord{}
	for _, input := range table.Inputs {
		value := DecisionInputValue{State: DecisionValuePresent, Text: values[input.Name]}
		if input.Input.Type == semantic.OperatorInputNumber {
			number, err := semantic.ParseOperatorCaseValue(values[input.Name])
			if err != nil {
				t.Fatalf("decide cannot read the record: %v", err)
			}
			value.Number = number
		}
		record[input.Name] = value
	}
	inference, err := ApplyDecisionTable(table, record)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if inference.Outcome != DecisionNoMatch {
		t.Fatalf("the table answers %v with %s, want %s", values, inference.Outcome, DecisionNoMatch)
	}
}

// decisionUnanswered is compared with trying every record. The bounds are whole
// numbers from 0 to 4, so the numbers from -0.5 to 4.5 in steps of a half meet
// every distinct part of the plane.
func TestDecisionUnansweredAgreesWithTryingEveryRecord(t *testing.T) {
	number := DecisionInput{Input: semantic.OperatorInputDeclaration{Type: semantic.OperatorInputNumber}}
	table := DecisionTable{Inputs: []DecisionInput{number, number}}
	random := rand.New(rand.NewSource(8025))
	randomRange := func() syntax.DecisionRange {
		low := random.Int63n(4)
		out := syntax.DecisionRange{Lower: big.NewRat(low, 1), LowerClosed: random.Intn(2) == 0}
		if random.Intn(3) > 0 {
			out.Upper = big.NewRat(low+1+random.Int63n(4-low), 1)
			out.UpperClosed = random.Intn(2) == 0
		}
		return out
	}
	holds := func(r syntax.DecisionRange, value *big.Rat) bool {
		_, ok := intersectDecisionRanges(r, syntax.DecisionRange{Lower: value, LowerClosed: true, Upper: value, UpperClosed: true})
		return ok
	}
	answered, leftOut := 0, 0
	for trial := 0; trial < 2000; trial++ {
		var rows []DecisionTableRow
		for i := 0; i < 1+random.Intn(6); i++ {
			rows = append(rows, DecisionTableRow{Conditions: []DecisionCellValue{{RangeValue: randomRange()}, {RangeValue: randomRange()}}})
		}
		region := []syntax.DecisionRange{randomRange(), randomRange()}
		splits := decisionSplitLimit
		left := decisionUnanswered(table, rows[0], region, rows, &splits)
		wantLeft := false
		for x := int64(-1); x <= 9; x++ {
			for y := int64(-1); y <= 9; y++ {
				a, b := big.NewRat(x, 2), big.NewRat(y, 2)
				free := holds(region[0], a) && holds(region[1], b)
				for _, row := range rows {
					free = free && !(holds(row.Conditions[0].RangeValue, a) && holds(row.Conditions[1].RangeValue, b))
				}
				wantLeft = wantLeft || free
				if left != nil && holds(left[0], a) && holds(left[1], b) && !free {
					t.Fatalf("trial %d: the part left includes (%s, %s), which a row answers", trial, a, b)
				}
			}
		}
		if (left != nil) != wantLeft {
			t.Fatalf("trial %d: left = %v, but trying every record says %v", trial, left, wantLeft)
		}
		if wantLeft {
			leftOut++
		} else {
			answered++
		}
	}
	if answered < 100 || leftOut < 100 {
		t.Fatalf("answered = %d, left out = %d; the trials do not test both answers", answered, leftOut)
	}
}

// When the cuts run out the analysis says so: neither a gap nor silence.
func TestDecisionUnansweredStopsAtItsLimit(t *testing.T) {
	number := DecisionInput{Input: semantic.OperatorInputDeclaration{Type: semantic.OperatorInputNumber}}
	table := DecisionTable{Inputs: []DecisionInput{number}}
	at := func(low, high int64) DecisionTableRow {
		return DecisionTableRow{Conditions: []DecisionCellValue{{RangeValue: syntax.DecisionRange{
			Lower: big.NewRat(low, 1), LowerClosed: true, Upper: big.NewRat(high, 1)}}}}
	}
	rows := []DecisionTableRow{at(0, 1), at(1, 2), at(2, 3)}
	region := []syntax.DecisionRange{rows[0].Conditions[0].RangeValue}
	region[0].Upper = big.NewRat(3, 1)
	splits := 2
	if left := decisionUnanswered(table, rows[0], region, rows, &splits); left != nil || splits >= 0 {
		t.Fatalf("left = %v, splits = %d, want the limit to be reported", left, splits)
	}
}
