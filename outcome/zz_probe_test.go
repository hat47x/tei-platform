package decisiongen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/decisiongen"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// probe: what breaks when tables share a package.
func TestProbeCollisions(t *testing.T) {
	build := func(label string, tables ...workspace.DecisionTable) {
		dir := t.TempDir()
		write := func(name string, b []byte) {
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write("go.mod", []byte("module decided\n\ngo 1.21\n"))
		for i, table := range tables {
			g, err := decisiongen.Generate(table, "rules")
			if err != nil {
				t.Logf("PROBE %s: generate %d: %v", label, i, err)
				return
			}
			write("d"+string(rune('a'+i))+".go", g)
		}
		support, _ := os.ReadFile("support.go")
		write("support.go", []byte(strings.Replace(string(support), "package decisiongen", "package rules", 1)))
		cmd := exec.Command("go", "build", "./...")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		t.Logf("PROBE %s: ok=%t %s", label, err == nil, strings.ReplaceAll(string(out), "\n", " | "))
	}
	one := discountTable()
	other := discountTable()
	other.Operator = core.MustCanonicalID("purchase.fee_rate")
	build("one table", one)
	build("two different names", one, other)
	left, right := discountTable(), discountTable()
	left.Operator = core.MustCanonicalID("sales_tax.rate")
	right.Operator = core.MustCanonicalID("sales.tax_rate")
	build("same function name", left, right)
	field := discountTable()
	for _, name := range []string{"member__class", "member_class_"} {
		x := field
		x.Inputs = append([]workspace.DecisionInput{}, field.Inputs...)
		x.Inputs[1] = workspace.DecisionInput{Name: name, Input: semantic.OperatorInputDeclaration{Name: name, Type: semantic.OperatorInputText}}
		x.Rows = []workspace.DecisionTableRow{{Conditions: []workspace.DecisionCellValue{{Kind: syntax.DecisionCellExactValue, ExactValue: "a"}, {Kind: syntax.DecisionCellExactValue, ExactValue: "b"}}, Answer: "1"}}
		build("fields member_class and "+name, x)
	}
}
