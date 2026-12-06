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
	"tei/internal/codegen/presenceexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
)

const (
	presenceRequired = "sales.order_line.discount_reason"
	presenceTrigger  = "sales.order_line.discount"
	presenceRule     = "sales.order_line.discount_reason_required"
)

// presenceRules returns the rule and its resolved types. A presence rule
// resolves no type: it asks whether a value is there.
func presenceRules() []cemit.Rule {
	return []cemit.Rule{{
		Validation: semantic.Validation{
			ID: presenceRule, Kind: semantic.ValidationRequiredIf,
			Attribute: presenceRequired, Compared: presenceTrigger,
		},
	}}
}

// TestCemitRequiredIfFilesAndRecords checks what the emitted bundle says
// about a presence rule: its own reader, its own standard part, and the two
// attributes it reads.
func TestCemitRequiredIfFilesAndRecords(t *testing.T) {
	out := cemit.Emit(cemit.Input{Prefix: "staff", Rules: presenceRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	header, source := string(out.File("staff_rules.h")), string(out.File("staff_rules.c"))
	for _, want := range []string{"tei_presence_reading", "tei_presence_read_fn", "tei_presence_check_fn", "tei_check_required_if"} {
		if !strings.Contains(header+source, want) {
			t.Errorf("the emitted bundle has no %q", want)
		}
	}
	// A presence rule carries no number code: it never converts a value.
	for _, unwanted := range []string{"tei_decimal_from_text", "tei_date_from_text"} {
		if strings.Contains(source, unwanted) {
			t.Errorf("a presence-only bundle carries value code %q", unwanted)
		}
	}
	if !strings.Contains(header, "tei_status staff_rules_sales_order_line_discount_reason_required_check(") {
		t.Fatalf("the check is not declared with its presence reader:\n%s", header)
	}
	reads, err := out.ReadAttributes(core.MustCanonicalID(presenceRule))
	if err != nil {
		t.Fatal(err)
	}
	if len(reads) != 2 || reads[0] != presenceRequired || reads[1] != presenceTrigger {
		t.Fatalf("the emitted check reads %v, want [%s %s]", reads, presenceRequired, presenceTrigger)
	}
	if err := out.Manifest().Validate(); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	for _, trace := range out.Trace {
		if err := trace.Validate(); err != nil {
			t.Fatalf("trace: %v", err)
		}
	}
}

// TestRequiredIfCompiledAgreesWithTheSharedTable compiles the emitted C with
// a small harness and runs the same authored cases the evaluator's test reads.
// The expectations are not restated here: the harness only reports what the
// generated code answered, and the shared table says what it should be.
func TestRequiredIfCompiledAgreesWithTheSharedTable(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Prefix: "staff", Rules: presenceRules()})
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
	harness, err := os.ReadFile(filepath.Join("testdata", "presence_harness.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("presence_harness.c", harness)
	build := compiler(work, "-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"staff_rules.c", "presence_harness.c", "-o", "presence_harness")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("presence harness build failed: %v\n%s", err, raw)
	}

	var input strings.Builder
	var wants []string
	for _, tc := range presenceexpectations.Cases() {
		input.WriteString(strings.Join([]string{tc.Name, tc.Trigger, tc.Required}, "|"))
		input.WriteString("\n")
		result := tc.WantResult
		if tc.WantUndecided != "" {
			result = "undecided"
		}
		wants = append(wants, fmt.Sprintf("%s|TEI_OK", result))
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "presence_harness"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash", "-lc", "./presence_harness")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("run the presence harness: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the harness returned %d lines for %d cases:\n%s", len(lines), len(wants), raw)
	}
	for index, tc := range presenceexpectations.Cases() {
		t.Logf("%s => %s", tc.Name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the C path answered %q, the shared table says %q", tc.Name, lines[index], wants[index])
		}
	}
}
