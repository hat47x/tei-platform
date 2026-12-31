package main

import (
	"bytes"
	"strings"
	"testing"
)

// The record a DECISION_GAP shows is one a reader can give to `tei decide` as
// it is written, and the answer is that no row applies. The expected records
// are written here from the tables, not read back from validate.
func TestDecideAnswersNoMatchForTheRecordOfADecisionGap(t *testing.T) {
	cases := []struct {
		name string
		mark string
		rows string
		want string
	}{
		{"below the rows", " within purchase_amount 0 ..", "| 1 ..< 10 | 500 |\n| 10 .. | 300 |\n", "0.5"},
		{"between two rows", "", "| 0 .. 1 | 500 |\n| 2 .. | 300 |\n", "1.5"},
		{"above the rows", "", "| 0 .. 9.5 | 500 |\n", "10.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := decisionTableWorkspace(t, decisionTableSource(
				"<!-- tei: decision of sales.rate_for_amount unique"+tc.mark+" -->\n"+
					"| purchase_amount | answer |\n| --- | --- |\n"+tc.rows))
			var out bytes.Buffer
			if code, err := validateWorkspaceJSON(&out, root); err != nil || code != 0 {
				t.Fatalf("validate: code=%d err=%v output=%s", code, err, &out)
			}
			if got := strings.Count(out.String(), `"diagnostic":{"code":"DECISION_GAP"`); got != 1 {
				t.Fatalf("gaps = %d, want 1: %s", got, &out)
			}
			if !strings.Contains(out.String(), "the record is purchase_amount = "+tc.want+`"`) {
				t.Fatalf("the gap does not show purchase_amount = %s: %s", tc.want, &out)
			}
			code, report := runDecide(t, root, "sales.rate_for_amount", "purchase_amount="+tc.want)
			if code != 0 || report.Outcome != "no-match" {
				t.Fatalf("decide: code=%d outcome=%q, want no-match", code, report.Outcome)
			}
		})
	}
}
