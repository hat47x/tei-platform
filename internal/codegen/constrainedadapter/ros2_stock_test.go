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
	"tei/internal/semantic"
)

// TestROS2NodeJudgesTheStockLedgerOnHandRule runs the shipped stock-ledger
// Workspace's on-hand rule through the ROS 2 node. The node's generic check
// slot takes it with no adapter change, which is what this test exists to
// prove for this domain.
//
// The expectations are written here by hand, from the rule's meaning: a
// non-negative decimal satisfies unless it is negative, a value that is not
// there is undecided with value-null, and an unread value is undecided with
// value-not-fetched.
//
// The ledger's date rule is not run here: its generated check takes a date
// reader (tei_date_read_fn), not the generic tei_check_fn the ROS 2 adapter
// carries. A wrapper reader that adapts the message's fields into a date
// reading is real design work and is not claimed here.
func TestROS2NodeJudgesTheStockLedgerOnHandRule(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: []cemit.Rule{{
		Validation: semantic.Validation{
			ID: "stock.stock_item.on_hand_non_negative", Symbol: "on_hand_non_negative",
			Kind: semantic.ValidationOperator, Attribute: "stock.stock_item.on_hand",
			Operator: "stock.non_negative",
		},
		AttributeType: "std.decimal", NonNegative: true,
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_stock_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_stock_node.c", node)

	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "ros2_rule_node.c",
		"rclc_stub.c", "ros2_stock_node.c", "-o", "ros2_stock_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	var input strings.Builder
	var wants []string
	var names []string
	records := []struct {
		name, onHand, want string
	}{
		{"a positive on-hand", "120", "satisfied"},
		{"zero on-hand is a fact", "0", "satisfied"},
		{"a negative on-hand", "-1", "not-satisfied"},
		{"an on-hand that is not there", "-", "undecided"},
		{"an on-hand that was not read", "?", "undecided"},
	}
	for _, record := range records {
		input.WriteString(strings.Join([]string{record.name, record.onHand, "-", "-"}, "|"))
		input.WriteString("\n")
		wants = append(wants, strings.Join([]string{record.want, "1", "0", fmt.Sprint(len(wants) + 1)}, "|"))
		names = append(names, record.name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_stock_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash", "-lc", "./ros2_stock_node")
	}
	run.Stdin = strings.NewReader(input.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("the ROS 2 node did not run: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(wants) {
		t.Fatalf("the node answered %d lines for %d records:\n%s", len(lines), len(wants), raw)
	}
	for index, name := range names {
		t.Logf("%s => %s", name, lines[index])
		if lines[index] != wants[index] {
			t.Errorf("%s: the node answered %q, the rule's meaning says %q", name, lines[index], wants[index])
		}
	}
}
