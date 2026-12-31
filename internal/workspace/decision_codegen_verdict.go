package workspace

import (
	"fmt"
	"go/token"
	"strings"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// A decision table is lowered into a Go function by internal/codegen/decisiongen.
// That function decides one record and nothing else: it holds no Workspace, so it
// cannot decide the decision a table is applied after, and it cannot offer that
// answer to an input (§61, §78). The generator refuses such a table (§80).
//
// This file states the same limit in the reader's words, so the page and the
// list can tell a business reader which tables cannot become code and why. A
// reader who writes `after ... takes band` and then finds no generated function
// should meet the reason where the table is described, not in a generator's
// error message.

// DecisionCodegenVerdict is what can be said about lowering one table into Go.
type DecisionCodegenVerdict struct {
	// Lowerable is true when the generator accepts this table.
	Lowerable bool
	// Reason is why the generator refuses it, in the reader's words. It is
	// empty when Lowerable is true.
	Reason string
}

// DecisionCodegenVerdictFor states whether this table can be lowered into Go,
// and why not when it cannot.
//
// The verdict follows the generator's own refusals: a hit policy it does not
// lower, no rows, an input kind it does not lower, and an order (§80). The names
// that cannot be Go fields are checked only here, and the generator asks
// this verdict. It is
// stated here rather than by calling the generator, because the page is built
// from a table and the generator also needs a package name; asking the
// generator would couple the page to the generator's signature.
func DecisionCodegenVerdictFor(table DecisionTable) DecisionCodegenVerdict {
	// The order is checked first because it is the one a reader is most likely
	// to write without knowing the limit: the table looks complete, and only
	// the generated code is missing.
	if len(table.After) != 0 {
		operators := make([]string, 0, len(table.After))
		for _, after := range table.After {
			operators = append(operators, string(after.Operator))
		}
		return DecisionCodegenVerdict{Reason: fmt.Sprintf(
			"この表は %s の後に当てるので、Go の関数へは下げられない。生成した関数は一つの記録だけを見て Workspace を持たないため、先の決定を決めることも、その答えを入力へ入れることもできない",
			joinDecisionOperators(operators),
		)}
	}
	// The rest are the generator's own refusals (§82): a verdict that said
	// "lowerable" about a table the generator refuses would leave a reader
	// waiting for a function that never appears.
	switch table.HitPolicy {
	case syntax.DecisionHitPolicyUnique, syntax.DecisionHitPolicyFirst:
	default:
		return DecisionCodegenVerdict{Reason: fmt.Sprintf(
			"この表の一致方針は `%s` で、Go の関数へ下げられるのは `unique` と `first` だけなので、下げられない",
			table.HitPolicy,
		)}
	}
	if len(table.Rows) == 0 {
		return DecisionCodegenVerdict{Reason: "この表は行を述べていないので、Go の関数へは下げられない"}
	}
	for _, input := range table.Inputs {
		switch input.Input.Type {
		case semantic.OperatorInputNumber, semantic.OperatorInputText, semantic.OperatorInputTruth:
		default:
			return DecisionCodegenVerdict{Reason: fmt.Sprintf(
				"この表は入力を `%s` として読むが、Go の関数へ下げられるのは数・文字・真偽だけなので、下げられない",
				input.Input.Type,
			)}
		}
	}
	// Each input becomes one exported field of the generated record.
	fields := map[string]string{}
	for _, input := range table.Inputs {
		field := DecisionFieldName(input.Name)
		if !token.IsIdentifier(field) || !token.IsExported(field) {
			return DecisionCodegenVerdict{Reason: fmt.Sprintf(
				"入力 `%s` は Go の公開された項目名にできないので、下げられない", input.Name,
			)}
		}
		if other, taken := fields[field]; taken {
			return DecisionCodegenVerdict{Reason: fmt.Sprintf(
				"入力 `%s` と `%s` は Go では同じ項目名 `%s` になるので、下げられない", other, input.Name, field,
			)}
		}
		fields[field] = input.Name
	}
	return DecisionCodegenVerdict{Lowerable: true}
}

// DecisionFieldName is the Go field name the generator gives an input.
func DecisionFieldName(name string) string {
	var builder strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			continue
		}
		builder.WriteString(strings.ToUpper(part[:1]))
		builder.WriteString(part[1:])
	}
	return builder.String()
}

// joinDecisionOperators writes the decisions an order names, in the order the
// mark states them, so a refusal names every decision it blames.
func joinDecisionOperators(operators []string) string {
	quoted := make([]string, 0, len(operators))
	for _, operator := range operators {
		quoted = append(quoted, "`"+operator+"`")
	}
	return strings.Join(quoted, "、")
}
