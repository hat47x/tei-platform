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
	"tei/internal/codegen/overlapexpectations"
)

// TestNoOverlapCompiledAgreesWithTheSharedTable compiles the emitted C with a
// small harness and runs the same authored cases the evaluator's test reads.
// The expectations are not restated here: the harness only reports what the
// generated code answered, and the shared table says what it should be.
func TestNoOverlapCompiledAgreesWithTheSharedTable(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Prefix: "members", Rules: overlapRules()})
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
	harness, err := os.ReadFile(filepath.Join("testdata", "overlap_harness.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("overlap_harness.c", harness)
	const rowLimit = 8
	build := compiler(work, "-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic",
		fmt.Sprintf("-DTEI_OVERLAP_MAX_ROWS=%d", rowLimit),
		"members_rules.c", "overlap_harness.c", "-o", "overlap_harness")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("overlap harness build failed: %v\n%s", err, raw)
	}

	var input strings.Builder
	var wants, names []string
	for _, tc := range overlapexpectations.Cases() {
		partial := "false"
		if tc.Partial {
			partial = "true"
		}
		openEnded := "false"
		if tc.OpenEnded {
			openEnded = "true"
		}
		grouped := "false"
		if tc.Grouped {
			grouped = "true"
		}
		names = append(names, tc.Name)
		input.WriteString(strings.Join([]string{tc.Name, partial, openEnded, grouped, strings.Join(tc.Rows, ";")}, "|"))
		input.WriteString("\n")
		result := tc.WantResult
		if tc.WantUndecided != "" {
			result = "undecided"
		}
		wants = append(wants, fmt.Sprintf("%s|%s", result, tc.WantUndecided))
	}
	rows := make([]string, rowLimit+1)
	for index := range rows {
		rows[index] = fmt.Sprintf("2026-04-01,2026-04-02,group%d", index)
	}
	for _, check := range []struct {
		name string
		size int
		want string
	}{
		{"exact row capacity", rowLimit, "satisfied|"},
		{"one past row capacity", rowLimit + 1, "|range-invalid"},
	} {
		names = append(names, check.name)
		wants = append(wants, check.want)
		fmt.Fprintf(&input, "%s|false|false|true|%s\n", check.name, strings.Join(rows[:check.size], ";"))
	}

	run := exec.CommandContext(t.Context(), filepath.Join(work, "overlap_harness"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash", "-lc", "./overlap_harness")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("run the overlap harness: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the harness returned %d lines for %d cases:\n%s", len(lines), len(wants), raw)
	}
	for index, name := range names {
		t.Logf("%s => %s", name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the C path answered %q, the shared table says %q", name, lines[index], wants[index])
		}
	}
}

func TestNoOverlapLinksWithoutARuntimeOnCortexM(t *testing.T) {
	bin, ok := armToolchain(t)
	if !ok {
		return
	}
	out := cemit.Emit(cemit.Input{Prefix: "members", Rules: overlapRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	for _, file := range out.Files {
		if err := os.WriteFile(filepath.Join(work, file.Path), file.Content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tool := func(name string) string {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		return filepath.Join(bin, name)
	}
	raw, err := runIn(t, work, tool("arm-none-eabi-gcc"),
		"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-Os", "-mcpu=cortex-m0plus", "-mthumb", "-c", "members_rules.c", "-o", "members_rules.o")
	if err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	raw, err = runIn(t, work, tool("arm-none-eabi-ld"),
		"-e", "tei_check_no_overlap", "-o", "members_rules.elf", "members_rules.o")
	if err != nil {
		t.Fatalf("Cortex-M0+ link without a runtime failed: %v\n%s", err, raw)
	}
}
