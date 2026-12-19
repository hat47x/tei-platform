package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

func TestRuleAuthoringLocatesDuplicateInputDeclaration(t *testing.T) {
	const source = `namespace sales

operator sales.within:
  takes value: number
  takes high: any absent as zero
  takes high: number

operator sales.separate:
  takes value: number
  takes low: number
  takes high: number

rule sales.order_line.blocked:
  sales.order_line.quantity is sales.within high: 25

rule sales.order_line.healthy:
  sales.order_line.quantity is sales.separate high: sales.order_line.limit low: sales.order_line.limit
`
	for _, lf := range []string{"\n", "\r\n"} {
		src := strings.ReplaceAll(source, "\n", lf)
		ns, issues := syntax.RuleNamespace(mustParseFile(t, src))
		if len(ns.Operators) != 1 || ns.Operators[0].ID != "sales.separate" ||
			len(ns.Validations) != 1 || ns.Validations[0].ID != "sales.order_line.healthy" {
			t.Fatalf("ambiguous declaration must drop only its own operator and dependent rule: %+v (%+v)", ns, issues)
		}
		if len(issues) != 3 {
			t.Fatalf("want a declaration error, an independent mapping error, and the dependent rule's refusal: %+v", issues)
		}
		duplicate := issues[0]
		want := strings.Index(src, "takes high: number") + len("takes ")
		if duplicate.RuleID != "sales.within" ||
			!strings.Contains(duplicate.Msg, `input "high" is declared at both inputs[1] and inputs[2]`) ||
			duplicate.Span.Start.Offset != want || duplicate.Span.End.Offset != want+len("high") ||
			duplicate.Span.Start.Line != 6 || duplicate.Span.Start.Column != 9 {
			t.Fatalf("duplicate is not the second written name at line 6, column 9 (byte %d): %+v", want, duplicate)
		}
		if issues[1].RuleID != "sales.within" || !strings.Contains(issues[1].Msg, "declares value-absent mapping") ||
			issues[2].RuleID != "sales.order_line.blocked" || !strings.Contains(issues[2].Msg, "could not convert") {
			t.Fatalf("must preserve independent mapping and dependent refusal: %+v", issues)
		}
	}
}
