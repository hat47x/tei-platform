package constrainedadapter_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The shipped example examples/rental-fleet carries two relation rules: the
// no-overlap rule (two bookings of one vehicle must not share a day) and the
// relation-unique rule (two bookings of one vehicle must not share a booking
// code). examples_rental_fleet_test.go covers the first; this file covers the
// second — the shipped domain the relation-unique kind answers from.
//
// The scenes and their expectations are the example's README table, written by
// hand from the rule's meaning:
//
//   - rows of one vehicle with different codes satisfy the rule;
//   - rows of one vehicle with one code do not;
//   - a row whose code the message does not carry leaves nothing to compare, so
//     one such row beside another still satisfies;
//   - a row whose code was not read could still collide with another row, so the
//     rule stays undecided;
//   - a relation of which only a part was read leaves the rule undecided;
//   - a relation with more keys than the declared limit is refused, not decided.

const (
	rentalUniqueCheck = "tei_rules_rentals_vehicle_bookings_booking_code_unique_check"
	rentalOverlapRel  = "TEI_ATTR_RENTALS_VEHICLE_BOOKINGS"
	rentalCodeAttr    = "TEI_ATTR_RENTALS_BOOKING_BOOKING_CODE"
)

// TestTheRentalFleetExampleLowersToItsUniqueCheck checks that the generator
// declares the example's relation-unique rule with its key reader, and that the
// manifest's key limit became the bundle's fixed array size.
func TestTheRentalFleetExampleLowersToItsUniqueCheck(t *testing.T) {
	out := rentalFleetBundle(t)
	header := string(out.File("tei_rules.h"))
	source := string(out.File("tei_rules.c"))
	for _, want := range []string{
		"tei_unique_relation_read_fn",
		"tei_check_relation_unique",
		rentalCodeAttr,
	} {
		if !strings.Contains(header+source, want) {
			t.Errorf("the emitted bundle has no %q", want)
		}
	}
	if !strings.Contains(header, rentalUniqueCheck) {
		t.Fatalf("the check %q is not declared:\n%s", rentalUniqueCheck, header)
	}
	if !strings.Contains(header, "#define TEI_UNIQUE_MAX_KEYS 8") {
		t.Errorf("the manifest's key limit did not reach the bundle:\n%s", header)
	}
}

// rentalUniqueDriver is the Cortex-M build of the example's key scenes. The
// driver holds inputs only; the expectations are in the Go test.
const rentalUniqueDriver = `#include "tei_rules.h"

#define SLOT_COUNT 6
#define SLOT_SIZE 32
#define MAGIC 0x54454942u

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

/* One key of a scene. The text is the key's bytes; length is the byte count. */
typedef struct {
    uint32_t state;
    const char *text;
    size_t length;
} key_case;

typedef struct {
    const key_case *keys;
    size_t count;
    bool complete;
} scene;

#define P 0u
#define N 1u
#define U 2u

static const key_case scene_distinct[2] = {{P, "A1", 2u}, {P, "A2", 2u}};
static const key_case scene_repeated[2] = {{P, "A1", 2u}, {P, "A1", 2u}};
static const key_case scene_one_null[2] = {{P, "A1", 2u}, {N, 0, 0u}};
static const key_case scene_unread[2] = {{P, "A1", 2u}, {U, 0, 0u}};
static const key_case scene_partial[2] = {{P, "A1", 2u}, {P, "A2", 2u}};
static const key_case scene_over_limit[9] = {
    {P, "K1", 2u}, {P, "K2", 2u}, {P, "K3", 2u}, {P, "K4", 2u}, {P, "K5", 2u},
    {P, "K6", 2u}, {P, "K7", 2u}, {P, "K8", 2u}, {P, "K9", 2u},
};

static const scene scenes[SLOT_COUNT] = {
    {scene_distinct, 2u, true},
    {scene_repeated, 2u, true},
    {scene_one_null, 2u, true},
    {scene_unread, 2u, true},
    {scene_partial, 2u, false},
    {scene_over_limit, 9u, true},
};

slot_result tei_results[SLOT_COUNT];
volatile uint32_t tei_magic;

typedef struct {
    const scene *current;
    size_t offset;
} reader_state;

static tei_unique_read_state read_keys(void *ctx, uint32_t relation,
                                       uint32_t attribute,
                                       tei_unique_key *out, bool *coverage)
{
    reader_state *reader = ctx;
    const key_case *key;

    (void)relation;
    (void)attribute;
    if (reader->offset >= reader->current->count) {
        *coverage = reader->current->complete;
        return TEI_UNIQUE_DONE_KEYS;
    }
    key = &reader->current->keys[reader->offset];
    ++reader->offset;
    out->state = (tei_value_state)key->state;
    out->text = key->text;
    out->length = key->length;
    return TEI_UNIQUE_MORE_KEYS;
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
        status = ` + rentalUniqueCheck + `(
            read_keys, &reader, ` + rentalOverlapRel + `, ` + rentalCodeAttr + `,
            &result, &reason, &about);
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

// TestTheRentalFleetUniqueRuleAnswersOnCortexM runs the example's generated
// relation-unique check on an emulated Cortex-M0+ over the example's key scenes.
func TestTheRentalFleetUniqueRuleAnswersOnCortexM(t *testing.T) {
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
	write("rental_unique_driver.c", []byte(rentalUniqueDriver))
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
		"--driver", filepath.Join(work, "rental_unique_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"), "--magic", "0x54454942",
		"--work", filepath.Join(work, "emu"), "--slots", "6")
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
	// TEI_SATISFIED is 0, TEI_NOT_SATISFIED 1, TEI_UNDECIDED 2. The reasons:
	// relation-key-not-fetched is 4, relation-partially-read is 5. The status
	// of the over-limit scene is TEI_RANGE_INVALID (8).
	scenes := []struct {
		name           string
		result, reason uint32
		status         uint32
	}{
		{"one vehicle's bookings with different codes", 0, 0, 0},
		{"one vehicle's bookings with one code", 1, 0, 0},
		{"one code the message does not carry", 0, 0, 0},
		{"a code that was not read beside another row", 2, 4, 0},
		{"a relation only a part of which was read", 2, 5, 0},
		{"more keys than the declared limit", 0, 0, 8},
	}
	if len(got) != len(scenes) {
		t.Fatalf("the emulator returned %d answers for %d scenes", len(got), len(scenes))
	}
	for index, scene := range scenes {
		slot := got[index]
		t.Logf("%s => result=%d reason=%d status=%d", scene.name, slot.Result, slot.Reason, slot.Status)
		if slot.Status != scene.status {
			t.Errorf("%s: status %d, want %d", scene.name, slot.Status, scene.status)
			continue
		}
		if scene.status != 0 {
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
