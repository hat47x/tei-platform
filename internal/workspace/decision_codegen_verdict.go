package workspace

import (
	"fmt"
	"strings"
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
// lower, no rows, an input kind it does not lower, and an order (§80). It is
// stated here rather than by calling the generator, because the page is built
// from a table and the generator also needs a package name; asking the
// generator would couple the page to the generator's signature.
func DecisionCodegenVerdictFor(table DecisionTable) DecisionCodegenVerdict {
	switch {
	case len(table.After) != 0:
		// The order is checked first because it is the one a reader is most
		// likely to write without knowing the limit: the table looks complete,
		// and only the generated code is missing.
		operators := make([]string, 0, len(table.After))
		for _, after := range table.After {
			operators = append(operators, string(after.Operator))
		}
		return DecisionCodegenVerdict{
			Reason: fmt.Sprintf(
				"この表は %s の後に当てるので、Go の関数へは下げられない。生成した関数は一つの記録だけを見て Workspace を持たないため、先の決定を決めることも、その答えを入力へ入れることもできない",
				joinDecisionOperators(operators),
			),
		}
	case len(table.Rows) == 0:
		return DecisionCodegenVerdict{Reason: "この表は行を述べていないので、Go の関数へは下げられない"}
	}
	return DecisionCodegenVerdict{Lowerable: true}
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
