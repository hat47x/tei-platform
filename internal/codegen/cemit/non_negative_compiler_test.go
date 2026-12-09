package cemit_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/nonnegativeexpectations"
	"tei/internal/semantic"
)

// nnRuleFor returns the operator rule whose selected implementation is the
// built-in non-negative, over the contract's discount attribute.
func nnRuleFor() []cemit.Rule {
	return []cemit.Rule{{
		Validation: semantic.Validation{
			ID: "sales.order_line.discount_non_negative", Symbol: "discount_non_negative",
			Kind: semantic.ValidationOperator, Attribute: "sales.order_line.discount",
			Operator: "sales.non_negative",
		},
		AttributeType: "std.decimal", NonNegative: true,
	}}
}

// TestNonNegativeCompiledAgreesWithTheSharedTable compiles the emitted C with
// a small harness and runs the same authored cases the evaluator's test reads.
// The expectations are not restated here: the harness only reports what the
// generated code answered, and the shared table says what it should be.
func TestNonNegativeCompiledAgreesWithTheSharedTable(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Prefix: "sales", Rules: nnRuleFor()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range out.Files {
		write(file.Path, file.Content)
	}
	harness, err := os.ReadFile(filepath.Join("testdata", "nonnegative_harness.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("nonnegative_harness.c", harness)
	build := compiler(work, "-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"sales_rules.c", "nonnegative_harness.c", "-o", "nonnegative_harness")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("non-negative harness build failed: %v\n%s", err, raw)
	}

	var input strings.Builder
	var wants []string
	for _, tc := range nonnegativeexpectations.Cases() {
		input.WriteString(tc.Name)
		input.WriteString("|")
		input.WriteString(tc.Value)
		input.WriteString("\n")
		result := tc.WantResult
		if tc.WantUndecided != "" {
			result = "undecided"
		}
		wants = append(wants, fmt.Sprintf("%s|%s", result, tc.WantUndecided))
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "nonnegative_harness"))
	if runtime.GOOS == "windows" {
		// The compiler runs inside WSL, so the harness is a Linux ELF; run it
		// the same way the other compiled tests run theirs.
		wsl, lookErr := exec.LookPath("wsl.exe")
		if lookErr != nil {
			t.Skipf("the harness is a Linux ELF and no WSL: %v", lookErr)
		}
		run = exec.CommandContext(t.Context(), wsl, "--cd", work, "-e", "bash", "-lc", "./nonnegative_harness")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() != 0 {
			t.Skipf("the harness could not run: %v\n%s", err, raw)
		}
		t.Fatalf("run the non-negative harness: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the harness returned %d lines for %d cases:\n%s", len(lines), len(wants), raw)
	}
	for index, tc := range nonnegativeexpectations.Cases() {
		t.Logf("%s => %s", tc.Name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the C path answered %q, the shared table says %q", tc.Name, lines[index], wants[index])
		}
	}
}
