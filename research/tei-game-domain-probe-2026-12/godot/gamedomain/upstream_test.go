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

// The upstream facts the probe's declarations rest on, re-read from the game
// rather than from a copy of it. A value the probe asserts on that is no longer
// in the runner is a stale declaration, and this test says so.
func TestUpstreamStillStatesTheStopReasonsTheProbeReliesOn(t *testing.T) {
	root, ok := findUpstream()
	if !ok {
		t.Skipf("VS Bear Simulator checkout not reachable at %s; set VS_BEAR_REPO to re-check the declarations", root)
	}
	// The scheduler runner asserts on these four values; the probe's
	// StopReasons copies them.
	const runner = "tests/bot_step_scheduler_runner.gd"
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(runner)))
	if err != nil {
		t.Fatalf("read upstream %s: %v", runner, err)
	}
	body := string(raw)
	for _, reason := range []string{"outcome", "requested", "error", "event"} {
		needle := `stop_reason"]) == "` + reason + `"`
		if !contains(body, needle) {
			t.Fatalf("%s no longer asserts stop_reason == %q; the probe's enumeration is stale", runner, reason)
		}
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
