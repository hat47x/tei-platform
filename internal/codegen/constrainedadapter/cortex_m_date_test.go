package constrainedadapter_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/dateexpectations"
	"tei/internal/core"
	"tei/internal/semantic"
)

// TestCortexMRunsADateRule emulates a Cortex-M0+ running the generated not-after
// rule. The decimal rule was already run this way; a date rule reaches a
// different standard part (tei_date, the calendar parser, the not-after body),
// so the same question is asked of it: does the target instruction stream give
// the answers the authored table states?
//
// The expectations come from the shared table. The driver holds only inputs, so
// it cannot agree with itself by computing what it should answer.

const (
	dateStartsOn = "organization.membership.starts_on"
	dateEndsOn   = "organization.membership.ends_on"
	datePeriod   = "organization.membership.period_in_order"
	dateStrict   = "organization.membership.period_in_order_strict"
)

func dateRules() []cemit.Rule {
	base := semantic.Validation{
		Kind: semantic.ValidationNotAfter, Attribute: dateStartsOn, Compared: dateEndsOn,
	}
	withPresence := base
	withPresence.ID, withPresence.IfPresent = datePeriod, true
	withoutPresence := base
	withoutPresence.ID = dateStrict
	return []cemit.Rule{
		{Validation: withPresence, AttributeType: "std.date", ComparedType: "std.date"},
		{Validation: withoutPresence, AttributeType: "std.date", ComparedType: "std.date"},
	}
}

func TestCortexMRunsADateRule(t *testing.T) {
	armBin, ok := armToolchain(t)
	if !ok {
		return
	}
	python, err := exec.LookPath("python")
	if err != nil {
		if python, err = exec.LookPath("python3"); err != nil {
			t.Skip("no python interpreter for the emulated run")
		}
	}
	out := cemit.Emit(cemit.Input{Prefix: "period", Rules: dateRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	numbers := map[core.CanonicalID]uint32{}
	for _, attribute := range out.Attributes {
		numbers[attribute.ID] = attribute.Number
	}
	authored := dateexpectations.Cases()
	if len(authored) != 13 {
		t.Fatalf("the shared table has %d cases; the driver's thirteen slots are written for it", len(authored))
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
	for _, name := range []string{"cortex_m_date_driver.c", "cortex_m.ld", "run_on_cortex_m.py"} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, raw)
	}
	gcc := filepath.Join(armBin, "arm-none-eabi-gcc")
	if runtime.GOOS == "windows" {
		gcc += ".exe"
	}
	compile := exec.CommandContext(t.Context(), gcc,
		"-std=c99", "-Os", "-mcpu=cortex-m0plus", "-mthumb", "-ffreestanding",
		"-Wall", "-Wextra", "-Werror", "-ffunction-sections", "-fdata-sections",
		"-c", "period_rules.c", "-o", "period_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "period_rules.o"),
		"--driver", filepath.Join(work, "cortex_m_date_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454932",
		"--work", filepath.Join(work, "emu"), "--slots", fmt.Sprint(len(authored)))
	raw, err := run.CombinedOutput()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 77 {
			t.Skipf("the emulated run needs unicorn: %s", raw)
		}
		t.Fatalf("emulated run failed: %v\n%s", err, raw)
	}
	type answer struct {
		Result    uint32   `json:"result"`
		Reason    uint32   `json:"reason"`
		Status    uint32   `json:"status"`
		ReadCount uint32   `json:"readCount"`
		Reads     []uint32 `json:"reads"`
	}
	var got []answer
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode emulator output: %v\n%s", err, raw)
	}
	if len(got) != len(authored) {
		t.Fatalf("the emulator returned %d answers for %d cases", len(got), len(authored))
	}
	wantResult := map[string]uint32{"satisfied": 0, "not-satisfied": 1}
	wantReason := map[string]uint32{"value-null": 1, "value-not-fetched": 2}
	for index, tc := range authored {
		slot := got[index]
		t.Logf("%s => result=%d reason=%d status=%d reads=%v", tc.Name, slot.Result, slot.Reason, slot.Status, slot.Reads)
		if slot.Status != 0 {
			t.Errorf("%s: status %d, want TEI_OK", tc.Name, slot.Status)
			continue
		}
		if tc.WantUndecided != "" {
			if slot.Result != 2 {
				t.Errorf("%s: result %d, want undecided", tc.Name, slot.Result)
				continue
			}
			if slot.Reason != wantReason[tc.WantUndecided] {
				t.Errorf("%s: reason %d, want %d (%s)", tc.Name, slot.Reason, wantReason[tc.WantUndecided], tc.WantUndecided)
			}
			// The attribute the reason is about is written as the first read.
			wantAbout := numbers[core.MustCanonicalID(tc.WantAbout)]
			if slot.ReadCount != 1 || len(slot.Reads) == 0 || slot.Reads[0] != wantAbout {
				t.Errorf("%s: about attribute %v, want %d", tc.Name, slot.Reads, wantAbout)
			}
			continue
		}
		if slot.Result != wantResult[tc.WantResult] {
			t.Errorf("%s: result %d, want %d (%s)", tc.Name, slot.Result, wantResult[tc.WantResult], tc.WantResult)
		}
	}
}
