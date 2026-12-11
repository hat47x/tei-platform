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
	"tei/internal/semantic"
)

// TestROS2NodeJudgesARequiredIfRule runs a required-if rule through the ROS 2
// delivery. The presence rule's check takes a presence reader
// (tei_presence_read_fn), so the node carries the presence wrapper
// (ros2_presence_adapter) between the message's fields and the check — the
// same shape as the date wrapper (#7961), for the third reader form.
//
// The rule is the shared presence table's own: discount_reason is required
// whenever discount holds a value. No shipped Workspace carries a required-if
// rule yet, so this bundle is synthetic; it proves the wrapper shape, not a
// shipped domain case. The bundle carries the stock-ledger's on-hand rule as
// well, because the ROS 2 adapter links against the decimal standard part and
// a presence-only bundle would not carry it (the same dependency #7961
// recorded).
func TestROS2NodeJudgesARequiredIfRule(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: []cemit.Rule{
		{
			Validation: semantic.Validation{
				ID: "stock.stock_item.on_hand_non_negative", Symbol: "on_hand_non_negative",
				Kind: semantic.ValidationOperator, Attribute: "stock.stock_item.on_hand",
				Operator: "stock.non_negative",
			},
			AttributeType: "std.decimal", NonNegative: true,
		},
		{
			Validation: semantic.Validation{
				ID: "sales.order_line.discount_reason_required", Symbol: "discount_reason_required",
				Kind: semantic.ValidationRequiredIf, Attribute: "sales.order_line.discount_reason",
				Compared: "sales.order_line.discount",
			},
		},
	}})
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
	write("ros2_presence_adapter.h", constrainedadapter.Ros2PresenceAdapterHeader)
	write("ros2_presence_adapter.c", constrainedadapter.Ros2PresenceAdapterSource)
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_presence_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_presence_node.c", node)

	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "ros2_rule_node.c",
		"ros2_presence_adapter.c", "rclc_stub.c", "ros2_presence_node.c",
		"-o", "ros2_presence_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// The cases are the shared presence table, in its order. A value is text
	// ("5"), "-" is one the message read and found empty, "?" is one it did
	// not carry. The expected about names which attribute the undecided
	// reason is about: the trigger, or the required attribute.
	records := []struct {
		name, required, trigger, want string
	}{
		{"the trigger has a value and so does the required attribute", "5", "5", "satisfied|-"},
		{"the trigger has a value and the required attribute does not", "-", "5", "not-satisfied|-"},
		{"the trigger has no value, so the rule says nothing", "-", "-", "satisfied|-"},
		{"the trigger has no value and the required attribute does", "5", "-", "satisfied|-"},
		{"neither was read", "?", "?", "undecided|trigger"},
		{"the trigger was not read and the required attribute has a value", "5", "?", "satisfied|-"},
		{"the trigger was not read and the required attribute has no value", "-", "?", "undecided|trigger"},
		{"the trigger has a value and the required attribute was not read", "?", "5", "undecided|required"},
		{"the trigger has no value and the required attribute was not read", "?", "-", "satisfied|-"},
	}
	var input strings.Builder
	var wants []string
	var names []string
	for _, record := range records {
		input.WriteString(strings.Join([]string{record.name, record.required, record.trigger}, "|"))
		input.WriteString("\n")
		wants = append(wants, record.want)
		names = append(names, record.name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_presence_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash",
			"-lc", "./ros2_presence_node")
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
			t.Errorf("%s: the node answered %q, the shared table says %q", name, lines[index], wants[index])
		}
	}
}
