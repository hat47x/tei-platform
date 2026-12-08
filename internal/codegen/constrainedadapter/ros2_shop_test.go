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
	"tei/internal/codegen/nonnegativeexpectations"
	"tei/internal/semantic"
)

// TestROS2NodeJudgesByANonNegativeRule runs the shipped shop-catalog
// Workspace's non-negative rule through the ROS 2 node. The rule rides in the
// node's generic check slot, so no adapter change is expected — this test
// exists to prove that, and to give the IoT delivery a real-domain case on
// the ROS 2 path.
//
// The expectations come from the shared non-negative table. A message whose
// price is not there is undecided with value-null, and one whose price was
// not read is undecided with value-not-fetched.
func TestROS2NodeJudgesByANonNegativeRule(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: []cemit.Rule{{
		Validation: semantic.Validation{
			ID: "shop.product.price_non_negative", Symbol: "price_non_negative",
			Kind: semantic.ValidationOperator, Attribute: "shop.product.price",
			Operator: "shop.non_negative",
		},
		AttributeType: "std.integer", NonNegative: true,
	}}})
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_shop_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_shop_node.c", node)

	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "ros2_rule_node.c",
		"rclc_stub.c", "ros2_shop_node.c", "-o", "ros2_shop_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// The node's message holds the price as text. The shared table's answers
	// ride with each case: satisfied, not-satisfied, or undecided with its
	// reason. A price that is not there is "-" in the node's field form.
	var input strings.Builder
	var wants []string
	var names []string
	for _, tc := range nonnegativeexpectations.Cases() {
		value := tc.Value
		if value == "NULL" {
			value = "-"
		}
		result := tc.WantResult
		if tc.WantUndecided != "" {
			result = "undecided"
		}
		input.WriteString(strings.Join([]string{tc.Name, "main", value, "-"}, "|"))
		input.WriteString("\n")
		// The last field is the message counter. It holds that each case was
		// a message of its own, which is what makes each one a separate read.
		wants = append(wants, fmt.Sprintf("%s|1|0|%d", result, len(wants)+1))
		names = append(names, tc.Name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_shop_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash", "-lc", "./ros2_shop_node")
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
