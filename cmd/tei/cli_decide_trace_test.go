package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The independently stated three-table fixture answers 5000 -> 1 -> 10 ->
// 100. NULL and absent source values remain distinguishable at the source,
// even though both leave the downstream feed unread.
func TestDecideMultiHopRetainsSourceEvidence(t *testing.T) {
	root := multihopCLIWorkspace(t)
	check := func(t *testing.T, p []decisionPredecessorReport, answer string, missing, unread bool) {
		t.Helper()
		if len(p) != 1 || p[0].Operator != "sales.rate" || p[0].Input != "rate" || len(p[0].Predecessors) != 1 {
			t.Fatalf("missing middle evidence: %+v", p)
		}
		source := p[0].Predecessors[0]
		if source.Operator != "sales.band" || source.Input != "band" || len(source.Predecessors) != 0 || source.CycleCut {
			t.Fatalf("unexpected source: %+v", source)
		}
		if source.Answer != answer || source.Offered != (answer != "") || p[0].Offered != (answer != "") {
			t.Fatalf("unexpected offers: %+v", p)
		}
		if missing != (strings.Join(source.Missing, ",") == "purchase_amount") ||
			unread != (strings.Join(source.Unread, ",") == "purchase_amount") {
			t.Fatalf("source state was lost: %+v", source)
		}
		if answer != "" && (len(source.Reasons) == 0 || len(p[0].Reasons) == 0 || p[0].Answer != "10") {
			t.Fatalf("source or middle row reasons missing: %+v", p)
		}
	}
	for _, c := range []struct {
		values, answer, final string
		missing, unread       bool
	}{
		{"purchase_amount=5000", "1", "100", false, false},
		{"purchase_amount=null", "", "", true, false},
		{"", "", "", false, true},
	} {
		t.Run(c.values, func(t *testing.T) {
			var out bytes.Buffer
			code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-values", c.values, "-format", "json"}, &out)
			if code != 0 || err != nil {
				t.Fatalf("code=%d err=%v", code, err)
			}
			var got decisionReport
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Answer != c.final {
				t.Fatalf("answer=%q, want %q", got.Answer, c.final)
			}
			check(t, got.Predecessors, c.answer, c.missing, c.unread)
		})
	}
	path := writeDecideRecords(t, root, `[{"purchase_amount":5000},{"purchase_amount":null},{}]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-records", path, "-format", "json"}, &out)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	var got decideBatchReport
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Records) != 3 || got.Records[0].Answer != "100" || len(got.Records[0].Reasons) == 0 {
		t.Fatalf("unexpected batch: %+v", got)
	}
	check(t, got.Records[0].Predecessors, "1", false, false)
	check(t, got.Records[1].Predecessors, "", true, false)
	check(t, got.Records[2].Predecessors, "", false, true)
}

func TestDecideMultiHopTextShowsEarlierStagesInOrder(t *testing.T) {
	root := multihopCLIWorkspace(t)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-values", "purchase_amount=5000"}, &out)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	text := out.String()
	first, second := strings.Index(text, "before: sales.band answered 1"), strings.Index(text, "before: sales.rate answered 10")
	if first < 0 || second <= first || !strings.Contains(text, "answer 100") {
		t.Fatalf("unexpected trace:\n%s", text)
	}
}
