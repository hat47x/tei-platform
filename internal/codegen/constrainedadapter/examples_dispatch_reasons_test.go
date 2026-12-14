package constrainedadapter_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/workspace"
)

// The shipped example under examples/dispatch-reasons carries one rule, a
// required-if rule whose trigger is a date's presence. These tests take the
// example's own declarations through the C generator and run the generated
// check on a target, so the shipped domain — not a synthetic bundle — is what
// answers.
//
// The example's rule and its authored example table live in
// examples/dispatch-reasons/semantic/dispatch/hold-reason-rules.tei.md. The
// expectations below are written by hand from the rule's meaning, and they
// repeat the table's four rows: a held shipment (a held-on day that is there)
// needs a reason; a shipment that was not held says nothing either way.

const dispatchExamplesDir = "../../../examples/dispatch-reasons"

const dispatchCheck = "dispatch_rules_dispatch_shipment_hold_reason_required_check"

// dispatchBundle loads the shipped example and lowers it through the same path
// `tei target -target c` uses.
func dispatchBundle(t *testing.T) cemit.Output {
	t.Helper()
	loaded, err := workspace.Load(dispatchExamplesDir)
	if err != nil {
		t.Fatalf("load the shipped example: %v", err)
	}
	input, err := workspaceinput.PrepareC(loaded, "dispatch", 0)
	if err != nil {
		t.Fatalf("PrepareC: %v", err)
	}
	if len(input.Rules) != 1 {
		t.Fatalf("the example carries %d rules; it declares one", len(input.Rules))
	}
	out := cemit.Emit(input)
	if err := out.Err(); err != nil {
		t.Fatalf("emit: %v", err)
	}
	return out
}

// TestTheShippedExampleLowersToItsPresenceCheck checks what the generator says
// about the example's rule: the check is declared with the presence reader, and
// the two attributes the rule reads are in the bundle.
func TestTheShippedExampleLowersToItsPresenceCheck(t *testing.T) {
	out := dispatchBundle(t)
	header := string(out.File("dispatch_rules.h"))
	source := string(out.File("dispatch_rules.c"))
	for _, want := range []string{
		"tei_presence_read_fn",
		"tei_check_required_if",
		"TEI_ATTR_DISPATCH_SHIPMENT_HELD_ON",
		"TEI_ATTR_DISPATCH_SHIPMENT_HOLD_REASON",
	} {
		if !strings.Contains(header+source, want) {
			t.Errorf("the emitted bundle has no %q", want)
		}
	}
	if !strings.Contains(header, dispatchCheck) {
		t.Fatalf("the check %q is not declared:\n%s", dispatchCheck, header)
	}
}

// dispatchDriver is the Cortex-M build of the example's four rows. The driver
// holds inputs only; the expectations are in the Go test, so a driver that
// computed its own answer could not agree with itself and pass.
const dispatchDriver = `#include "dispatch_rules.h"

#define SLOT_COUNT 4
#define SLOT_SIZE 32
#define MAGIC 0x54454939u

extern uint32_t tei_emulator_stack_top;
extern void tei_driver_entry(void);
__attribute__((section(".vectors"), used))
const uint32_t tei_vectors[2] = {
    (uint32_t)&tei_emulator_stack_top,
    (uint32_t)&tei_driver_entry,
};

typedef struct {
    uint32_t result;
    uint32_t reason;
    uint32_t status;
    uint32_t read_count;
    uint32_t reads[4];
} slot_result;

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

/* Each case states the two presences: the held-on day and the reason. One means
   the message carried a value, zero that it carried none. */
static const uint32_t held_cases[SLOT_COUNT] = {1u, 1u, 0u, 0u};
static const uint32_t reason_cases[SLOT_COUNT] = {1u, 0u, 0u, 1u};

static uint32_t held_state;
static uint32_t reason_state;

static tei_status read_presence(void *ctx, uint32_t attribute, tei_presence_reading *out)
{
    (void)ctx;
    out->attempt = 0u;
    out->attempt_known = true;
    if (attribute == TEI_ATTR_DISPATCH_SHIPMENT_HELD_ON) {
        out->state = held_state ? TEI_PRESENT : TEI_NULL;
        return TEI_OK;
    }
    if (attribute == TEI_ATTR_DISPATCH_SHIPMENT_HOLD_REASON) {
        out->state = reason_state ? TEI_PRESENT : TEI_NULL;
        return TEI_OK;
    }
    return TEI_READER_ERROR;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        held_state = held_cases[index];
        reason_state = reason_cases[index];
        status = ` + dispatchCheck + `(
            read_presence, 0, &result, &reason, &about);
        tei_results[index].result = (uint32_t)result;
        tei_results[index].reason = (uint32_t)reason;
        tei_results[index].status = (uint32_t)status;
        tei_results[index].read_count = 0u;
        tei_results[index].reads[0] = about;
        tei_results[index].reads[1] = 0u;
        tei_results[index].reads[2] = 0u;
        tei_results[index].reads[3] = 0u;
    }
    tei_magic = MAGIC;
    for (;;) {
    }
}
`

// TestTheShippedExampleAnswersOnCortexM runs the example's generated check on
// an emulated Cortex-M0+. The four rows are the example's own table.
func TestTheShippedExampleAnswersOnCortexM(t *testing.T) {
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
	out := dispatchBundle(t)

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
	write("dispatch_driver.c", []byte(dispatchDriver))
	for _, name := range []string{"cortex_m.ld", "run_on_cortex_m.py"} {
		write(name, mustRead(t, filepath.Join("testdata", name)))
	}
	gcc := filepath.Join(armBin, "arm-none-eabi-gcc")
	if runtime.GOOS == "windows" {
		gcc += ".exe"
	}
	compile := exec.CommandContext(t.Context(), gcc,
		"-std=c99", "-Os", "-mcpu=cortex-m0plus", "-mthumb", "-ffreestanding",
		"-Wall", "-Wextra", "-Werror", "-ffunction-sections", "-fdata-sections",
		"-c", "dispatch_rules.c", "-o", "dispatch_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "dispatch_rules.o"),
		"--driver", filepath.Join(work, "dispatch_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454939",
		"--work", filepath.Join(work, "emu"), "--slots", "4")
	raw, err := run.CombinedOutput()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 77 {
			t.Skipf("the emulated run needs unicorn: %s", raw)
		}
		t.Fatalf("emulated run failed: %v\n%s", err, raw)
	}
	type answer struct {
		Result    uint32 `json:"result"`
		Reason    uint32 `json:"reason"`
		Status    uint32 `json:"status"`
		ReadCount uint32 `json:"readCount"`
		Reads     []uint32
	}
	var got []answer
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode emulator output: %v\n%s", err, raw)
	}
	// The example's four rows, in its own order. A satisfied answer is 0 and a
	// not-satisfied one is 1; no row is undecided.
	want := []struct {
		name           string
		result, reason uint32
	}{
		{"held, with a reason", 0, 0},
		{"held, without a reason", 1, 0},
		{"not held, without a reason", 0, 0},
		{"not held, with a reason", 0, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("the emulator returned %d answers for %d rows", len(got), len(want))
	}
	for index, row := range want {
		slot := got[index]
		t.Logf("%s => result=%d reason=%d status=%d", row.name, slot.Result, slot.Reason, slot.Status)
		if slot.Status != 0 {
			t.Errorf("%s: status %d, want TEI_OK", row.name, slot.Status)
			continue
		}
		if slot.Result != row.result {
			t.Errorf("%s: result %d, want %d", row.name, slot.Result, row.result)
		}
		if slot.Reason != row.reason {
			t.Errorf("%s: reason %d, want %d", row.name, slot.Reason, row.reason)
		}
	}
}
