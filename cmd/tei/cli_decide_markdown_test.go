package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/workspace"
)

func TestDecideMarkdownOutcomes(t *testing.T) {
	cases := []struct {
		name, table, values, outcome string
		row                          int
		answer, text                 string
	}{
		{"boundary", decideTable, "member_class=standard,purchase_amount=10000", "matched", 2, "5", "row 2\tanswer 5"},
		{"below", decideTable, "member_class=standard,purchase_amount=9999", "matched", 1, "0", "row 1\tanswer 0"},
		{"no_match", decideTable, "member_class=gold,purchase_amount=5000", "no-match", 0, "", "no row applies"},
		{"conflict", decideTable + "| \"standard\" | 0 .. | 99 |\n", "member_class=standard,purchase_amount=5000", "conflict", 0, "", "rows 1, 4"},
		{"first", strings.Replace(decideTable, "unique", "first", 1) + "| \"standard\" | 0 .. | 99 |\n", "member_class=standard,purchase_amount=5000", "matched", 1, "0", "row 1\tanswer 0"},
		{"unread", decideTable, "member_class=standard", "undecided", 0, "", "not read: purchase_amount"},
		{"missing", decideTable, "member_class=standard,purchase_amount=null", "undecided", 0, "", "no value: purchase_amount"},
		{"both", decideTable, "purchase_amount=null", "undecided", 0, "", "not read: member_class; no value: purchase_amount"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := decideWorkspace(t, tc.table)
			for _, format := range []string{"text", "json", "markdown"} {
				var out bytes.Buffer
				code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.rate", "-values", tc.values, "-format", format}, &out)
				if code != 0 || err != nil {
					t.Fatalf("%s: code=%d err=%v output=%s", format, code, err, out.String())
				}
				switch format {
				case "text":
					if !strings.Contains(out.String(), tc.text) {
						t.Errorf("text: %s", out.String())
					}
				case "json":
					r := decodeDecideResult(t, out.Bytes())
					if r.Outcome != tc.outcome || r.Row != tc.row || r.Answer != tc.answer {
						t.Errorf("json: %+v", r)
					}
					if tc.name == "conflict" && !reflect.DeepEqual(r.Rows, []int{1, 4}) {
						t.Errorf("conflict rows: %v", r.Rows)
					}
					if tc.name == "unread" && !reflect.DeepEqual(r.Unread, []string{"purchase_amount"}) {
						t.Errorf("unread: %v", r.Unread)
					}
					if tc.name == "missing" && !reflect.DeepEqual(r.Missing, []string{"purchase_amount"}) {
						t.Errorf("missing: %v", r.Missing)
					}
					if tc.name == "both" && (!reflect.DeepEqual(r.Unread, []string{"member_class"}) || !reflect.DeepEqual(r.Missing, []string{"purchase_amount"})) {
						t.Errorf("unread %v missing %v", r.Unread, r.Missing)
					}
				case "markdown":
					page := out.String()
					block := strings.Split(strings.Split(page, "## この記録の判定\n")[1], "\n## ")[0]
					if !strings.Contains(block, "`"+tc.outcome+"`") {
						t.Errorf("outcome: %s", block)
					}
					if tc.row != 0 && (!strings.Contains(block, fmt.Sprintf("- 答えた行: %d", tc.row)) || !strings.Contains(block, "- 答え: `"+tc.answer+"`")) {
						t.Errorf("answer: %s", block)
					}
					if tc.row == 0 && (strings.Contains(block, "- 答えた行:") || strings.Contains(block, "- 答え:")) {
						t.Errorf("unexpected winner: %s", block)
					}
					if tc.name == "conflict" && !strings.Contains(block, "当たった行: 1, 4") {
						t.Errorf("conflict: %s", block)
					}
					if tc.name == "first" && !strings.Contains(page, "表の順序が優先順位。上から順に見て最初に当たった行が答え") {
						t.Errorf("first policy: %s", page)
					}
					if tc.name == "unread" && !strings.Contains(block, `読み取っていない入力（not read）: purchase\_amount`) {
						t.Errorf("unread: %s", block)
					}
					if tc.name == "missing" && !strings.Contains(block, `記録に値がない入力（no value）: purchase\_amount`) {
						t.Errorf("missing: %s", block)
					}
					if tc.name == "both" && (!strings.Contains(block, `読み取っていない入力（not read）: member\_class`) || !strings.Contains(block, `記録に値がない入力（no value）: purchase\_amount`)) {
						t.Errorf("both: %s", block)
					}
					if tc.outcome == "undecided" && strings.Contains(page, "## 読む値") {
						t.Errorf("unexpected evidence: %s", page)
					}
				}
			}
		})
	}
}

func TestDecideMarkdownPredecessorStates(t *testing.T) {
	cases := []struct {
		p    decisionPredecessorReport
		want string
	}{
		{decisionPredecessorReport{Operator: "earlier", Outcome: "matched", Row: 1, Answer: "1", Input: "x"}, "`x` に渡せませんでした"},
		{decisionPredecessorReport{Operator: "earlier", Outcome: "matched", Row: 1, Answer: "1"}, "`1` と答えました。"},
		{decisionPredecessorReport{Operator: "earlier", Outcome: "no-match"}, "答えませんでした（`no-match`）"},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := writeDecisionMarkdown(&out, workspace.DecisionTable{}, decisionReport{Predecessors: []decisionPredecessorReport{tc.p}})
		if err != nil || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), "渡しました") {
			t.Errorf("err=%v page=%s", err, out.String())
		}
	}
}

func TestDecideMarkdownEscapesEvidence(t *testing.T) {
	var out bytes.Buffer
	report := decisionReport{Outcome: "matched", Row: 1, Answer: "a`b", Reasons: []decisionRowReasonReport{{Row: 1, Applies: true, Conditions: []decisionConditionReport{{Input: "a|b", Stated: "[1, 2)", Held: "x\ny", Matched: true}}}}}
	if err := writeDecisionMarkdown(&out, workspace.DecisionTable{}, report); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- 答え: ``a`b``", `a\|b`, `\[1, 2)`, "x<br>y"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q: %s", want, out.String())
		}
	}
}

func TestDecideMarkdownEvidenceAndPredecessor(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.rate", "-values", "member_class=standard,purchase_amount=5000", "-format", "markdown"}, &out)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	for _, want := range []string{"| 1 | はい | member\\_class |", "| 2 | いいえ | member\\_class |", "| 2 | いいえ | purchase\\_amount | \\[10000, +inf) | 5000 | いいえ |"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q: %s", want, out.String())
		}
	}
	out.Reset()
	code, err = runDecideCommandLine([]string{"-workspace", feedWorkspace(t), "-operator", "sales.final_rate", "-values", "purchase_amount=5000", "-feed", "sales.rate=band", "-format", "markdown"}, &out)
	if code != 0 || err != nil || strings.Count(out.String(), "# sales.") != 1 || !strings.Contains(out.String(), "- 答え: `10`") || !strings.Contains(out.String(), "`sales.rate` の行 1 が `1` と答え、`band` に渡しました。") {
		t.Fatalf("code=%d err=%v output=%s", code, err, out.String())
	}
}

func TestDecideMarkdownRecordAndInvalidFormats(t *testing.T) {
	record := filepath.Join(t.TempDir(), "record.json")
	data := `{"governance.exception.valid_from":"2026-04-01","governance.exception.valid_to":"2026-06-30","governance.exception.revoked_on":"","governance.exception.approved_on":"2026-03-15","governance.exception.approved_by":"tanaka","governance.exception.approver_role":"sales-manager","governance.exception.required_role":"sales-manager","governance.exception.requested_by":"sato","governance.exception.evaluated_on":"2026-07-01"}`
	if err := os.WriteFile(record, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", filepath.Join("..", "..", "examples", "regulation-governance"), "-operator", "governance.exception_coverage", "-record", record, "-values", "exception_scope_matches=true", "-format", "markdown"}, &out)
	if code != 0 || err != nil || !strings.Contains(out.String(), "- 答えた行: 3\n- 答え: `\"control-required\"`") {
		t.Fatalf("code=%d err=%v page=%s", code, err, out.String())
	}
	// `-format mermaid` is not a form `decide` answers in; the page for a set of
	// records used to be refused here too, and §109 lifted that refusal (the
	// records page has its own test file now).
	for _, args := range [][]string{{"-format", "mermaid"}} {
		out.Reset()
		code, err = runDecideCommandLine(args, &out)
		if code != 2 || err == nil || out.Len() != 0 {
			t.Errorf("%v: code=%d err=%v output=%s", args, code, err, out.String())
		}
	}
}
