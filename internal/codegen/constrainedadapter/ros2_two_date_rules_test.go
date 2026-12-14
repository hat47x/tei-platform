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

// TestROS2NodeJudgesTwoDateRules runs two date rules through the ROS 2
// delivery over the same message fields: the shipped movement rule
// (moved_on_not_after_counted_on) and its `if present` sibling, which a
// Workspace carries when the business says a record without a counted-on is
// out of the rule's scope. Each rule carries its own date wrapper, and the
// same message is judged by both — the multi-wrapper delivery #7961 left as
// the next piece of work.
//
// The expectations are written here by hand, from the rules' meanings. The
// two rules differ exactly when counted-on is not there: the strict one is
// undecided (value-null), the lenient one satisfies.
func TestROS2NodeJudgesTwoDateRules(t *testing.T) {
	compiler := cCompiler(t)
	// The bundle carries the on-hand rule as well: the ROS 2 adapter links
	// against the decimal standard part, and a date-only bundle would not
	// carry it (the same dependency #7961 recorded).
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
				ID: "stock.movement.moved_on_not_after_counted_on", Symbol: "moved_on_not_after_counted_on",
				Kind: semantic.ValidationNotAfter, Attribute: "stock.movement.moved_on",
				Compared: "stock.movement.counted_on",
			},
			AttributeType: "std.date", ComparedType: "std.date",
		},
		{
			Validation: semantic.Validation{
				ID:     "stock.movement.moved_on_not_after_counted_on_if_present",
				Symbol: "moved_on_not_after_counted_on_if_present",
				Kind:   semantic.ValidationNotAfter, Attribute: "stock.movement.moved_on",
				Compared: "stock.movement.counted_on", IfPresent: true,
			},
			AttributeType: "std.date", ComparedType: "std.date",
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
	write("ros2_date_adapter.h", constrainedadapter.Ros2DateAdapterHeader)
	write("ros2_date_adapter.c", constrainedadapter.Ros2DateAdapterSource)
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_two_date_rules_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_two_date_rules_node.c", node)

	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "ros2_rule_node.c",
		"ros2_date_adapter.c", "rclc_stub.c", "ros2_two_date_rules_node.c",
		"-o", "ros2_two_date_rules_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// Five records. The two rules differ exactly when counted-on is not there: the strict one is undecided, the lenient one satisfies. An unread counted-on is undecided for BOTH: `if present` speaks about records without a value, not about reads that have not happened.
	records := []struct {
		name        string
		movedOn     string
		countedOn   string
		wantStrict  string
		wantLenient string
	}{
		{"moved-on before counted-on", "2026-04-01", "2026-04-03", "satisfied", "satisfied"},
		{"moved-on on counted-on", "2026-04-03", "2026-04-03", "satisfied", "satisfied"},
		{"moved-on after counted-on", "2026-04-04", "2026-04-03", "not-satisfied", "not-satisfied"},
		{"the counted-on is not there", "2026-04-01", "-", "undecided", "satisfied"},
		{"the counted-on was not read", "2026-04-01", "?", "undecided", "undecided"},
	}
	var input strings.Builder
	var wants []string
	var names []string
	for _, record := range records {
		input.WriteString(strings.Join([]string{record.name, record.movedOn, record.countedOn}, "|"))
		input.WriteString("\n")
		wants = append(wants, strings.Join([]string{record.wantStrict, record.wantLenient}, "|"))
		names = append(names, record.name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_two_date_rules_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash",
			"-lc", "./ros2_two_date_rules_node")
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
			t.Errorf("%s: the node answered %q, the rules' meanings say %q", name, lines[index], wants[index])
		}
	}
}
