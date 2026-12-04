package cemit_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/dateexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
)

const (
	startsOn = "organization.membership.starts_on"
	endsOn   = "organization.membership.ends_on"
	period   = "organization.membership.period_in_order"
	// strictPeriod is the same comparison without `if present`. The two are
	// different rules, not one rule with a flag: the table contains a record
	// for each, so each is emitted and the harness chooses by the case.
	strictPeriod = "organization.membership.period_in_order_strict"
)

// notAfterRules returns the two rules the shared table needs: one that speaks
// only about records whose end has a value, and one that does not.
func notAfterRules() []cemit.Rule {
	base := semantic.Validation{
		Kind: semantic.ValidationNotAfter, Attribute: startsOn, Compared: endsOn,
	}
	withPresence := base
	withPresence.ID, withPresence.IfPresent = period, true
	withoutPresence := base
	withoutPresence.ID = strictPeriod
	return []cemit.Rule{
		{Validation: withPresence, AttributeType: "std.date", ComparedType: "std.date"},
		{Validation: withoutPresence, AttributeType: "std.date", ComparedType: "std.date"},
	}
}

func TestCemitNotAfterFilesAndRecords(t *testing.T) {
	out := cemit.Emit(cemit.Input{Prefix: "period", Rules: notAfterRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	header, source := string(out.File("period_rules.h")), string(out.File("period_rules.c"))
	// The date part is emitted because a date rule needs it, and the decimal
	// part is not: a bundle of date rules carries no fixed-point code.
	for _, want := range []string{"tei_date", "tei_date_read_fn", "tei_date_check_fn", "tei_check_not_after"} {
		if !strings.Contains(header+source, want) {
			t.Errorf("the emitted bundle has no %q", want)
		}
	}
	for _, unwanted := range []string{"tei_decimal_from_text", "tei_check_within"} {
		if strings.Contains(source, unwanted) {
			t.Errorf("a date-only bundle carries decimal code %q", unwanted)
		}
	}
	if !strings.Contains(header, "tei_status period_rules_organization_membership_period_in_order_check(") {
		t.Fatalf("the check is not declared with its date reader:\n%s", header)
	}
	// The check reads both dates in the evaluator's order.
	reads, err := out.ReadAttributes(core.MustCanonicalID(period))
	if err != nil {
		t.Fatal(err)
	}
	if len(reads) != 2 || reads[0] != startsOn || reads[1] != endsOn {
		t.Fatalf("the emitted check reads %v, want [%s %s]", reads, startsOn, endsOn)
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

// TestCemitNotAfterDiagnostics lists the ways a date rule is refused at
// emission, so a caller learns before compiling that the rule cannot become C.
func TestCemitNotAfterDiagnostics(t *testing.T) {
	wrongType := notAfterRules()[0]
	wrongType.ComparedType = "std.decimal"
	noCompared := notAfterRules()[0]
	noCompared.Validation.Compared = ""
	for _, tc := range []struct {
		name  string
		rules []cemit.Rule
		want  string
	}{
		{"compared type is not a date", []cemit.Rule{wrongType}, "UNSUPPORTED_TYPE"},
		{"the rule names no compared attribute", []cemit.Rule{noCompared}, "INVALID_RULE_SHAPE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := cemit.Emit(cemit.Input{Rules: tc.rules})
			if out.Err() == nil || len(out.Files)+len(out.Trace)+len(out.Bindings) != 0 {
				t.Fatalf("expected a diagnostic and no output, got %+v", out)
			}
			found := false
			for _, diagnostic := range out.Diagnostics {
				found = found || diagnostic.Code == cemit.Writer+"/"+tc.want
			}
			if !found {
				t.Fatalf("wanted %s, got %+v", tc.want, out.Diagnostics)
			}
		})
	}
}

// TestNotAfterCompiledAgreesWithTheSharedTable compiles the emitted C with a
// small harness and runs the same authored cases the evaluator's test reads.
// The expectations are not restated here: the harness only reports what the
// generated code answered, and the shared table says what it should be.
func TestNotAfterCompiledAgreesWithTheSharedTable(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Prefix: "period", Rules: notAfterRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	numbers := map[core.CanonicalID]uint32{}
	for _, attribute := range out.Attributes {
		numbers[attribute.ID] = attribute.Number
	}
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
	harness, err := os.ReadFile(filepath.Join("testdata", "date_harness.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("date_harness.c", harness)
	build := compiler(dir, "-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"period_rules.c", "date_harness.c", "-o", "period_harness")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("date harness build failed: %v\n%s", err, raw)
	}

	var input strings.Builder
	var wants []string
	state := func(text string) string {
		// The shared table writes an absent value as the empty string, which
		// reads well in Go. The harness needs a token that cannot be mistaken
		// for a date, so the empty string becomes "-" here and nowhere else.
		if text == "" {
			return "-"
		}
		return text
	}
	for _, authored := range dateexpectations.Cases() {
		input.WriteString(strings.Join([]string{
			authored.Name, state(authored.Start), state(authored.End), boolText(authored.IfPresent),
		}, "|"))
		input.WriteString("\n")
		// The harness writes "<result>|<reason>|<about>", with an empty about
		// when the rule decided. The want below is built the same way, from the
		// authored answer, so the two can be compared line by line.
		var want string
		if authored.WantUndecided != "" {
			about := numbers[core.MustCanonicalID(authored.WantAbout)]
			want = "undecided|" + authored.WantUndecided + "|" + itoa(about)
		} else {
			want = authored.WantResult + "||"
		}
		wants = append(wants, want)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(dir, "period_harness"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", dir, "-e", "bash", "-lc", "./period_harness")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("run the date harness: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the harness returned %d lines for %d cases:\n%s", len(lines), len(wants), raw)
	}
	for index, authored := range dateexpectations.Cases() {
		t.Logf("%s => %s", authored.Name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the C path answered %q, the shared table says %q", authored.Name, lines[index], wants[index])
		}
	}
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func itoa(value uint32) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
