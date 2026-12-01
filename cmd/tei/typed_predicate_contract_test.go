package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedPredicateContractExamplesThroughCLI(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	for _, tc := range []struct{ kind, single, every, signature, header, yes, no string }{
		{"text", "non-empty", "every-non-empty", "takes value: text", "| value |", `| " " |`, `| "" |`},
		{"truth", "is-false", "every-is-false", "takes value: truth", "| value |", "| false |", "| true |"},
		{"presence", "is-absent", "every-absent", "takes value: presence", "| value |", "| absent |", "| present |"},
		{"any", "different-from", "every-different-from", "takes value: any\n  takes other: any", "| value | other |", `| 100 | "100" |`, "| 100 | 100.0 |"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			for _, rows := range []bool{false, true} {
				name, signature, contract := tc.single, tc.signature, ""
				separators := "|" + strings.Repeat(" --- |", strings.Count(tc.header, "|")-1)
				const op = "organization.test_predicate"
				if rows {
					name = tc.every
					signature = strings.ReplaceAll(signature, ": "+tc.kind, ": "+tc.kind+" of each row")
					contract = fmt.Sprintf("<!-- tei: cases of %s expecting satisfied -->\n%s\n%s\n%s\n\n<!-- tei: cases of %s expecting not-satisfied -->\n%s\n%s\n%s\n", op, tc.header, separators, tc.yes, op, tc.header, separators, tc.no)
				} else {
					contract = fmt.Sprintf("<!-- tei: cases of %s -->\n%s expect |\n%s --- |\n%s satisfied |\n%s not-satisfied |\n", op, tc.header, separators, tc.yes, tc.no)
				}
				selection := ruleExampleSelection + fmt.Sprintf("  - operator: %s\n    use: tei.%s.%s\n", op, tc.kind, name)
				root := ruleExampleWorkspace(t, selection, "")
				source := filepath.Join(root, "semantic", "organization", "predicate.tei.md")
				document := fmt.Sprintf("# Predicate\n\n```tei\nnamespace organization\n\noperator %s:\n  %s\n```\n\n%s", op, signature, contract)
				if err := os.WriteFile(source, []byte(document), 0o644); err != nil {
					t.Fatal(err)
				}
				out, code := runCLIProcess(t, binary, "validate", "-workspace", root, "-json")
				var report ruleExampleReport
				if err := json.Unmarshal(out, &report); err != nil || code != 0 || !report.OK {
					t.Fatalf("%s: valid examples: exit=%d decode=%v\n%s", name, code, err, out)
				}
				invalid := strings.Replace(document, "not-satisfied", "satisfied", 1)
				if err := os.WriteFile(source, []byte(invalid), 0o644); err != nil {
					t.Fatal(err)
				}
				if out, code := runCLIProcess(t, binary, "validate", "-workspace", root, "-json"); code == 0 || !strings.Contains(string(out), "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
					t.Fatalf("%s: wrong example: exit=%d\n%s", name, code, out)
				}
			}
		})
	}
}
