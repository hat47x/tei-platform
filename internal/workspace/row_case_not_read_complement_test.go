package workspace

import (
	"strings"
	"testing"

	"tei/internal/validation"
)

// Section 8 adds one check for the examples: an example that states it holds or
// does not hold while a cell was not read must agree with the example that fills
// that cell in. The row form states a whole relation, and section 8.1's two forms
// carry the same contract, so the check reaches the row form through the product
// path (Load then Validate).
func TestTEIMDRefusesDisagreeingRowExamplesThroughTheProductPath(t *testing.T) {
	cases := []struct {
		name      string
		expecting string
		first     string
		second    string
		wantErr   bool
	}{
		{
			name: "a not-read cell expected to hold, beside the filled row expected not to",
			first: "<!-- tei: cases of sales.every_at_most expecting satisfied -->\n" +
				"| value | limit |\n| --- | --- |\n| 2 | not-fetched |\n",
			second: "<!-- tei: cases of sales.every_at_most expecting not-satisfied -->\n" +
				"| value | limit |\n| --- | --- |\n| 2 | 5 |\n",
			wantErr: true,
		},
		{
			name: "the same two examples agreeing",
			first: "<!-- tei: cases of sales.every_at_most expecting satisfied -->\n" +
				"| value | limit |\n| --- | --- |\n| 2 | not-fetched |\n",
			second: "<!-- tei: cases of sales.every_at_most expecting satisfied -->\n" +
				"| value | limit |\n| --- | --- |\n| 2 | 5 |\n",
		},
		{
			name: "an undecided example beside the filled row",
			first: "<!-- tei: cases of sales.every_at_most expecting undecided -->\n" +
				"| value | limit |\n| --- | --- |\n| 2 | not-fetched |\n",
			second: "<!-- tei: cases of sales.every_at_most expecting satisfied -->\n" +
				"| value | limit |\n| --- | --- |\n| 2 | 5 |\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-row-complement.tei.md",
				"# 行集合の補い\n\n"+
					"```tei\nnamespace sales\n\n"+
					"operator sales.every_at_most:\n"+
					"  takes value: number of each row\n"+
					"  takes limit: number\n```\n\n"+
					tc.first+"\n"+tc.second)
			loaded, err := Load(root)
			if err != nil {
				t.Fatalf("the tables did not load: %v", err)
			}
			var messages []string
			for _, diagnostic := range validation.Validate(loaded.World) {
				messages = append(messages, diagnostic.Code+" "+diagnostic.Message)
			}
			if tc.wantErr {
				joined := strings.Join(messages, "\n")
				if !strings.Contains(joined, "SEMANTIC_OPERATOR_ROW_CASE_NOT_READ_DISAGREES") {
					t.Fatalf("disagreeing row examples were accepted: %v", messages)
				}
				if !strings.Contains(joined, "limit") {
					t.Fatalf("the refusal does not name the unread input: %s", joined)
				}
				return
			}
			if len(messages) != 0 {
				t.Fatalf("consistent row examples were refused: %v", messages)
			}
		})
	}
}
