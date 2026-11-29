package workspace

import (
	"strings"
	"testing"
)

// Section 8.7 fixes how a `absent as <name>` declared on a typed input is read:
// the shipped implementation that declares the name answers with a value of the
// input's type, so the declaration is accepted for `date`, `text` and `truth`.
// `any` declares no type, so a name there would have no type to be read as, and
// the declaration stays refused.
func TestTEIMDAcceptsATypedAbsentMappingOnlyWhereATypeIsDeclared(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		wantErr bool
		want    string
	}{
		{kind: "date"},
		{kind: "text"},
		{kind: "truth"},
		{kind: "any", wantErr: true, want: "declares no type"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			root := copyTEIMDRuleWorkspace(t)
			rewriteTEIMDTestFile(t, root, "tei.workspace.yaml", "tei.rule-authoring/v0", "tei.authoring/v1")
			writeTEIMDTestFile(t, root, "semantic/sales/zz-absent-mapping.tei.md",
				"# 型付きの読み替え\n\n"+
					"```tei\nnamespace sales\n\n"+
					"operator sales.op_"+tc.kind+":\n"+
					"  takes value: "+tc.kind+"\n"+
					"  takes other: "+tc.kind+" absent as open\n```\n")
			loaded, err := Load(root)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("a mapping on an %s input was accepted", tc.kind)
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("the refusal does not say %q: %v", tc.want, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("a mapping on a %s input was refused: %v", tc.kind, err)
			}
			// The mapping reaches the meaning, where the evaluator asks the
			// selected implementation for it.
			found := false
			for _, ns := range loaded.World.Semantics {
				for _, operator := range ns.Operators {
					if string(operator.ID) != "sales.op_"+tc.kind {
						continue
					}
					if len(operator.Inputs) < 2 || operator.Inputs[1].AbsentAs != "open" {
						t.Fatalf("the %s input's mapping did not reach the meaning: %+v", tc.kind, operator.Inputs)
					}
					found = true
				}
			}
			if !found {
				t.Fatalf("operator sales.op_%s is not in the meaning", tc.kind)
			}
		})
	}
}
