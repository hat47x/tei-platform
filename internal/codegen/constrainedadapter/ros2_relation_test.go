package constrainedadapter_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/constrainedadapter"
	"tei/internal/semantic"
)

// TestROS2NodeJudgesRelationRules runs the two relation kinds through the ROS 2
// delivery. A relation rule's check takes a row-at-a-time reader
// (tei_overlap_read_fn / tei_unique_relation_read_fn), so the node carries the
// relation wrappers (ros2_overlap_adapter and ros2_unique_adapter) between the
// messages it accumulated
// and the check — the same shape as the date wrapper (#7961) and the presence
// wrapper (#8327), for the fourth and fifth reader forms.
//
// The coupling a relation has and a value rule does not is the reason this
// wrapper exists: a value rule's reading is one message, while a relation's
// rows arrive across several. The node therefore decides when the relation is
// complete, and the wrapper reports coverage only as the node stated it; the
// standard parts turn an incomplete relation into an undecided answer with
// relation-partially-read rather than guessing.
//
// The bundle carries three rules so one node shows all three shapes:
//
//   - the ungrouped no-overlap rule,
//   - the grouped no-overlap rule (the group value rides in the row and two
//     rows are compared only when they share it),
//   - the relation-unique rule.
//
// The expectations are written here by hand, from the rules' meanings:
//
//   - no-overlap: two periods that share no day satisfy; two that share a day
//     do not; a date that is not there or was not read leaves the rule
//     undecided, because the rule speaks about periods;
//   - grouped no-overlap: two periods of different people may share days; two
//     periods of the same person may not; a group value that was not read
//     leaves the pair's comparison unknown, so the rule is undecided with
//     relation-key-not-fetched and the group attribute is what it is about;
//   - relation-unique: distinct keys satisfy; a repeated key does not; an
//     unread key beside another row could still collide, so the rule stays
//     undecided; two keys the message does not carry leave it undecided;
//   - a relation the node did not mark complete leaves every rule undecided
//     with relation-partially-read;
//   - a relation with more rows than the declared maximum is refused, not
//     decided.
func TestROS2NodeJudgesRelationRules(t *testing.T) {
	compiler := cCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Prefix: "tei", Rules: []cemit.Rule{
		{
			Validation: semantic.Validation{
				ID:        "organization.membership.periods_do_not_overlap",
				Symbol:    "periods_do_not_overlap",
				Kind:      semantic.ValidationNoOverlap,
				Attribute: "organization.membership.starts_on", Compared: "organization.membership.ends_on",
				Relation: "organization.members",
			},
			AttributeType: "std.date", ComparedType: "std.date",
		},
		{
			Validation: semantic.Validation{
				ID:        "organization.membership.periods_do_not_overlap_per_person",
				Symbol:    "periods_do_not_overlap_per_person",
				Kind:      semantic.ValidationNoOverlap,
				Attribute: "organization.membership.starts_on", Compared: "organization.membership.ends_on",
				Relation: "organization.members", GroupBy: "organization.membership.person",
			},
			AttributeType: "std.date", ComparedType: "std.date",
		},
		{
			Validation: semantic.Validation{
				ID: "sales.order_line.line_number_unique", Symbol: "line_number_unique",
				Kind:      semantic.ValidationRelationUnique,
				Attribute: "sales.order_line.line_number",
				Relation:  "sales.order.lines",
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
	write("ros2_overlap_adapter.h", constrainedadapter.Ros2OverlapAdapterHeader)
	write("ros2_overlap_adapter.c", constrainedadapter.Ros2OverlapAdapterSource)
	write("ros2_unique_adapter.h", constrainedadapter.Ros2UniqueAdapterHeader)
	write("ros2_unique_adapter.c", constrainedadapter.Ros2UniqueAdapterSource)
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
	node, err := os.ReadFile(filepath.Join("testdata", "ros2_relation_node.c"))
	if err != nil {
		t.Fatal(err)
	}
	write("ros2_relation_node.c", node)

	// The node uses no generic adapter call, so adapter.c is not linked: a
	// relation-only bundle carries no decimal code, and adapter.c would need
	// it. adapter.h is included for the value states.
	build := compiler(work, "-std=c99", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-I", "stub", "-I", ".",
		"tei_rules.c", "ros2_overlap_adapter.c", "ros2_unique_adapter.c", "rclc_stub.c", "ros2_relation_node.c",
		"-o", "ros2_relation_node")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the ROS 2 node did not compile: %v\n%s", err, raw)
	}

	// day is the index the no-overlap standard part reads: days since the
	// epoch, the same number the shared expectation table uses.
	day := func(month, dayOfMonth int) string {
		return fmt.Sprint(time.Date(2026, time.Month(month), dayOfMonth, 0, 0, 0, 0, time.UTC).Unix() / 86400)
	}
	overlap := func(start, end, complete string) string {
		return fmt.Sprintf("overlap|%s|%s|-|%s", start, end, complete)
	}
	grouped := func(start, end, group, complete string) string {
		return fmt.Sprintf("group|%s|%s|%s|%s", start, end, group, complete)
	}
	unique := func(key, complete string) string {
		return fmt.Sprintf("unique|%s|-|-|%s", key, complete)
	}

	cases := []struct {
		name  string
		lines []string
		want  string
	}{
		{"no-overlap: two periods that share no day", []string{
			overlap(day(4, 1), day(4, 30), "0"),
			overlap(day(5, 1), day(5, 31), "1"),
		}, "satisfied|none|relation|ok"},
		{"no-overlap: two periods that share a day", []string{
			overlap(day(4, 1), day(4, 30), "0"),
			overlap(day(4, 30), day(5, 31), "1"),
		}, "not-satisfied|none|relation|ok"},
		{"no-overlap: one row", []string{
			overlap(day(4, 1), day(4, 30), "1"),
		}, "satisfied|none|relation|ok"},
		{"no-overlap: a start that is not there", []string{
			overlap("-", day(4, 30), "1"),
		}, "undecided|value-null|start|ok"},
		{"no-overlap: an unread start", []string{
			overlap("?", day(4, 30), "1"),
		}, "undecided|value-not-fetched|start|ok"},
		{"no-overlap: a relation the node did not mark complete", []string{
			overlap(day(4, 1), day(4, 30), "0"),
			overlap(day(5, 1), day(5, 31), "2"),
		}, "undecided|relation-partially-read|start|ok"},
		{"grouped: two people whose periods share days", []string{
			grouped(day(4, 1), day(4, 30), "p1", "0"),
			grouped(day(4, 15), day(5, 31), "p2", "1"),
		}, "satisfied|none|relation|ok"},
		{"grouped: one person twice at the same time", []string{
			grouped(day(4, 1), day(4, 30), "p1", "0"),
			grouped(day(4, 15), day(5, 31), "p1", "1"),
		}, "not-satisfied|none|relation|ok"},
		{"grouped: a group value the message did not read", []string{
			grouped(day(4, 1), day(4, 30), "?", "0"),
			grouped(day(4, 15), day(5, 31), "p1", "1"),
		}, "undecided|relation-key-not-fetched|group|ok"},
		{"grouped: a relation the node did not mark complete", []string{
			grouped(day(4, 1), day(4, 30), "p1", "0"),
			grouped(day(5, 1), day(5, 31), "p2", "2"),
		}, "undecided|relation-partially-read|start|ok"},
		{"relation-unique: distinct keys", []string{
			unique("1", "0"),
			unique("2", "1"),
		}, "satisfied|none|relation|ok"},
		{"relation-unique: a repeated key", []string{
			unique("7", "0"),
			unique("7", "1"),
		}, "not-satisfied|none|relation|ok"},
		{"relation-unique: one key the message does not carry", []string{
			unique("1", "0"),
			unique("-", "1"),
		}, "satisfied|none|relation|ok"},
		{"relation-unique: an unread key beside another row", []string{
			unique("1", "0"),
			unique("?", "1"),
		}, "undecided|relation-key-not-fetched|relation|ok"},
		{"relation-unique: two keys the message does not carry", []string{
			unique("-", "0"),
			unique("-", "1"),
		}, "undecided|relation-key-null|relation|ok"},
		{"relation-unique: a relation the node did not mark complete", []string{
			unique("1", "0"),
			unique("2", "2"),
		}, "undecided|relation-partially-read|relation|ok"},
	}
	var input strings.Builder
	var names []string
	var wants []string
	for _, c := range cases {
		for _, line := range c.lines {
			input.WriteString(line)
			input.WriteString("\n")
		}
		names = append(names, c.name)
		wants = append(wants, c.want)
	}
	// A relation with more rows than the declared maximum: the 33rd add is
	// refused, and nothing is judged.
	for index := 0; index < 33; index++ {
		complete := "0"
		if index == 32 {
			complete = "1"
		}
		input.WriteString(overlap(fmt.Sprint(index*10), fmt.Sprint(index*10+1), complete))
		input.WriteString("\n")
	}
	names = append(names, "no-overlap: a relation with more rows than the declared maximum")
	wants = append(wants, "error|range-invalid|-|range-invalid")

	run := exec.CommandContext(t.Context(), filepath.Join(work, "ros2_relation_node"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", work, "-e", "bash",
			"-lc", "./ros2_relation_node")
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
			t.Errorf("%s: the node answered %q, the rules' meanings say %q", name, lines[index], wants[index])
		}
	}
}
