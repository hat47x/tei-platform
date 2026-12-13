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

// The shipped example under examples/rental-fleet carries one no-overlap rule:
// two bookings of the same vehicle must not share a day. It is the shipped
// domain the relation rules answer from — before it, every relation-rule test
// used a synthetic bundle.
//
// The four scenes below are the example's README table, and their expectations
// are written here by hand from the rule's meaning:
//
//   - rows of different vehicles may share days, because the rule compares only
//     rows that hold the same vehicle;
//   - rows of one vehicle that share a day do not satisfy the rule;
//   - rows of one vehicle that only touch (one ends the day before the next
//     starts) satisfy it;
//   - a start date that was not read leaves the rule undecided, because reading
//     it could still show an overlap.
//
// The bundle's row storage is the manifest's `limits: overlapMaxRows: 8`, so the
// example also shows a per-target memory limit reaching the generated bundle.

const (
	rentalFleetDir = "../../../examples/rental-fleet"
	rentalCheck    = "tei_rules_rentals_booking_periods_do_not_overlap_per_vehicle_check"
)

// rentalFleetBundle loads the shipped example and lowers it through the same
// path `tei target -target c` uses.
func rentalFleetBundle(t *testing.T) cemit.Output {
	t.Helper()
	loaded, err := workspace.Load(rentalFleetDir)
	if err != nil {
		t.Fatalf("load the shipped example: %v", err)
	}
	input, err := workspaceinput.PrepareC(loaded, "tei", 0)
	if err != nil {
		t.Fatalf("PrepareC: %v", err)
	}
	if len(input.Rules) != 2 {
		t.Fatalf("the example carries %d rules; it declares two (the overlap rule and the unique rule)", len(input.Rules))
	}
	out := cemit.Emit(input)
	if err := out.Err(); err != nil {
		t.Fatalf("emit: %v", err)
	}
	return out
}

// TestTheRentalFleetExampleLowersToItsOverlapCheck checks what the generator
// says about the example's rule: the check is declared with the row reader, the
// attributes and the relation it reads are in the bundle, and the manifest's
// row limit became the bundle's fixed array size.
func TestTheRentalFleetExampleLowersToItsOverlapCheck(t *testing.T) {
	out := rentalFleetBundle(t)
	header := string(out.File("tei_rules.h"))
	source := string(out.File("tei_rules.c"))
	for _, want := range []string{
		"tei_overlap_read_fn",
		"tei_check_no_overlap",
		"TEI_ATTR_RENTALS_BOOKING_STARTS_ON",
		"TEI_ATTR_RENTALS_BOOKING_ENDS_ON",
		"TEI_ATTR_RENTALS_BOOKING_VEHICLE",
	} {
		if !strings.Contains(header+source, want) {
			t.Errorf("the emitted bundle has no %q", want)
		}
	}
	if !strings.Contains(header, rentalCheck) {
		t.Fatalf("the check %q is not declared:\n%s", rentalCheck, header)
	}
	// The manifest declares eight rows; the bundle must hold exactly that, not
	// the standard part's default of 32.
	if !strings.Contains(header, "#define TEI_OVERLAP_MAX_ROWS 8") {
		t.Errorf("the manifest's row limit did not reach the bundle:\n%s", header)
	}
	if !strings.Contains(header, "#define TEI_UNIQUE_MAX_KEYS 8") {
		t.Errorf("the manifest's key limit did not reach the bundle:\n%s", header)
	}
}

// rentalDriver is the Cortex-M build of the example's four scenes. The driver
// holds inputs only; the expectations are in the Go test, so a driver that
// computed its own answer could not agree with itself and pass.
const rentalDriver = `#include "tei_rules.h"

#define SLOT_COUNT 4
#define SLOT_SIZE 32
#define MAGIC 0x54454941u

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

/* One row of a scene. The day is the index the standard part reads. */
typedef struct {
    uint32_t start_state;
    int32_t start_day;
    uint32_t end_state;
    int32_t end_day;
    const char *vehicle;
} row_case;

typedef struct {
    const row_case *rows;
    size_t count;
} scene;

/* Days are stated as day indexes the Go test computed from 2026-04-01. */
#define P 0u
#define N 1u
#define U 2u

static const row_case scene_different_vehicles[2] = {
    {P, 100, P, 110, "v1"},
    {P, 105, P, 120, "v2"},
};
static const row_case scene_same_vehicle_shared[2] = {
    {P, 100, P, 110, "v1"},
    {P, 110, P, 120, "v1"},
};
static const row_case scene_same_vehicle_touching[2] = {
    {P, 100, P, 110, "v1"},
    {P, 111, P, 120, "v1"},
};
static const row_case scene_unread_start[2] = {
    {U, 0, P, 110, "v1"},
    {P, 111, P, 120, "v1"},
};

static const scene scenes[SLOT_COUNT] = {
    {scene_different_vehicles, 2},
    {scene_same_vehicle_shared, 2},
    {scene_same_vehicle_touching, 2},
    {scene_unread_start, 2},
};

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

typedef struct {
    const scene *current;
    size_t offset;
} reader_state;

static tei_overlap_read_state read_periods(void *ctx, uint32_t relation,
                                            uint32_t start, uint32_t end, uint32_t group,
                                            tei_overlap_row *out, bool *coverage)
{
    reader_state *reader = ctx;
    const row_case *row;

    (void)relation;
    (void)start;
    (void)end;
    (void)group;
    if (reader->offset >= reader->current->count) {
        /* The relation was read to its end. */
        *coverage = true;
        return TEI_OVERLAP_DONE_ROWS;
    }
    row = &reader->current->rows[reader->offset];
    ++reader->offset;
    out->start.state = (tei_value_state)row->start_state;
    out->start.day = row->start_day;
    out->end.state = (tei_value_state)row->end_state;
    out->end.day = row->end_day;
    out->group_state = TEI_PRESENT;
    out->group_text = row->vehicle;
    out->group_length = 2u;
    return TEI_OVERLAP_MORE_ROWS;
}

void tei_driver_entry(void)
{
    size_t index;

    for (index = 0; index < SLOT_COUNT; ++index) {
        reader_state reader;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        reader.current = &scenes[index];
        reader.offset = 0u;
        status = ` + rentalCheck + `(
            read_periods, &reader, &result, &reason, &about);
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

// TestTheRentalFleetExampleAnswersOnCortexM runs the example's generated check
// on an emulated Cortex-M0+ over the four scenes.
func TestTheRentalFleetExampleAnswersOnCortexM(t *testing.T) {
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
	out := rentalFleetBundle(t)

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
	write("rental_driver.c", []byte(rentalDriver))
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
		"-c", "tei_rules.c", "-o", "tei_rules.o")
	compile.Dir = work
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), python, filepath.Join(work, "run_on_cortex_m.py"),
		"--toolchain", armBin, "--object", filepath.Join(work, "tei_rules.o"),
		"--driver", filepath.Join(work, "rental_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454941",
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
	// TEI_SATISFIED is 0, TEI_NOT_SATISFIED 1, TEI_UNDECIDED 2; the reason
	// value-not-fetched is 2 and value-null is 1.
	want := []struct {
		name           string
		result, reason uint32
	}{
		{"different vehicles that share days", 0, 0},
		{"the same vehicle sharing a day", 1, 0},
		{"the same vehicle touching", 0, 0},
		{"a start date that was not read", 2, 2},
	}
	if len(got) != len(want) {
		t.Fatalf("the emulator returned %d answers for %d scenes", len(got), len(want))
	}
	for index, scene := range want {
		slot := got[index]
		t.Logf("%s => result=%d reason=%d status=%d", scene.name, slot.Result, slot.Reason, slot.Status)
		if slot.Status != 0 {
			t.Errorf("%s: status %d, want TEI_OK", scene.name, slot.Status)
			continue
		}
		if slot.Result != scene.result {
			t.Errorf("%s: result %d, want %d", scene.name, slot.Result, scene.result)
		}
		if slot.Reason != scene.reason {
			t.Errorf("%s: reason %d, want %d", scene.name, slot.Reason, scene.reason)
		}
	}
}
