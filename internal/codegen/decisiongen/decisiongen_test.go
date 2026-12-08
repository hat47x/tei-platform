package decisiongen_test

import (
	"math/big"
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

// These tests generate Go from a decision table and run it. The expected
// answers are written from the table, not read back from the generated code:
// the point of generating is that the table is the source, so a test that takes
// its expectations from the output would not check anything.

func decisionRange(lower string, lowerClosed bool, upper string, upperClosed bool) syntax.DecisionRange {
	value := syntax.DecisionRange{LowerClosed: lowerClosed, UpperClosed: upperClosed}
	if lower != "" {
		parsed, ok := new(big.Rat).SetString(lower)
		if !ok {
			panic("bad lower " + lower)
		}
		value.Lower = parsed
	}
	if upper != "" {
		parsed, ok := new(big.Rat).SetString(upper)
		if !ok {
			panic("bad upper " + upper)
		}
		value.Upper = parsed
	}
	return value
}

// discountTable is the design document's discount decision.
func discountTable() workspace.DecisionTable {
	return workspace.DecisionTable{
		File:      "semantic/sales/discount.tei.md",
		Operator:  core.MustCanonicalID("sales.discount_rate"),
		HitPolicy: syntax.DecisionHitPolicyUnique,
		Inputs: []workspace.DecisionInput{
			{Name: "member_class", Input: semantic.OperatorInputDeclaration{Name: "member_class", Type: semantic.OperatorInputText}},
			{Name: "purchase_amount", Input: semantic.OperatorInputDeclaration{Name: "purchase_amount", Type: semantic.OperatorInputNumber}},
		},
		Rows: []workspace.DecisionTableRow{
			{
				Conditions: []workspace.DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decisionRange("0", true, "10000", false)},
				},
				Answer: "0",
			},
			{
				Conditions: []workspace.DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decisionRange("10000", true, "", false)},
				},
				Answer: "5",
			},
			{
				Conditions: []workspace.DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "premium"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decisionRange("0", true, "", false)},
				},
				Answer: "10",
			},
		},
	}
}

// generatedProgram writes the generated file next to a main that asks the
// generated function for a few records, builds it, and runs it. The expected
// answers are passed in by the caller, so the emitted main prints them next to
// what the function said and the test compares the two.
func generatedProgram(t *testing.T, table workspace.DecisionTable) (dir string, file string) {
	t.Helper()
	generated, err := decisiongen.Generate(table, "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module decided\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "decision_gen.go"), generated, 0o644); err != nil {
		t.Fatal(err)
	}
	// The support file is copied from the package, so the generated program
	// uses the same decimal comparison the package tests.
	support, err := os.ReadFile(filepath.Join("..", "..", "codegen", "decisiongen", "support.go"))
	if err != nil {
		t.Fatalf("read support: %v", err)
	}
	support = []byte(strings.Replace(string(support), "package decisiongen", "package main", 1))
	if err := os.WriteFile(filepath.Join(dir, "support.go"), support, 0o644); err != nil {
		t.Fatal(err)
	}
	mainFile := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainFile, []byte(programText()), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, mainFile
}

// programText is the main the test builds around the generated function. It
// asks the same questions the table answers, so its output can be compared with
// the answers written in this test.
func programText() string {
	return `package main

import "fmt"

func main() {
	type question struct {
		name   string
		record DecisionRecord
	}
	questions := []question{
		{"standard/9999", DecisionRecord{
			MemberClass:    decisionInputText{State: DecisionInputPresent, Value: "standard"},
			PurchaseAmount: decisionInputNumber{State: DecisionInputPresent, Value: "9999"},
		}},
		{"standard/10000", DecisionRecord{
			MemberClass:    decisionInputText{State: DecisionInputPresent, Value: "standard"},
			PurchaseAmount: decisionInputNumber{State: DecisionInputPresent, Value: "10000"},
		}},
		{"premium/0", DecisionRecord{
			MemberClass:    decisionInputText{State: DecisionInputPresent, Value: "premium"},
			PurchaseAmount: decisionInputNumber{State: DecisionInputPresent, Value: "0"},
		}},
		{"gold/5000", DecisionRecord{
			MemberClass:    decisionInputText{State: DecisionInputPresent, Value: "gold"},
			PurchaseAmount: decisionInputNumber{State: DecisionInputPresent, Value: "5000"},
		}},
		{"standard/null", DecisionRecord{
			MemberClass:    decisionInputText{State: DecisionInputPresent, Value: "standard"},
			PurchaseAmount: decisionInputNumber{State: DecisionInputNull},
		}},
		{"standard/unread", DecisionRecord{
			MemberClass:    decisionInputText{State: DecisionInputPresent, Value: "standard"},
			PurchaseAmount: decisionInputNumber{State: DecisionInputUnread},
		}},
	}
	for _, q := range questions {
		answer, err := DecideSalesDiscountRate(q.record)
		if err != nil {
			fmt.Printf("%s error %v\n", q.name, err)
			continue
		}
		fmt.Printf("%s outcome=%d row=%d answer=%s\n", q.name, answer.Outcome, answer.Row, answer.Answer)
	}
}
`
}

// runGenerated builds and runs the program the test wrote.
func runGenerated(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the generated program did not run: %v\n%s", err, out)
	}
	return string(out)
}

// The generated function answers what the table says, on the boundary and on
// both sides of it, and refuses to answer from a value the record does not
// state. The expected lines are written here from the table.
func TestGeneratedDecisionAnswersWhatTheTableSays(t *testing.T) {
	dir, _ := generatedProgram(t, discountTable())
	out := runGenerated(t, dir)
	// DecisionOutcome: matched 0, no-match 1, conflict 2, undecided 3.
	want := []string{
		"standard/9999 outcome=0 row=1 answer=0",
		"standard/10000 outcome=0 row=2 answer=5",
		"premium/0 outcome=0 row=3 answer=10",
		"gold/5000 outcome=1 row=0 answer=",
		"standard/null outcome=3 row=0 answer=",
		"standard/unread outcome=3 row=0 answer=",
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != len(want) {
		t.Fatalf("the program printed %d lines, want %d:\n%s", len(lines), len(want), out)
	}
	for i, line := range want {
		if lines[i] != line {
			t.Fatalf("line %d = %q, want %q", i, lines[i], line)
		}
	}
}

// The generated Go is a projection of the table: changing one cell changes the
// generated branch. The expected generated text below is the shape the
// generator promises, not a copy of the file it just wrote: it names the cell
// that changed.
func TestGeneratedDecisionChangesWhenTheTableChanges(t *testing.T) {
	before, err := decisiongen.Generate(discountTable(), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	changed := discountTable()
	// The first row now stops at 9000 instead of 10000.
	changed.Rows[0].Conditions[1].RangeValue = decisionRange("0", true, "9000", false)
	after, err := decisiongen.Generate(changed, "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if string(before) == string(after) {
		t.Fatalf("the generated file did not change when the table did")
	}
	if !strings.Contains(string(before), `"10000", false`) {
		t.Fatalf("the first generated file does not state the upper bound 10000:\n%s", before)
	}
	if !strings.Contains(string(after), `"9000", false`) {
		t.Fatalf("the changed file does not state the upper bound 9000:\n%s", after)
	}
	if strings.Contains(string(after), `"10000", false`) {
		t.Fatalf("the changed file still states the old upper bound 10000:\n%s", after)
	}
}

// A hit policy the generator does not lower is refused, not generated into a
// function that picks a row the table does not say to pick.
// A policy the generator does not lower is refused rather than generated into a
// function that picks a row the table does not say to pick. `unique` and `first`
// are lowered (§71, §72), so the test states a policy neither reads.
func TestGeneratedDecisionRefusesAHitPolicyItDoesNotLower(t *testing.T) {
	table := discountTable()
	table.HitPolicy = "collect"
	if _, err := decisiongen.Generate(table, "main"); err == nil {
		t.Fatal("a table with the hit policy collect was generated")
	}
}

// `first` is lowered too, and the generated function keeps the first applying
// row instead of reporting a conflict (§72). The table below has two rows that
// both accept 5000, so the expected answer is the earlier row's 1.
func TestGeneratedDecisionLowersFirst(t *testing.T) {
	table := discountTable()
	table.HitPolicy = "first"
	// The two rows the test table states both accept a standard member buying
	// 5000: the first row's amount range covers it, and the second row's
	// `5000 ..` starts at it. Under first the earlier row answers.
	table.Rows = []workspace.DecisionTableRow{
		{
			Conditions: []workspace.DecisionCellValue{
				{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
				{Kind: syntax.DecisionCellNumberRange, RangeValue: decisionRange("0", true, "10000", false)},
			},
			Answer: "1",
		},
		{
			Conditions: []workspace.DecisionCellValue{
				{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
				{Kind: syntax.DecisionCellNumberRange, RangeValue: decisionRange("5000", true, "", false)},
			},
			Answer: "2",
		},
	}
	dir, _ := generatedProgram(t, table)
	out := runGenerated(t, dir)
	// DecisionOutcome: matched 0, no-match 1, conflict 2, undecided 3.
	// 9999 applies to both rows and the earlier one answers 1. 10000 is at or
	// above 5000 so it applies to the second row only, and answers 2: the
	// expectation follows from the two ranges, not from the generator.
	for _, line := range []string{
		"standard/9999 outcome=0 row=1 answer=1",
		"standard/10000 outcome=0 row=2 answer=2",
	} {
		if !strings.Contains(out, line) {
			t.Fatalf("the generated program did not print %q:\n%s", line, out)
		}
	}
	// A second applying row must not turn the answer into a conflict: the
	// generated function keeps the first row.
	if strings.Contains(out, "standard/9999 outcome=2") {
		t.Fatalf("the generated program reported a conflict for a first-policy table:\n%s", out)
	}
}

// The generated file says where it came from, so a reader can find the table
// the code projects.
func TestGeneratedDecisionNamesItsSource(t *testing.T) {
	generated, err := decisiongen.Generate(discountTable(), "main")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	text := string(generated)
	for _, want := range []string{
		"Code generated from a TEI decision table. DO NOT EDIT.",
		"Decision: sales.discount_rate",
		"Source: semantic/sales/discount.tei.md",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the generated file does not contain %q:\n%s", want, text)
		}
	}
	// A business reader sees the answers as the table writes them, so the
	// generated file carries them as quoted strings rather than as indexes.
	for _, answer := range []string{`answer = "0"`, `answer = "5"`, `answer = "10"`} {
		if !strings.Contains(text, answer) {
			t.Fatalf("the generated file does not contain %q", answer)
		}
	}
}
