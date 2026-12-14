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
	"tei/internal/codegen/workspaceinput"
	"tei/internal/workspace"
)

// The shipped example examples/dispatch-reasons carries one required-if rule
// whose trigger is a date's presence. examples_dispatch_reasons_test.go takes
// that rule through the generator and the Cortex-M0+ emulator; this file takes
// the same shipped rule to the other three delivery paths — the Arduino AVR
// core, the ESP32 core, and a ROS 2 node — so the shipped domain, not a
// synthetic bundle, is what each target answers.
//
// The four rows below are the example's own example table, in its order: a
// held shipment (a held-on day that is there) needs a reason; a shipment that
// was not held says nothing either way.

const (
	dispatchExampleDir  = "../../../examples/dispatch-reasons"
	dispatchPresenceChk = "tei_rules_dispatch_shipment_hold_reason_required_check"
)

// dispatchExampleOutput loads the shipped example and lowers it through the
// same path `tei target -target c` uses.
func dispatchExampleOutput(t *testing.T) cemit.Output {
	t.Helper()
	loaded, err := workspace.Load(dispatchExampleDir)
	if err != nil {
		t.Fatalf("load the shipped example: %v", err)
	}
	input, err := workspaceinput.PrepareC(loaded, "tei", 0)
	if err != nil {
		t.Fatalf("PrepareC: %v", err)
	}
	out := cemit.Emit(input)
	if err := out.Err(); err != nil {
		t.Fatalf("emit: %v", err)
	}
	return out
}

// dispatchSketch writes the example's generated bundle and the adapter into a
// sketch directory with the given sketch source, and returns the directory.
func dispatchSketch(t *testing.T, work, name string, out cemit.Output, ino string) string {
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
	write(filepath.Join(sketchDir, "adapter.h"), constrainedadapter.Header)
	write(filepath.Join(sketchDir, "adapter.c"), constrainedadapter.Source)
	write(filepath.Join(sketchDir, name+".ino"), []byte(ino))
	return sketchDir
}

// dispatchSketchSource is the sketch both toolchains compile: it calls the
// example's generated check with a presence reader of its own, which is what a
// dispatch sketch does between readings.
const dispatchSketchSource = `#include "tei_rules.h"

static tei_status sketch_read_presence(void *ctx, uint32_t attribute,
                                       tei_presence_reading *out)
{
    (void)ctx;
    (void)attribute;
    out->attempt = 0u;
    out->attempt_known = true;
    out->state = TEI_PRESENT;
    return TEI_OK;
}

static tei_status last_status;

void setup(void)
{
}

void loop(void)
{
    tei_result result = TEI_UNDECIDED;
    tei_reason reason = TEI_REASON_NONE;
    uint32_t about = 0;
    last_status = ` + dispatchPresenceChk + `(
        sketch_read_presence, 0, &result, &reason, &about);
}
`

// TestTheShippedExampleBuildsWithTheAvrCore compiles the example's bundle with
// the real Arduino AVR core, the board family the stock-ledger and shop-catalog
// bundles already build for (#7874, #8210).
//
// What it proves: the shipped example's rule compiles and links under the AVR
// toolchain and the build reaches a program image.
// What it does not prove: that the sketch runs on a board; nothing is flashed.
func TestTheShippedExampleBuildsWithTheAvrCore(t *testing.T) {
	cli := arduinoCLI(t)
	out := dispatchExampleOutput(t)
	work := t.TempDir()
	sketchDir := dispatchSketch(t, work, "dispatch_avr_sketch", out, dispatchSketchSource)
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
	program := filepath.Join(work, "bin", "dispatch_avr_sketch.ino.hex")
	info, err := os.Stat(program)
	if err != nil {
		t.Fatalf("the AVR build produced no program image: %v", err)
	}
	t.Logf("program image: %s (%d bytes)", program, info.Size())
}

// TestTheShippedExampleBuildsWithTheEsp32Core compiles the example's bundle
// with the real ESP32 core (esp32:esp32), the Xtensa toolchain the shipped
// examples already build for (#8358).
//
// What it proves: the shipped example's rule compiles and links under the
// ESP32 toolchain and the build reaches a program image.
// What it does not prove: that the sketch runs on a board.
func TestTheShippedExampleBuildsWithTheEsp32Core(t *testing.T) {
	cli := arduinoCLI(t)
	out := dispatchExampleOutput(t)
	work := t.TempDir()
	sketchDir := dispatchSketch(t, work, "dispatch_esp32_sketch", out, dispatchSketchSource)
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
	program := filepath.Join(work, "bin", "dispatch_esp32_sketch.ino.bin")
	info, err := os.Stat(program)
	if err != nil {
		t.Fatalf("the ESP32 build produced no program image: %v", err)
	}
	t.Logf("program image: %s (%d bytes)", program, info.Size())
}

// dispatchPresenceNode is the ROS 2 node for the example's rule. The presence
// rule's check takes a presence reader, so the node carries the presence
// wrapper between its message fields and the check and calls the check
// directly; a node whose bundle also carries a decimal rule would put the same
// call behind tei_ros2_subscribe (ros2_presence_test.go shows that shape).
const dispatchPresenceNode = `#include "tei_rules.h"

#include <stdio.h>
#include <string.h>

#include "adapter.h"
#include "ros2_presence_adapter.h"

#include <rclc/rclc.h>

typedef struct {
    const char *reason_text;
    tei_value_state reason_state;
    const char *held_text;
    tei_value_state held_state;
} test_message;

static tei_ros2_presence_adapter presence_adapter;
static const char *last_result = "";
static const char *last_about = "";

static const char *result_name(tei_result result)
{
    switch (result) {
    case TEI_SATISFIED: return "satisfied";
    case TEI_NOT_SATISFIED: return "not-satisfied";
    case TEI_UNDECIDED: return "undecided";
    }
    return "";
}

static void set_value(const char *text, tei_value_state *state, const char **stored)
{
    if (text[0] == '-' && text[1] == '\0') {
        *state = TEI_NULL;
        *stored = NULL;
    } else if (text[0] == '?' && text[1] == '\0') {
        *state = TEI_NOT_FETCHED;
        *stored = NULL;
    } else {
        *state = TEI_PRESENT;
        *stored = text;
    }
}

int main(void)
{
    char line[512];
    tei_stub_reset();

    while (fgets(line, sizeof line, stdin) != NULL) {
        test_message message;
        char *fields[3];
        char *cursor = line;
        size_t index;
        tei_result result = TEI_UNDECIDED;
        tei_reason reason = TEI_REASON_NONE;
        uint32_t about = 0;
        tei_status status;

        line[strcspn(line, "\r\n")] = '\0';
        fields[0] = cursor;
        for (index = 1; index < 3; ++index) {
            char *separator = strchr(cursor, '|');
            if (separator == NULL) {
                return 4;
            }
            *separator = '\0';
            cursor = separator + 1;
            fields[index] = cursor;
        }
        set_value(fields[1], &message.reason_state, &message.reason_text);
        set_value(fields[2], &message.held_state, &message.held_text);

        presence_adapter.fields.required.attribute = TEI_ATTR_DISPATCH_SHIPMENT_HOLD_REASON;
        presence_adapter.fields.required.text = message.reason_text;
        presence_adapter.fields.required.absent_state = message.reason_state;
        presence_adapter.fields.compared.attribute = TEI_ATTR_DISPATCH_SHIPMENT_HELD_ON;
        presence_adapter.fields.compared.text = message.held_text;
        presence_adapter.fields.compared.absent_state = message.held_state;

        status = ` + dispatchPresenceChk + `(
            tei_ros2_presence_read, &presence_adapter, &result, &reason, &about);
        if (status != TEI_OK) {
            printf("error|%u\n", (unsigned)status);
            continue;
        }
        last_result = result_name(result);
        if (about == TEI_ATTR_DISPATCH_SHIPMENT_HELD_ON) {
            last_about = "trigger";
        } else if (about == TEI_ATTR_DISPATCH_SHIPMENT_HOLD_REASON) {
            last_about = "required";
        } else {
            last_about = "-";
        }
        printf("%s|%s\n", last_result, last_about);
    }
    return 0;
}
`

// TestROS2NodeJudgesTheShippedExampleRule runs the example's rule through the
// ROS 2 delivery. The presence rule's check takes a presence reader
// (tei_presence_read_fn), so the node carries the presence wrapper (#8327) —
// this test is the shipped-example counterpart of ros2_presence_test.go, whose
// bundle was synthetic.
//
// The four rows and their answers are the example's own table.
func TestROS2NodeJudgesTheShippedExampleRule(t *testing.T) {
	compiler := cCompiler(t)
	out := dispatchExampleOutput(t)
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
	write("ros2_presence_adapter.h", constrainedadapter.Ros2PresenceAdapterHeader)
	write("ros2_presence_adapter.c", constrainedadapter.Ros2PresenceAdapterSource)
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
	write("dispatch_presence_node.c", []byte(dispatchPresenceNode))

	// The bundle is presence-only, so adapter.c is not linked: it converts
	// decimals, and a presence bundle carries no decimal code. adapter.h is
	// included for the value states.
	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "ros2_presence_adapter.c", "rclc_stub.c",
		"dispatch_presence_node.c", "-o", "dispatch_presence_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// The example's four rows. A value is text, "-" is one the message read and
	// found empty, "?" is one it did not carry.
	cases := []struct {
		name, reason, held, want string
	}{
		{"held, with a reason", "customs inspection", "2026-04-02", "satisfied|-"},
		{"held, without a reason", "-", "2026-04-02", "not-satisfied|-"},
		{"not held, without a reason", "-", "-", "satisfied|-"},
		{"not held, with a reason", "wrong address", "-", "satisfied|-"},
	}
	var input strings.Builder
	var wants []string
	var names []string
	for _, c := range cases {
		input.WriteString(strings.Join([]string{c.name, c.reason, c.held}, "|"))
		input.WriteString("\n")
		wants = append(wants, c.want)
		names = append(names, c.name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "dispatch_presence_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash",
			"-lc", "./dispatch_presence_node")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("the ROS 2 node did not run: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the node answered %d lines for %d rows:\n%s", len(lines), len(wants), raw)
	}
	for index, name := range names {
		t.Logf("%s => %s", name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the node answered %q, the example's table says %q", name, lines[index], wants[index])
		}
	}
}
