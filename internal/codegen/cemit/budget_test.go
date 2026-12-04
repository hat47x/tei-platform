package cemit_test

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
)

// The size and stack probes measure what the generated C costs on a target,
// separately from whether it computes the right answer. They run the same
// compiler discovery as the acceptance test and skip when there is no
// compiler; a target that cannot be compiled is not measured by guessing.
//
// Neither probe claims a real device: sizeof and -fstack-usage are the
// compiler's own report for the architecture it is set to, and a host build
// is not an MCU. They bound the cost the generated code must fit into, which
// is what a constrained target needs before anything is deployed.

//go:embed testdata/budget.c
var budgetProbe []byte

// SizeLimits are the static costs the generated code must stay under to be a
// candidate for a small target. They are written by hand from the shape of the
// generated code: a rule check reads two readings of a few words each, and
// the fixed-point comparison is a handful of 32-bit operations.
const (
	maxDecimalBytes    = 32 // one tei_decimal
	maxReadingBytes    = 64 // one tei_reading
	maxCheckStackBytes = 512
	maxRuleTextBytes   = 8192
)

func TestCemitStaticBudget(t *testing.T) {
	compiler := cCompiler(t)
	scale := cemit.DefaultScale
	out := cemit.Emit(cemit.Input{Scale: scale, Rules: fixture(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, file := range out.Files {
		if err := os.WriteFile(filepath.Join(dir, file.Path), file.Content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "budget.c"), budgetProbe, 0o600); err != nil {
		t.Fatal(err)
	}

	// -Os and -fstack-usage make the compiler report the cost a small target
	// would pay. The probe prints sizes it obtained from sizeof; no target
	// architecture is assumed here, so the numbers describe the host the
	// compiler targets. A cross target is a separate measurement.
	flags := []string{"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror",
		"-pedantic", "-Os", "-fstack-usage"}
	// The rules are compiled to an object of their own, so the stack report
	// names their functions and the link with the probe cannot drop them as
	// unused. -c is what makes the compiler write the report at all.
	compile := compiler(dir, append(flags, "-c", "tei_rules.c", "-o", "tei_rules.o")...)
	t.Logf("compiler %q", compile.Args)
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("rules compile failed: %v\n%s", err, raw)
	}
	build := compiler(dir, append(flags, "tei_rules.o", "budget.c", "-o", "budget")...)
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("budget probe build failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(dir, "budget"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", dir, "-e", "bash", "-lc", "./budget")
	}
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("budget probe run failed: %v", err)
	}
	got := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("unexpected probe line %q", line)
		}
		number, err := strconv.Atoi(value)
		if err != nil {
			t.Fatalf("probe line %q: %v", line, err)
		}
		got[key] = number
		t.Logf("%s = %d", key, number)
	}
	for key, limit := range map[string]int{
		"decimal": maxDecimalBytes, "reading": maxReadingBytes, "ruleText": maxRuleTextBytes,
	} {
		if got[key] <= 0 || got[key] > limit {
			t.Errorf("%s is %d bytes, want 1..%d", key, got[key], limit)
		}
	}
	// A stack report line is "<file>:<line>:<column>:<function>\t<bytes>\t<kind>".
	// The compiler names the report after the source file, so the name is
	// derived rather than assumed.
	stack, err := readStackReport(dir)
	if err != nil {
		t.Fatalf("stack usage report: %v", err)
	}
	checks := 0
	for _, line := range strings.Split(strings.TrimSpace(string(stack)), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		if !strings.Contains(fields[0], "_check") {
			continue
		}
		bytes, err := strconv.Atoi(fields[1])
		if err != nil {
			t.Fatalf("stack line %q: %v", line, err)
		}
		checks++
		if bytes > maxCheckStackBytes {
			t.Errorf("%s uses %d bytes of stack, want at most %d", fields[0], bytes, maxCheckStackBytes)
		}
	}
	if checks == 0 {
		t.Fatal("no check function appeared in the stack usage report")
	}
	t.Logf("scale %d, stack reports %d check functions", scale, checks)

	// The receipt names the bytes that were measured, so the numbers above
	// are not detached from the emitted files.
	for _, file := range out.Files {
		digest := fmt.Sprintf("%x", sha256.Sum256(file.Content))
		t.Logf("sha256 %s %s", file.Path, digest)
	}
}

// readStackReport returns the -fstack-usage report of the compiled rules. The
// report is named after the source file, so the name is derived rather than
// assumed.
func readStackReport(dir string) ([]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".su") || strings.Contains(entry.Name(), "budget") {
			continue
		}
		return os.ReadFile(filepath.Join(dir, entry.Name()))
	}
	return nil, fmt.Errorf("no .su report in %s", dir)
}
