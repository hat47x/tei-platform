package constrainedadapter_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/constrainedadapter"
)

// The shipped example examples/rental-fleet carries one no-overlap rule over a
// relation: two bookings of the same vehicle must not share a day.
// examples_rental_fleet_test.go takes that rule through the generator and the
// Cortex-M0+ emulator; this file takes the same shipped rule to the other three
// delivery paths — the Arduino AVR core, the ESP32 core, and a ROS 2 node — so
// the shipped relation domain, not a synthetic bundle, is what each target
// answers.
//
// The four scenes are the example's README table, and their answers are the
// same ones the emulator proved: rows of different vehicles may share days,
// rows of one vehicle that share a day do not satisfy, rows of one vehicle that
// only touch satisfy, and a start date that was not read leaves the rule
// undecided.

const (
	rentalExampleDir  = "../../../examples/rental-fleet"
	rentalPresenceChk = "tei_rules_rentals_booking_periods_do_not_overlap_per_vehicle_check"
)

// rentalExampleOutput loads the shipped example and lowers it through the same
// path `tei target -target c` uses.
func rentalExampleOutput(t *testing.T) cemit.Output {
	t.Helper()
	return rentalFleetBundle(t)
}

// rentalSketch writes the example's generated bundle into a sketch directory
// with the given sketch source. The adapter is not part of the build: the
// example's bundle carries no decimal code, and adapter.c converts decimals,
// so a relation-only bundle links the rules without it. The sketch reaches the
// types through the generated header alone.
func rentalSketch(t *testing.T, work, name string, out cemit.Output, ino string) string {
	t.Helper()
	sketchDir := filepath.Join(work, name)
	if err := os.MkdirAll(sketchDir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(target string, content []byte) {
		t.Helper()
		if err := os.WriteFile(target, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range out.Files {
		write(filepath.Join(sketchDir, file.Path), file.Content)
	}
	write(filepath.Join(sketchDir, name+".ino"), []byte(ino))
	return sketchDir
}

// rentalSketchSource is the sketch both toolchains compile: it reads two
// bookings from a fixed table and calls the example's generated check once per
// scene. A sketch cannot print, so the check's answer is kept in a variable the
// compiler must keep — the point of this build is that the rule links on a
// target whose C library is not the host's.
const rentalSketchSource = `#include "tei_rules.h"

typedef struct {
    int32_t start_day;
    int32_t end_day;
    const char *vehicle;
} sketch_row;

typedef struct {
    const sketch_row *rows;
    size_t count;
} sketch_scene;

static const sketch_row scene_rows[4][2] = {
    {{100, 110, "v1"}, {105, 120, "v2"}},
    {{100, 110, "v1"}, {110, 120, "v1"}},
    {{100, 110, "v1"}, {111, 120, "v1"}},
    {{100, 110, "v1"}, {111, 120, "v1"}},
};

typedef struct {
    const sketch_row *rows;
    size_t count;
    size_t offset;
} sketch_reader;

static tei_overlap_read_state read_periods(void *ctx, uint32_t relation,
                                            uint32_t start, uint32_t end, uint32_t group,
                                            tei_overlap_row *out, bool *coverage)
{
    /* The sketch is compiled as C++, where void* does not convert implicitly;\n       the explicit cast is what a sketch for this core needs. */
    sketch_reader *reader = (sketch_reader *)ctx;
    const sketch_row *row;

    (void)relation;
    (void)start;
    (void)end;
    (void)group;
    if (reader->offset >= reader->count) {
        *coverage = true;
        return TEI_OVERLAP_DONE_ROWS;
    }
    row = &reader->rows[reader->offset];
    ++reader->offset;
    out->start.state = TEI_PRESENT;
    out->start.day = row->start_day;
    out->end.state = TEI_PRESENT;
    out->end.day = row->end_day;
    out->group_state = TEI_PRESENT;
    out->group_text = row->vehicle;
    out->group_length = 2u;
    return TEI_OVERLAP_MORE_ROWS;
}

static tei_status last_status;
static tei_result last_result;

void setup(void)
{
}

void loop(void)
{
    size_t scene;

    for (scene = 0; scene < 4u; ++scene) {
        sketch_reader reader;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;

        reader.rows = scene_rows[scene];
        reader.count = 2u;
        reader.offset = 0u;
        last_status = ` + rentalPresenceChk + `(
            read_periods, &reader, &result, &reason, &about);
        last_result = result;
    }
}
`

// TestTheRentalFleetExampleBuildsWithTheAvrCore compiles the example's bundle
// with the real Arduino AVR core.
//
// What it proves: the shipped relation rule compiles and links under the AVR
// toolchain and the build reaches a program image.
// What it does not prove: that the sketch runs on a board; nothing is flashed.
func TestTheRentalFleetExampleBuildsWithTheAvrCore(t *testing.T) {
	cli := arduinoCLI(t)
	out := rentalExampleOutput(t)
	work := t.TempDir()
	sketchDir := rentalSketch(t, work, "rental_avr_sketch", out, rentalSketchSource)
	build := exec.CommandContext(t.Context(), cli, "compile",
		"--fqbn", "arduino:avr:uno",
		"--warnings", "all",
		"--build-path", filepath.Join(work, "build"),
		"--output-dir", filepath.Join(work, "bin"),
		sketchDir)
	build.Env = append(os.Environ(), "ARDUINO_DIRECTORIES_USER="+os.Getenv("TEMP")+string(os.PathSeparator)+"arduino-data")
	raw, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the example's sketch did not build with the AVR core: %v\n%s", err, raw)
	}
	t.Logf("arduino-cli compile output:\n%s", raw)
	program := filepath.Join(work, "bin", "rental_avr_sketch.ino.hex")
	info, err := os.Stat(program)
	if err != nil {
		t.Fatalf("the AVR build produced no program image: %v", err)
	}
	t.Logf("program image: %s (%d bytes)", program, info.Size())
}

// TestTheRentalFleetExampleBuildsWithTheEsp32Core compiles the example's bundle
// with the real ESP32 core (esp32:esp32, the Xtensa toolchain).
//
// What it proves: the shipped relation rule compiles and links under the ESP32
// toolchain and the build reaches a program image.
// What it does not prove: that the sketch runs on a board.
func TestTheRentalFleetExampleBuildsWithTheEsp32Core(t *testing.T) {
	cli := arduinoCLI(t)
	out := rentalExampleOutput(t)
	work := t.TempDir()
	sketchDir := rentalSketch(t, work, "rental_esp32_sketch", out, rentalSketchSource)
	build := exec.CommandContext(t.Context(), cli, "compile",
		"--fqbn", "esp32:esp32:esp32",
		"--warnings", "all",
		"--build-path", filepath.Join(work, "build"),
		"--output-dir", filepath.Join(work, "bin"),
		sketchDir)
	build.Env = append(os.Environ(), "ARDUINO_DIRECTORIES_USER="+os.Getenv("TEMP")+string(os.PathSeparator)+"arduino-data")
	raw, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the example's sketch did not build with the ESP32 core: %v\n%s", err, raw)
	}
	t.Logf("arduino-cli compile output:\n%s", raw)
	program := filepath.Join(work, "bin", "rental_esp32_sketch.ino.bin")
	info, err := os.Stat(program)
	if err != nil {
		t.Fatalf("the ESP32 build produced no program image: %v", err)
	}
	t.Logf("program image: %s (%d bytes)", program, info.Size())
}

// rentalPresenceNode is the ROS 2 node for the example's rule. The relation
// rule's check takes a row-at-a-time reader, so the node carries the relation
// wrapper between the rows it accumulated and the check.
const rentalPresenceNode = `#include "tei_rules.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "adapter.h"
#include "ros2_overlap_adapter.h"

#include <rclc/rclc.h>

static tei_ros2_overlap relation_rows;
static char vehicle_buffers[TEI_ROS2_OVERLAP_MAX_ROWS][8];
static size_t buffer_index;

static const char *result_name(tei_result result)
{
    switch (result) {
    case TEI_SATISFIED: return "satisfied";
    case TEI_NOT_SATISFIED: return "not-satisfied";
    case TEI_UNDECIDED: return "undecided";
    }
    return "";
}

static const char *reason_name(tei_reason reason)
{
    switch (reason) {
    case TEI_REASON_VALUE_NULL: return "value-null";
    case TEI_REASON_VALUE_NOT_FETCHED: return "value-not-fetched";
    case TEI_REASON_RELATION_KEY_NOT_FETCHED: return "relation-key-not-fetched";
    case TEI_REASON_RELATION_PARTIALLY_READ: return "relation-partially-read";
    case TEI_REASON_RELATION_KEY_NULL: return "relation-key-null";
    case TEI_REASON_NONE: return "none";
    default: return "other";
    }
}

static tei_value_state state_of(const char *text, int *has_text)
{
    *has_text = 0;
    if (text[0] == '-' && text[1] == '\0') {
        return TEI_NULL;
    }
    if (text[0] == '?' && text[1] == '\0') {
        return TEI_NOT_FETCHED;
    }
    *has_text = 1;
    return TEI_PRESENT;
}

int main(void)
{
    char line[512];

    tei_stub_reset();
    tei_ros2_overlap_reset(&relation_rows);

    while (fgets(line, sizeof line, stdin) != NULL) {
        char *fields[4];
        char *cursor = line;
        size_t index;
        tei_ros2_overlap_row row;
        tei_status added;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;
        int has_text;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 4; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 4;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        memset(&row, 0, sizeof row);
        if (buffer_index >= TEI_ROS2_OVERLAP_MAX_ROWS) {
            buffer_index = 0u;
        }
        row.start_state = state_of(fields[0], &has_text);
        row.start_day = has_text ? atoi(fields[0]) : 0;
        row.end_state = state_of(fields[1], &has_text);
        row.end_day = has_text ? atoi(fields[1]) : 0;
        row.group_state = state_of(fields[2], &has_text);
        row.group_text = NULL;
        if (has_text) {
            size_t length = 0u;
            while (fields[2][length] != '\0' && length + 1u < 8u) {
                vehicle_buffers[buffer_index][length] = fields[2][length];
                ++length;
            }
            vehicle_buffers[buffer_index][length] = '\0';
            row.group_text = vehicle_buffers[buffer_index];
        }
        ++buffer_index;

        added = tei_ros2_overlap_add(&relation_rows, &row);
        if (added != TEI_OK) {
            printf("error|%u\n", (unsigned)added);
            tei_ros2_overlap_reset(&relation_rows);
            buffer_index = 0u;
            continue;
        }
        if (strcmp(fields[3], "1") == 0 || strcmp(fields[3], "2") == 0) {
            tei_ros2_overlap_mark(&relation_rows, fields[3][0] == '1');
            status = ` + rentalPresenceChk + `(
                tei_ros2_overlap_read, &relation_rows, &result, &reason, &about);
            if (status != TEI_OK) {
                printf("error|%u\n", (unsigned)status);
            } else {
                printf("%s|%s\n", result_name(result), reason_name(reason));
            }
            tei_ros2_overlap_reset(&relation_rows);
            buffer_index = 0u;
        }
    }
    return 0;
}
`

// TestROS2NodeJudgesTheRentalFleetRule runs the example's rule through the ROS 2
// delivery: the node accumulates one booking per message and the relation
// wrapper walks them. This is the shipped relation domain on the ROS 2 path,
// which until now was tested only with a synthetic bundle.
func TestROS2NodeJudgesTheRentalFleetRule(t *testing.T) {
	compiler := cCompiler(t)
	out := rentalExampleOutput(t)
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
	write("adapter.h", constrainedadapter.Header)
	write("ros2_overlap_adapter.h", constrainedadapter.Ros2OverlapAdapterHeader)
	write("ros2_overlap_adapter.c", constrainedadapter.Ros2OverlapAdapterSource)
	ros2 := filepath.Join("internal", "ros2")
	write("rclc_stub.c", mustRead(t, filepath.Join(ros2, "stub", "rclc_stub.c")))
	stubDir := filepath.Join(work, "stub")
	if err := os.MkdirAll(filepath.Join(stubDir, "rclc"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rclc.h", "executor.h", "subscription.h", "node.h", "types.h"} {
		if err := os.WriteFile(filepath.Join(stubDir, "rclc", name),
			mustRead(t, filepath.Join(ros2, "stub", "rclc", name)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("rental_node.c", []byte(rentalPresenceNode))

	// adapter.c is not linked: the bundle carries no decimal code.
	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "ros2_overlap_adapter.c", "rclc_stub.c", "rental_node.c",
		"-o", "rental_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// The example's four scenes. The day numbers are the index the standard
	// part reads; the vehicle is the group value.
	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{"different vehicles that share days", []string{
			"100|110|v1|0",
			"105|120|v2|1",
		}, "satisfied|none"},
		{"the same vehicle sharing a day", []string{
			"100|110|v1|0",
			"110|120|v1|1",
		}, "not-satisfied|none"},
		{"the same vehicle touching", []string{
			"100|110|v1|0",
			"111|120|v1|1",
		}, "satisfied|none"},
		{"a start date that was not read", []string{
			"?|110|v1|0",
			"111|120|v1|1",
		}, "undecided|value-not-fetched"},
	}
	var input strings.Builder
	var names, wants []string
	for _, c := range cases {
		for _, line := range c.lines {
			input.WriteString(line)
			input.WriteString("\n")
		}
		names = append(names, c.name)
		wants = append(wants, c.want)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "rental_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash",
			"-lc", "./rental_node")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("the ROS 2 node did not run: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the node answered %d lines for %d scenes:\n%s", len(lines), len(wants), raw)
	}
	for index, name := range names {
		t.Logf("%s => %s", name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the node answered %q, the example's table says %q", name, lines[index], wants[index])
		}
	}
}
