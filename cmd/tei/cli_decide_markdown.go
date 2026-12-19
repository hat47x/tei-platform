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
	if len(report.Derived) > 0 {
		// The derivation is stated before the rows it fed, so a reader meets the
		// declared rules before the values those rules produced. The rules are
		// the mark's declared references in written order: a rule that stopped
		// the conjunction may have left later declared rules unread. The actual
		// evaluation range and local undecided causes are separate.
		page.WriteString("\n## 導出した入力\n\n")
		page.WriteString("この表の mark が導出を宣言した入力です。規則は mark に書いた順で、値はその導出が決めた値です。\n\n")
		for _, derived := range report.Derived {
			input := workspace.MarkdownReportCode(derived.Input)
			rules := make([]string, 0, len(derived.Rules))
			for _, rule := range derived.Rules {
				rules = append(rules, workspace.MarkdownReportCode(rule))
			}
			fmt.Fprintf(&page, "- %s の宣言された規則: %s\n", input, strings.Join(rules, "、"))
			evaluated := make([]string, 0, len(derived.EvaluatedRules))
			for _, rule := range derived.EvaluatedRules {
				evaluated = append(evaluated, workspace.MarkdownReportCode(rule))
			}
			fmt.Fprintf(&page, "- %s の実際の評価範囲: %s\n", input, strings.Join(evaluated, "、"))
			if derived.ReplacedByPredecessor != "" {
				fmt.Fprintf(&page, "- %s の最終判定での入力元: 前段 %s（この導出結果とは別です）\n", input, workspace.MarkdownReportCode(derived.ReplacedByPredecessor))
			}
			if derived.Value != "" {
				fmt.Fprintf(&page, "- %s の導出の値: %s\n", input, workspace.MarkdownReportCode(derived.Value))
				continue
			}
			cause := derived.Undecided
			if cause == "" {
				cause = "理由は記録されていません"
			}
			fmt.Fprintf(&page, "- %s の導出: 判定できない（%s）\n", input, decisionMarkdownEscape(cause))
			for _, reason := range derived.UndecidedReasons {
				fmt.Fprintf(&page, "- %s の導出時の理由: %s、規則 %s、属性 %s", input, workspace.MarkdownReportCode(reason.Reason), workspace.MarkdownReportCode(reason.Rule), workspace.MarkdownReportCode(reason.Attribute))
				if reason.Relation != "" {
					fmt.Fprintf(&page, "、関連 %s", workspace.MarkdownReportCode(reason.Relation))
				}
				page.WriteString("\n")
			}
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
