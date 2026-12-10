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

// TestROS2NodeJudgesAMixedBundle runs a mixed bundle — the stock-ledger's
// on_hand_non_negative (a decimal reader) and its
// moved_on_not_after_counted_on (a date reader) — through the ROS 2 delivery
// with both rules subscribed. #7932 drove the date rule by calling its check
// directly; this test drives both rules through the subscriptions the stub
// recorded, which is the shape a real two-rule node has.
//
// The expectations are written here by hand, from the rules' meanings. The
// two rules read different attributes, so one rule's missing value does not
// decide the other: the date rule is decided by its own two dates alone.
func TestROS2NodeJudgesAMixedBundle(t *testing.T) {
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
				ID: "stock.movement.moved_on_not_after_counted_on", Symbol: "moved_on_not_after_counted_on",
				Kind: semantic.ValidationNotAfter, Attribute: "stock.movement.moved_on",
				Compared: "stock.movement.counted_on",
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_mixed_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_mixed_node.c", node)

	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "adapter.c", "ros2_rule_adapter.c", "ros2_rule_node.c",
		"ros2_date_adapter.c", "rclc_stub.c", "ros2_mixed_node.c", "-o", "ros2_mixed_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// Five records. The dates are full YYYY-MM-DD texts, which is what the
	// message carries; the date wrapper converts them strictly. The two rules
	// read different attributes: a missing on-hand does not decide the date
	// rule, and missing dates do not decide the on-hand rule.
	records := []struct {
		name, onHand, movedOn, countedOn, wantOnHand, wantDate string
	}{
		{"every reading present", "120", "2026-04-01", "2026-04-03", "satisfied", "satisfied"},
		{"zeros are facts", "0", "2026-04-03", "2026-04-03", "satisfied", "satisfied"},
		{"a negative on-hand; moved-on after counted-on", "-1", "2026-04-04", "2026-04-03", "not-satisfied", "not-satisfied"},
		{"every value of the record is not there", "N", "N", "N", "undecided", "undecided"},
		{"every value of the record was not read", "?", "?", "?", "undecided", "undecided"},
	}
	var input strings.Builder
	var wants []string
	var names []string
	for _, record := range records {
		onHand := record.onHand
		if onHand == "N" {
			onHand = "-"
		} else if onHand == "?" {
			onHand = "?"
		}
		movedOn := record.movedOn
		if movedOn == "N" {
			movedOn = "-"
		} else if movedOn == "?" {
			movedOn = "?"
		}
		countedOn := record.countedOn
		if countedOn == "N" {
			countedOn = "-"
		} else if countedOn == "?" {
			countedOn = "?"
		}
		input.WriteString(strings.Join([]string{record.name, onHand, movedOn, countedOn}, "|"))
		input.WriteString("\n")
		wants = append(wants, strings.Join([]string{record.wantOnHand, record.wantDate}, "|"))
		names = append(names, record.name)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_mixed_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash",
			"-lc", "./ros2_mixed_node")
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
