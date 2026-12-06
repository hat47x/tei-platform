package constrainedadapter_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/constrainedadapter"
	"tei/internal/codegen/withinexpectations"
)

// TestROS2NodeJudgesMessagesByTheRule compiles the ROS 2 node against the
// stub rclc and drives it the way rclc's executor would: one message per
// case, through the callback the node registered.
//
// What it proves: the node registers a callback with rclc's shape, the
// callback's context reaches the rule, one message is one read attempt, and
// the answer the node reports is the answer the rule gives — the same authored
// table the Go and plain-C paths use.
//
// What it does not prove: that the node compiles against a real ROS 2
// installation, or that a subscription receives anything over DDS. The stub
// carries rclc's declarations, copied from the upstream headers, so the first
// is a statement about the API's shape and the second is out of reach here.

func TestROS2NodeJudgesMessagesByTheRule(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixtureRules(t)})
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
	write("adapter.h", constrainedadapter.Header)
	write("adapter.c", constrainedadapter.Source)
	ros2 := filepath.Join("internal", "ros2")
	for _, name := range []string{"ros2_rule_adapter.h", "ros2_rule_adapter.c", "ros2_rule_node.c"} {
		raw, err := os.ReadFile(filepath.Join(ros2, name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, raw)
	}
	write("rclc_stub.c", mustRead(t, filepath.Join(ros2, "stub", "rclc_stub.c")))
	// The stub's headers live in a directory named rclc, so that
	// <rclc/rclc.h> resolves to it. A real ROS 2 installation would provide
	// the real ones in the same place. The include path is relative: the
	// compiler runs with the work directory as its current directory, and a
	// Windows path would not resolve inside WSL.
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_node.c", node)

	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "ros2_rule_node.c",
		"rclc_stub.c", "ros2_node.c", "-o", "ros2_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// The cases are the shared table, in its order. The node's message holds
	// the two values as text, so no floating point rounding happens on the
	// way to the rule.
	//
	// Two of the table's cases describe a reader whose attempt is unknown or
	// whose two values came from different attempts. A ROS 2 subscription
	// cannot produce either: one message is one read, so the node always
	// knows the attempt and always gives both fields the same one. Those two
	// cases are therefore left out here, and the reason is stated rather than
	// hidden. What remains is nine cases the node must answer exactly as the
	// table says.
	var input strings.Builder
	var wants []string
	var names []string
	for _, tc := range withinexpectations.Cases() {
		switch tc.Name {
		case "read attempt unavailable", "mixed read attempts":
			// A ROS 2 message is one read: the attempt is known and is
			// the same for both of its fields. These two states belong to
			// a reader that combines several sources.
			continue
		}
		high := tc.HighText
		switch tc.HighState {
		case "null":
			high = "-"
		case "not-fetched":
			high = "?"
		}
		value := tc.Value
		if value == "" {
			value = "-"
		}
		rule := "mapped"
		if tc.Rule == "sales.order_line.quantity_within_limit_strict" {
			rule = "strict"
		}
		input.WriteString(strings.Join([]string{tc.Name, rule, value, high}, "|"))
		input.WriteString("\n")
		result := tc.WantResult
		status := "0"
		switch {
		case tc.WantUndecided != "":
			result = "undecided"
		case tc.WantError == "the range specification is wrong":
			result, status = "", "1"
		case tc.WantError == "cannot mix read attempts":
			result, status = "", "2"
		}
		// The last field is the message counter. It holds that each case was
		// a message of its own, which is what makes each one a separate read.
		wants = append(wants, fmt.Sprintf("%s|1|%s|%d", result, status, len(wants)+1))
		names = append(names, tc.Name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash", "-lc", "./ros2_node")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("the ROS 2 node did not run: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the node answered %d lines for %d cases:\n%s", len(lines), len(wants), raw)
	}
	for index, name := range names {
		t.Logf("%s => %s", name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the node answered %q, the shared table says %q", name, lines[index], wants[index])
		}
	}
}

// TestROS2CallbackCarriesOneAttemptPerMessage holds the part of the ROS 2
// contract that is easy to get wrong: two Attributes of one message belong to
// the same read, and two messages belong to different reads.
//
// A rule that compares two Attributes refuses a message whose two values came
// from different attempts. If the node gave each field its own attempt, every
// within rule would fail on every message.
func TestROS2CallbackCarriesOneAttemptPerMessage(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixtureRules(t)})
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
	write("adapter.h", constrainedadapter.Header)
	write("adapter.c", constrainedadapter.Source)
	ros2 := filepath.Join("internal", "ros2")
	for _, name := range []string{"ros2_rule_adapter.h", "ros2_rule_adapter.c"} {
		write(name, mustRead(t, filepath.Join(ros2, name)))
	}
	// The driver reads the attempt numbers the node gave the two fields, so
	// the attempt rule is observed rather than assumed.
	write("attempt_probe.c", mustRead(t, filepath.Join("testdata", "ros2_attempt_probe.c")))
	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "attempt_probe.c", "-o", "attempt_probe")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the attempt probe did not compile: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "attempt_probe"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash", "-lc", "./attempt_probe")
	}
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("the attempt probe did not run: %v", err)
	}
	want := "same=1|different=1\n"
	if string(raw) != want {
		t.Fatalf("the node gave %q, want %q", raw, want)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
