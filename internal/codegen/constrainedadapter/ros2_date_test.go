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

// TestROS2NodeJudgesTheStockLedgerDateRule runs the shipped stock-ledger
// Workspace's moved_on_not_after_counted_on rule through the ROS 2 delivery.
// The date rule's check takes a date reader, so the node carries the date
// wrapper (ros2_date_adapter) between the message's date texts and the check.
// This is the mixed-bundle delivery the on-hand test (#7932) did not claim.
//
// The expectations are written here by hand, from the rule's meaning: moved-on
// on or before counted-on satisfies, a moved-on after counted-on does not,
// a date that is not there is undecided with value-null, and an unread date
// is undecided with value-not-fetched.
func TestROS2NodeJudgesTheStockLedgerDateRule(t *testing.T) {
	compiler := cCompiler(t)
	// The bundle carries the on-hand rule as well: the ROS 2 adapter links
	// against the decimal standard part, and a date-only bundle would not
	// carry it. This matches the shipped stock-ledger bundle, where the two
	// kinds are together.
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: []cemit.Rule{{
		Validation: semantic.Validation{
			ID: "stock.stock_item.on_hand_non_negative", Symbol: "on_hand_non_negative",
			Kind: semantic.ValidationOperator, Attribute: "stock.stock_item.on_hand",
			Operator: "stock.non_negative",
		},
		AttributeType: "std.decimal", NonNegative: true,
	}, {
		Validation: semantic.Validation{
			ID: "stock.movement.moved_on_not_after_counted_on", Symbol: "moved_on_not_after_counted_on",
			Kind: semantic.ValidationNotAfter, Attribute: "stock.movement.moved_on",
			Compared: "stock.movement.counted_on",
		},
		AttributeType: "std.date", ComparedType: "std.date",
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
	write("ros2_date_adapter.h", constrainedadapter.Ros2DateAdapterHeader)
	write("ros2_date_adapter.c", constrainedadapter.Ros2DateAdapterSource)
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_date_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_date_node.c", node)

	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "ros2_rule_node.c",
		"ros2_date_adapter.c", "rclc_stub.c", "ros2_date_node.c", "-o", "ros2_date_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// Five records. The dates are 2026-04-01..2026-04-09; the day of April
	// orders as the dates do. "-" is a date the message read and found empty,
	// "?" is one it did not carry at all.
	records := []struct {
		name, movedOn, countedOn, want string
	}{
		{"moved-on before counted-on", "2026-04-01", "2026-04-03", "satisfied"},
		{"moved-on on counted-on", "2026-04-03", "2026-04-03", "satisfied"},
		{"moved-on after counted-on", "2026-04-04", "2026-04-03", "not-satisfied"},
		{"the moved-on is not there", "-", "2026-04-03", "undecided"},
		{"the counted-on was not read", "2026-04-01", "?", "undecided"},
	}
	var input strings.Builder
	var wants []string
	var names []string
	for _, record := range records {
		input.WriteString(strings.Join([]string{record.name, record.movedOn, record.countedOn}, "|"))
		input.WriteString("\n")
		wants = append(wants, strings.Join([]string{record.want, "0"}, "|"))
		names = append(names, record.name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_date_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash", "-lc", "./ros2_date_node")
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
