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
	"tei/internal/codegen/nonnegativeexpectations"
	"tei/internal/semantic"
)

// TestCortexMRunsANonNegativeRule emulates a Cortex-M0+ running the generated
// non-negative rule. The decimal, date, presence, relation-unique and
// no-overlap rules were already run this way; a non-negative rule shares the
// decimal reader but carries its own decision and its own undecided reasons,
// so the same question is asked of it: does the target instruction stream
// give the answers the authored table states?
//
// The expectations come from the shared table. The driver holds only inputs,
// so it cannot agree with itself by computing what it should answer.

const nnRuleID = "sales.order_line.discount_non_negative"

func nonNegativeRules() []cemit.Rule {
	return []cemit.Rule{{
		Validation: semantic.Validation{
			ID: nnRuleID, Symbol: "discount_non_negative",
			Kind: semantic.ValidationOperator, Attribute: "sales.order_line.discount",
			Operator: "sales.non_negative",
		},
		AttributeType: "std.decimal", NonNegative: true,
	}}
}

func TestCortexMRunsANonNegativeRule(t *testing.T) {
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
	out := cemit.Emit(cemit.Input{Prefix: "sales", Rules: nonNegativeRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	authored := nonnegativeexpectations.Cases()
	if len(authored) != 9 {
		t.Fatalf("the shared table has %d cases; the driver's nine slots are written for it", len(authored))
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
	for _, name := range []string{"cortex_m_nonnegative_driver.c", "cortex_m.ld", "run_on_cortex_m.py"} {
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
		"-c", "sales_rules.c", "-o", "sales_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "sales_rules.o"),
		"--driver", filepath.Join(work, "cortex_m_nonnegative_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454936",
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
	// The reasons are the api.h enum's positions: 1 value-null, 2
	// value-not-fetched.
	wantReason := map[string]uint32{
		"value-null": 1, "value-not-fetched": 2,
	}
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
			continue
		}
		if slot.Result != wantResult[tc.WantResult] {
			t.Errorf("%s: result %d, want %d (%s)", tc.Name, slot.Result, wantResult[tc.WantResult], tc.WantResult)
		}
	}
}
