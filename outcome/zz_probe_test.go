package decisiongen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/decisiongen"
	"tei/internal/workspace"
)

// probe: does an authored source with two inputs differing only in underscores load?
func TestProbeCollisions(t *testing.T) {
	src := filepath.Join("..", "..", "..", "examples", "decision-table")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	sales := filepath.Join(dir, "semantic", "sales")
	edit := func(name, old, new string) {
		b, _ := os.ReadFile(filepath.Join(sales, name))
		s := strings.ReplaceAll(string(b), "\r\n", "\n")
		if !strings.Contains(s, old) {
			t.Fatalf("%s lacks %q", name, old)
		}
		os.WriteFile(filepath.Join(sales, name), []byte(strings.Replace(s, old, new, 1)), 0o644)
	}
	edit("operators.tei.md", "takes purchase_amount: number", "takes purchase_amount: number\n  takes purchase__amount: number")
	b, _ := os.ReadFile(filepath.Join(sales, "shipping-band.tei.md"))
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	i := strings.Index(s, "| purchase_amount |")
	s = s[:i] + "| purchase_amount | purchase__amount | answer |\n| --- | --- | --- |\n| 0 ..< 10000 | 0 .. | 500 |\n| 10000 .. | 0 .. | 300 |\n"
	s = strings.Replace(s, " within purchase_amount 0 ..", "", 1)
	os.WriteFile(filepath.Join(sales, "shipping-band.tei.md"), []byte(s), 0o644)
	result, err := workspace.Load(dir)
	if err != nil {
		t.Logf("PROBE load error: %v", err)
		return
	}
	t.Logf("PROBE loaded tables=%d issues=%v", len(result.DecisionTables), result.Issues)
	for _, table := range result.DecisionTables {
		_, err := decisiongen.Generate(table, "rules")
		t.Logf("PROBE verdict=%+v generate=%v", workspace.DecisionCodegenVerdictFor(table), err)
	}
}
