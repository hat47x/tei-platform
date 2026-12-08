package decisiontable

import (
	"testing"

	"tei/internal/core"
)

// The expected answers follow from three independently stated tables:
// amount 5000 -> 1 -> 10 -> 100; amount 12000 -> 2 -> 20 -> 200.
func multihopFixture(t *testing.T) DecisionTables {
	t.Helper()
	makeTable := func(id core.CanonicalID, input string, after []DecisionFeed, rows [][2]string) DecisionTable {
		d := DecisionTable{Operator: id, HitPolicy: DecisionHitPolicyUnique, Inputs: []DecisionInput{numberInput(input)}, After: after}
		for _, r := range rows {
			d.Rows = append(d.Rows, DecisionTableRow{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, r[0], r[0])}}, Answer: r[1]})
		}
		return d
	}
	return DecisionTables{
		makeTable("sales.band", "amount", nil, [][2]string{{"5000", "1"}, {"12000", "2"}}),
		makeTable("sales.rate", "band", []DecisionFeed{{Operator: "sales.band", Takes: "band"}}, [][2]string{{"1", "10"}, {"2", "20"}}),
		makeTable("sales.discount", "rate", []DecisionFeed{{Operator: "sales.rate", Takes: "rate"}}, [][2]string{{"10", "100"}, {"20", "200"}}),
	}
}

func TestOrderedDecisionMultiHopDeclaredFeeds(t *testing.T) {
	tables := multihopFixture(t)
	for _, c := range []struct {
		name        string
		amount      DecisionInputValue
		outcome     DecisionOutcome
		answer      string
		predecessor string
	}{
		{"lower", presentNumber(t, "5000"), DecisionMatched, "100", "10"},
		{"upper", presentNumber(t, "12000"), DecisionMatched, "200", "20"},
		{"gap", presentNumber(t, "-1"), DecisionUndecided, "", ""},
		{"null", DecisionInputValue{State: DecisionValueNull}, DecisionUndecided, "", ""},
		{"unread", DecisionInputValue{State: DecisionValueNotFetched}, DecisionUndecided, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, band := range []string{"1", "2"} {
				for _, rate := range []string{"10", "20"} {
					record := DecisionRecord{"amount": c.amount, "band": presentNumber(t, band), "rate": presentNumber(t, rate)}
					got, err := ApplyOrderedDecision(tables, "sales.discount", record, nil)
					if err != nil {
						t.Fatal(err)
					}
					if got.Inference.Outcome != c.outcome || got.Inference.Answer != c.answer {
						t.Fatalf("band=%s rate=%s: outcome=%s answer=%q, want %s %q", band, rate, got.Inference.Outcome, got.Inference.Answer, c.outcome, c.answer)
					}
					if len(got.Predecessors) != 1 || got.Predecessors[0].Inference.Answer != c.predecessor || got.Predecessors[0].Offered != (c.outcome == DecisionMatched) {
						t.Fatalf("unexpected predecessor: %+v", got.Predecessors)
					}
				}
			}
		})
	}
}

func TestOrderedDecisionEmptyBatchValidatesReachableDeclarations(t *testing.T) {
	tables := multihopFixture(t)
	if got, err := ApplyOrderedDecisionToRecords(tables, "sales.discount", nil, nil); err != nil || len(got.Records) != 0 {
		t.Fatalf("valid empty batch: %+v %v", got, err)
	}
	if _, err := ApplyOrderedDecisionToRecords(tables, "sales.discount", nil, []DecisionAnswerBinding{{From: "sales.rate", To: "not_an_input"}}); err == nil {
		t.Fatal("invalid caller binding accepted for empty batch")
	}
	if _, err := ApplyOrderedDecisionToRecords(tables[1:], "sales.discount", nil, nil); err == nil {
		t.Fatal("missing nested predecessor accepted for empty batch")
	}
	tables = multihopFixture(t)
	tables[1].After[0].Takes = "not_an_input"
	if _, err := ApplyOrderedDecisionToRecords(tables, "sales.discount", nil, nil); err == nil {
		t.Fatal("invalid nested declaration accepted for empty batch")
	}
}

func TestOrderedDecisionMultiHopBatchKeepsRowsIndependent(t *testing.T) {
	tables := multihopFixture(t)
	records := []DecisionRecord{
		{"amount": presentNumber(t, "5000"), "band": presentNumber(t, "2")},
		{"amount": DecisionInputValue{State: DecisionValueNull}, "band": presentNumber(t, "1")},
		{"amount": presentNumber(t, "12000"), "band": presentNumber(t, "1")},
	}
	got, err := ApplyOrderedDecisionToRecords(tables, "sales.discount", records, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Records) != 3 {
		t.Fatalf("records = %d, want 3", len(got.Records))
	}
	for i, want := range []struct {
		outcome DecisionOutcome
		answer  string
	}{{DecisionMatched, "100"}, {DecisionUndecided, ""}, {DecisionMatched, "200"}} {
		record := got.Records[i]
		if record.Index != i || record.Ordered.Inference.Outcome != want.outcome || record.Ordered.Inference.Answer != want.answer {
			t.Fatalf("record %d: %+v, want %+v", i, record, want)
		}
	}
}
