package constrainedadapter_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/constrainedadapter"
	"tei/internal/codegen/withinexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// The adapter is tested by compiling it with generated rules and running the
// same hand-written acceptance table the Go and C paths use. It is not a
// second set of expectations: a host that wired the adapter wrongly would
// disagree with the table, and the table is the one written from the authored
// example.

const (
	valueID  = "sales.order_line.quantity"
	highID   = "sales.order_line.max_quantity"
	positive = "sales.order_line.quantity_positive"
	mapped   = "sales.order_line.quantity_within_limit"
	strict   = "sales.order_line.quantity_within_limit_strict"
)

func fixtureRules(t *testing.T) []cemit.Rule {
	t.Helper()
	loaded, err := workspace.Load(filepath.Join("..", "..", "semantic", "validationgen", "testdata", "within"))
	if err != nil {
		t.Fatal(err)
	}
	types := map[core.CanonicalID]core.CanonicalID{}
	operators := map[core.CanonicalID]semantic.Operator{}
	rules := map[core.CanonicalID]semantic.Validation{}
	for _, ns := range loaded.World.Semantics {
		for _, data := range ns.Data {
			for _, attribute := range data.Attributes {
				types[attribute.ID] = attribute.TypeRef
			}
		}
		for _, operator := range ns.Operators {
			operators[operator.ID] = operator
		}
		for _, rule := range ns.Validations {
			rules[rule.ID] = rule
		}
	}
	selection := loaded.OperatorImplementations[0]
	binding := &cemit.WithinBinding{
		Operator: operators[core.MustCanonicalID(selection.Operator)], Implementation: selection.Implementation,
		HighAttribute: highID, HighAttributeType: types[highID],
	}
	return []cemit.Rule{
		{Validation: semantic.Validation{ID: positive, Attribute: valueID, Kind: semantic.ValidationPositive}, AttributeType: types[valueID]},
		{Validation: rules[mapped], AttributeType: types[valueID], Within: binding},
		{Validation: rules[strict], AttributeType: types[valueID], Within: binding},
	}
}

// cCompiler mirrors the discovery in the cemit tests: gcc directly on
// Linux and macOS, gcc inside WSL on Windows, or a skip.
func cCompiler(t *testing.T) func(dir string, args ...string) *exec.Cmd {
	t.Helper()
	if runtime.GOOS == "windows" {
		wsl, err := exec.LookPath("wsl.exe")
		if err != nil {
			t.Skip("C execution requires wsl.exe and gcc inside WSL")
		}
		probe := exec.CommandContext(t.Context(), wsl, "-e", "bash", "-lc", "command -v gcc")
		if err := probe.Run(); err != nil {
			t.Skipf("C execution requires accessible WSL with gcc (probe: %v)", err)
		}
		return func(dir string, args ...string) *exec.Cmd {
			return exec.CommandContext(t.Context(), wsl, "--cd", dir, "-e", "bash", "-lc", "gcc "+strings.Join(args, " "))
		}
	}
	for _, name := range []string{"gcc", "cc"} {
		if path, err := exec.LookPath(name); err == nil {
			return func(dir string, args ...string) *exec.Cmd {
				cmd := exec.CommandContext(t.Context(), path, args...)
				cmd.Dir = dir
				return cmd
			}
		}
	}
	t.Skip("C execution requires gcc or cc in PATH")
	return nil
}

// attributeNumbers reads the attribute macros out of the emitted header, so the
// harness is given the numbers the generator chose rather than numbers this
// test assumed.
func attributeNumbers(t *testing.T, out cemit.Output) map[core.CanonicalID]uint32 {
	t.Helper()
	numbers := map[core.CanonicalID]uint32{}
	for _, attribute := range out.Attributes {
		numbers[attribute.ID] = attribute.Number
	}
	for _, id := range []core.CanonicalID{valueID, highID} {
		if numbers[id] == 0 {
			t.Fatalf("the generated header has no number for %s", id)
		}
	}
	return numbers
}

func TestAdapterCarriesTheAuthoredCases(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixtureRules(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	numbers := attributeNumbers(t, out)
	dir := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range out.Files {
		write(file.Path, file.Content)
	}
	write("adapter.h", constrainedadapter.Header)
	write("adapter.c", constrainedadapter.Source)
	harness, err := os.ReadFile(filepath.Join("testdata", "adapter_harness.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("adapter_harness.c", harness)

	flags := []string{"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic"}
	build := compiler(dir, append(flags, "tei_rules.c", "adapter.c", "adapter_harness.c", "-o", "harness")...)
	t.Logf("compiler %q", build.Args)
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("adapter build failed: %v\n%s", err, raw)
	}

	// The same hand-written table the Go and C paths use, expressed in the
	// adapter's field syntax. The host chooses the read-attempt numbers; the
	// rule only compares them for equality, so any injective mapping works.
	attempts := map[string]uint32{}
	attemptNumber := func(name string) uint32 {
		if name == "" {
			return 0
		}
		if number, ok := attempts[name]; ok {
			return number
		}
		number := uint32(len(attempts) + 1)
		attempts[name] = number
		return number
	}
	var input strings.Builder
	var wants []string
	for _, tc := range withinexpectations.Cases() {
		result, status := tc.WantResult, "TEI_OK"
		if tc.WantUndecided != "" {
			result = "undecided"
		}
		switch tc.WantError {
		case "":
		case "the range specification is wrong":
			status = "TEI_REVERSED_BOUNDS"
		case "cannot mix read attempts":
			status = "TEI_MIXED_READ_ATTEMPTS"
		default:
			t.Fatalf("no adapter status for expected error %q", tc.WantError)
		}
		highText := tc.HighText
		if highText == "" {
			highText = "-"
		}
		fmt.Fprintf(&input, "%s|%s|%d,present,%s,%d,true;%d,%s,%s,%d,%t\n",
			tc.Name, tc.Rule, numbers[valueID], tc.Value, attemptNumber(tc.ValueAttempt),
			numbers[highID], tc.HighState, highText, attemptNumber(tc.HighAttempt), tc.HighAttempt != "")
		wants = append(wants, fmt.Sprintf("%s|%s|%s|%d,%d", result, tc.WantUndecided, status, numbers[valueID], numbers[highID]))
	}
	run := exec.CommandContext(t.Context(), filepath.Join(dir, "harness"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", dir, "-e", "bash", "-lc", "./harness")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("run adapter harness: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("harness returned %d lines for %d cases:\n%s", len(lines), len(wants), raw)
	}
	for i, want := range wants {
		t.Logf("%s => %s", withinexpectations.Cases()[i].Name, lines[i])
		if lines[i] != want {
			t.Errorf("case %d: got %q, want %q", i, lines[i], want)
		}
	}
}

// TestAdapterKeepsConversionFailuresVisible pins the reason the adapter
// converts every field before calling the check: a rule that stops at its value
// must still report a bound that cannot be represented.
func TestAdapterKeepsConversionFailuresVisible(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixtureRules(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	numbers := attributeNumbers(t, out)
	dir := t.TempDir()
	for _, file := range out.Files {
		if err := os.WriteFile(filepath.Join(dir, file.Path), file.Content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "adapter.h"), constrainedadapter.Header, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "adapter.c"), constrainedadapter.Source, 0o600); err != nil {
		t.Fatal(err)
	}
	harness := `#include "adapter.h"
#include "tei_rules.h"
#include <stdio.h>
#include <string.h>

static tei_adapter_field fields[2];
static tei_adapter_outcome outcome;

int main(void)
{
    tei_adapter_record record = {fields, 2};
    tei_status status;
    fields[0].attribute = VALUE;
    fields[0].text = "0";
    fields[0].length = 1;
    fields[0].absent_state = TEI_PRESENT;
    fields[0].attempt = 1;
    fields[0].attempt_known = true;
    /* The value alone would stop the rule; the bound is still converted. */
    fields[1].attribute = HIGH;
    fields[1].text = "1.0000000000000000000001";
    fields[1].length = 24;
    fields[1].absent_state = TEI_PRESENT;
    fields[1].attempt = 1;
    fields[1].attempt_known = true;
    status = tei_adapter_evaluate(tei_rules_sales_order_line_quantity_within_limit_check, &record, &outcome);
    printf("%d\n", (int)status);
    return status == TEI_DECIMAL_INEXACT ? 0 : 1;
}
`
	// The harness names the macros, so they are rewritten to the numbers the
	// generator chose instead of being assumed here.
	harness = strings.ReplaceAll(harness, "VALUE", strconv.FormatUint(uint64(numbers[valueID]), 10))
	harness = strings.ReplaceAll(harness, "HIGH", strconv.FormatUint(uint64(numbers[highID]), 10))
	if err := os.WriteFile(filepath.Join(dir, "main.c"), []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	flags := []string{"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic"}
	build := compiler(dir, append(flags, "tei_rules.c", "adapter.c", "main.c", "-o", "main")...)
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(dir, "main"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", dir, "-e", "bash", "-lc", "./main")
	}
	if raw, err := run.CombinedOutput(); err != nil {
		t.Fatalf("the adapter hid a conversion failure: %v\n%s", err, raw)
	}
}
