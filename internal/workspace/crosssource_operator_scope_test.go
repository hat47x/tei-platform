package workspace

import (
	"strings"
	"testing"

	"tei/internal/validation"
)

// A rule may be written in one source and the operator it names in another. When
// the operator reads every row of a relation, the rule has to name that relation
// ("per <relation>"), and a rule over an operator that reads one record may not
// name one. The authoring surface sees one source at a time, so it cannot know
// which side applies; the World, which holds the declaration, decides.
//
// Before this, a row-scoped operator declared in another source made every rule
// that named it fail at Load with "operator accepts no scope", and a rule that
// omitted the scope was accepted and then asked of one record. Measured on main:
//
//	row-scoped operator + rule with `per`   -> PARSE_ERROR "accepts no scope, but ... was authored"
//	row-scoped operator + rule without `per` -> ok (the rule would be read row by row)
func TestTEIMDDecidesAScopeForARuleWhoseOperatorIsInAnotherSource(t *testing.T) {
	const rowScopedOperator = "operator sales.every_at_most:\n" +
		"  takes value: number of each row\n" +
		"  takes limit: number\n"
	const oneRecordOperator = "operator sales.at_most:\n" +
		"  takes value: number\n" +
		"  takes limit: number\n"

	cases := []struct {
		name     string
		operator string
		rule     string
		wantErr  string
	}{
		{
			name:     "a row-scoped operator with the relation named",
			operator: rowScopedOperator,
			rule: "rule sales.order.lines.quantity_at_most_5:\n" +
				"  sales.order_line.quantity is sales.every_at_most limit: 5 per sales.order.lines\n",
		},
		{
			name:     "a row-scoped operator without the relation",
			operator: rowScopedOperator,
			rule: "rule sales.order.lines.quantity_at_most_5:\n" +
				"  sales.order_line.quantity is sales.every_at_most limit: 5\n",
			wantErr: "SEMANTIC_VALIDATION_OPERATOR_RELATION_REQUIRED",
		},
		{
			name:     "a one-record operator with a relation it does not read",
			operator: oneRecordOperator,
			rule: "rule sales.order_line.quantity_at_most_5:\n" +
				"  sales.order_line.quantity is sales.at_most limit: 5 per sales.order.lines\n",
			wantErr: "SEMANTIC_VALIDATION_RELATION_NOT_ALLOWED",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/aa-operator.tei.md",
				"# 演算子\n\n```tei\nnamespace sales\n\n"+tc.operator+"```\n")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-rule.tei.md",
				"# 規則\n\n```tei\nnamespace sales\n\n"+tc.rule+"```\n")
			loaded, err := Load(root)
			if err != nil {
				t.Fatalf("the rule was refused where it was read, not where the declaration is in hand: %v", err)
			}
			codes := map[string]string{}
			for _, diagnostic := range validation.Validate(loaded.World) {
				codes[diagnostic.Code] = diagnostic.Message
			}
			if tc.wantErr == "" {
				if len(codes) != 0 {
					t.Fatalf("a correct cross-source rule was refused: %+v", codes)
				}
				return
			}
			message, found := codes[tc.wantErr]
			if !found {
				t.Fatalf("%s was not reported; got %+v", tc.wantErr, codes)
			}
			// The refusal names the rule at least; a finding that names only
			// the rule is enough to find the statement to fix.
			if !strings.Contains(message, "sales.order_line.quantity_at_most_5") &&
				!strings.Contains(message, "sales.order.lines.quantity_at_most_5") {
				t.Fatalf("the refusal does not name the rule: %s", message)
			}
		})
	}
}
