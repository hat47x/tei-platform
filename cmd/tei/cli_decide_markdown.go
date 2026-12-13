package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/workspace"
)

func decisionMarkdownEscape(s string) string {
	return workspace.MarkdownReportText(s)
}

func writeDecisionMarkdown(out io.Writer, table workspace.DecisionTable, report decisionReport) error {
	var page strings.Builder
	page.WriteString(workspace.DecisionReportHeader(table))
	page.WriteString("\n## この記録の判定\n\n")
	switch report.Outcome {
	case "matched":
		fmt.Fprintf(&page, "- 結果: 一致（`matched`）\n- 答えた行: %d\n- 答え: %s\n", report.Row, workspace.MarkdownReportCode(report.Answer))
	case "no-match":
		page.WriteString("- 結果: この記録に当たる行はありません（`no-match`）。\n")
	case "conflict":
		fmt.Fprintf(&page, "- 結果: 複数の行が当たり、答えを一つに決められません（`conflict`）。\n- 当たった行: %s\n", joinDecisionRows(report.Rows))
	case "undecided":
		page.WriteString("- 結果: この記録では判定できません（`undecided`）。\n")
		if len(report.Unread) > 0 {
			fmt.Fprintf(&page, "- 読み取っていない入力（not read）: %s\n", decisionMarkdownEscape(strings.Join(report.Unread, ", ")))
		}
		if len(report.Missing) > 0 {
			fmt.Fprintf(&page, "- 記録に値がない入力（no value）: %s\n", decisionMarkdownEscape(strings.Join(report.Missing, ", ")))
		}
	}
	if len(report.Reasons) > 0 {
		page.WriteString("\n## 読む値\n\n| 行 | この行が当たるか | 入力 | 表の条件 | 記録の値 | 条件が成り立つか |\n| --- | --- | --- | --- | --- | --- |\n")
		yes := func(b bool) string {
			if b {
				return "はい"
			}
			return "いいえ"
		}
		for _, row := range report.Reasons {
			for _, c := range row.Conditions {
				fmt.Fprintf(&page, "| %d | %s | %s | %s | %s | %s |\n", row.Row, yes(row.Applies), decisionMarkdownEscape(c.Input), decisionMarkdownEscape(c.Stated), decisionMarkdownEscape(c.Held), yes(c.Matched))
			}
		}
	}
	if len(report.Predecessors) > 0 {
		page.WriteString("\n## 先に行った判定\n\n")
		for _, p := range report.Predecessors {
			op, answer, input := workspace.MarkdownReportCode(p.Operator), workspace.MarkdownReportCode(p.Answer), workspace.MarkdownReportCode(p.Input)
			switch {
			case p.Offered:
				fmt.Fprintf(&page, "- %s の行 %d が %s と答え、%s に渡しました。\n", op, p.Row, answer, input)
			case p.Outcome == "matched" && p.Input != "":
				fmt.Fprintf(&page, "- %s の行 %d が %s と答えましたが、%s に渡せませんでした。\n", op, p.Row, answer, input)
			case p.Outcome == "matched":
				fmt.Fprintf(&page, "- %s の行 %d が %s と答えました。\n", op, p.Row, answer)
			default:
				fmt.Fprintf(&page, "- %s は答えませんでした（%s）。\n", op, workspace.MarkdownReportCode(p.Outcome))
			}
		}
	}
	page.WriteString("\n## この判定の範囲\n\n")
	for _, limit := range report.AuthorityLimits {
		fmt.Fprintf(&page, "- %s\n", decisionMarkdownEscape(limit))
	}
	_, err := io.WriteString(out, page.String())
	return err
}
