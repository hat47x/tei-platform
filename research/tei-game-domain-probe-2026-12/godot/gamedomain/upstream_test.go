package beargame_test

import (
	"os"
	"path/filepath"
	"testing"

	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// This file is GAME-05: the re-check against the upstream repository itself.
//
// It is deliberately separate from transcription_test.go. That test checks the
// copy against the digests this probe recorded; this one checks the copy against
// the bytes the game holds today. They answer different questions:
//
//   - the copy is unchanged, and
//   - the copy still matches upstream.
//
// Only the second can notice that the game moved on. It cannot run everywhere:
// it needs a checkout of the game, and this probe is not connected to CI. When
// the checkout is not reachable the test **skips**, and a skip is not evidence
// that the two agree. Read a skip as "unverified", never as "passed".

// findUpstream returns the upstream repository root, and whether it is present.
// VS_BEAR_REPO overrides the default sibling path.
func findUpstream() (string, bool) {
	root := os.Getenv("VS_BEAR_REPO")
	if root == "" {
		// gamedomain -> godot -> probe dir -> research -> repository -> workspace
		root = filepath.Join("..", "..", "..", "..", "..", "vs-bear-simulator")
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return root, false
	}
	return root, true
}

// The re-check: each copied file must still be byte-identical to the file it was
// copied from. A difference means the game changed, and the digest in the
// record is describing a version of the file that no longer exists.
func TestCopiesStillMatchTheUpstreamRepository(t *testing.T) {
	root, ok := findUpstream()
	if !ok {
		t.Skipf("VS Bear Simulator checkout not reachable at %s; set VS_BEAR_REPO to re-check against upstream. "+
			"A skip means unverified, not that the copy matches.", root)
	}
	for name, upstream := range upstreamPaths {
		upstreamBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(upstream)))
		if err != nil {
			t.Fatalf("read upstream %s: %v", upstream, err)
		}
		if got, want := digest(upstreamBytes), transcribedFiles[name]; got != want {
			t.Fatalf("%s: upstream now hashes %s, the copy was taken at %s. "+
				"The game changed; re-copy the file and update testdata/godot/README.md", upstream, got, want)
		}
	}
}

// The stop reasons the probe accepts are the values the scheduler's own
// constant holds. This reads the constant and compares it with the probe's list,
// rather than searching runner assertions for the strings: a test can assert on
// a subset of an enumeration and still pass while the copy is wrong.
func TestUpstreamSchedulerStillStatesTheStopReasonsTheProbeReliesOn(t *testing.T) {
	root, ok := findUpstream()
	if !ok {
		t.Skipf("VS Bear Simulator checkout not reachable at %s; set VS_BEAR_REPO to re-check the declarations", root)
	}
	// The scheduler owns the values; the runner only asserts on some of them.
	const scheduler = "tools/dev/experiments/bot_step_scheduler.gd"
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(scheduler)))
	if err != nil {
		t.Fatalf("read upstream %s: %v", scheduler, err)
	}
	upstream, found := beargame.StopReasonListIn(string(raw))
	if !found {
		t.Fatalf("%s no longer states a STOP_REASONS constant the probe can read; the probe's copy is stale", scheduler)
	}
	if len(upstream) != len(beargame.StopReasons) {
		t.Fatalf("scheduler accepts %d stop reasons %v; the probe states %d %v",
			len(upstream), upstream, len(beargame.StopReasons), beargame.StopReasons)
	}
	for i, reason := range upstream {
		if beargame.StopReasons[i] != reason {
			t.Fatalf("scheduler accepts %v; the probe states %v", upstream, beargame.StopReasons)
		}
	}
}

// The schema label the probe declares is the label the validator compares
// against, read from its own constant rather than from a fixture that carries it.
func TestUpstreamScenarioSchemaStillMatchesTheProbe(t *testing.T) {
	root, ok := findUpstream()
	if !ok {
		t.Skipf("VS Bear Simulator checkout not reachable at %s; set VS_BEAR_REPO to re-check the schema label", root)
	}
	const validator = "tools/dev/experiments/bot_cli_host.gd"
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(validator)))
	if err != nil {
		t.Fatalf("read upstream %s: %v", validator, err)
	}
	schema, found := beargame.ScenarioSchemaIn(string(raw))
	if !found {
		t.Fatalf("%s no longer states a SCENARIO_SCHEMA constant the probe can read", validator)
	}
	// The probe declares exactly one schema label.
	if schema != "bot-scenario-1" {
		t.Fatalf("validator states schema %q; the probe declares %q", schema, "bot-scenario-1")
	}
}

// The host kinds the probe accepts are the kinds the scenario validator
// accepts. This reads the validator's own list and compares it with the probe's,
// rather than searching for the strings anywhere: a string can appear in a
// test case that expects it to be refused.
//
// The first version of this test searched for the strings "scripted",
// "timeline" and "external" and passed, while the probe's list was missing three
// kinds the validator accepts. A test that only looks for presence cannot see a
// missing entry.
func TestUpstreamStillAcceptsTheHostKindsTheProbeAccepts(t *testing.T) {
	root, ok := findUpstream()
	if !ok {
		t.Skipf("VS Bear Simulator checkout not reachable at %s; set VS_BEAR_REPO to re-check the host kinds", root)
	}
	const validator = "tools/dev/experiments/bot_cli_host.gd"
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(validator)))
	if err != nil {
		t.Fatalf("read upstream %s: %v", validator, err)
	}
	upstream, found := beargame.HostKindListIn(string(raw))
	if !found {
		t.Fatalf("%s no longer states a host.kind list the probe can read; the probe's copy is stale", validator)
	}
	if len(upstream) != len(beargame.HostKinds) {
		t.Fatalf("validator accepts %d host kinds %v; the probe states %d %v",
			len(upstream), upstream, len(beargame.HostKinds), beargame.HostKinds)
	}
	for i, kind := range upstream {
		if beargame.HostKinds[i] != kind {
			t.Fatalf("validator accepts %v; the probe states %v", upstream, beargame.HostKinds)
		}
	}
}

func indexOf(haystack, needle string) int {
	if len(needle) == 0 || len(haystack) < len(needle) {
		return -1
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func contains(haystack, needle string) bool { return indexOf(haystack, needle) >= 0 }
