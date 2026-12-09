package beargame_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// PhaseRecord is one observed phase of a run: the derived name, the flags it was
// derived from, and the stop reason at that moment. The shape is the probe's, and
// it matches what the observation tool writes for --scheduler-case=transitions.
type PhaseRecord struct {
	Order             int64  `json:"order"`
	Phase             string `json:"phase"`
	Tick              int64  `json:"tick"`
	Revision          int64  `json:"revision"`
	Pending           bool   `json:"pending"`
	Paused            bool   `json:"paused"`
	CompletionPending bool   `json:"completion_pending"`
	StopReason        string `json:"stop_reason"`
	Note              string `json:"note"`
}

const transitionsDigest = "0dc2bee90ef41c64dede7e1bd6bc4d6e897a3446325d29bdcaa8a6199805a4a3"

func readPhases(t *testing.T) []PhaseRecord {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "godot", "godot-run-transitions.jsonl"))
	if err != nil {
		t.Fatalf("transition run: %v", err)
	}
	var phases []PhaseRecord
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var phase PhaseRecord
		if err := json.Unmarshal(line, &phase); err != nil {
			t.Fatalf("transition line is not JSON: %v", err)
		}
		phases = append(phases, phase)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return phases
}

// The run is the run that was recorded.
func TestTheTransitionRunMatchesItsDigest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "godot", "godot-run-transitions.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if got := digest(raw); got != transitionsDigest {
		t.Fatalf("digest=%s, the record states %s; the file changed", got, transitionsDigest)
	}
}

// The scheduler passes paused -> pending -> paused while a four-tick step runs.
// These are the scheduler's own flags; the phase names are the probe's
// derivation, and the flags are recorded so the derivation can be checked.
func TestTheTransitionRunStatesWhatTheSchedulerDid(t *testing.T) {
	phases := readPhases(t)
	if len(phases) != 4 {
		t.Fatalf("the run holds %d phases, want 4", len(phases))
	}
	want := []struct {
		phase      string
		tick       int64
		revision   int64
		pending    bool
		paused     bool
		stopReason string
	}{
		{"paused", 0, 0, false, true, ""},
		{"pending", 0, 1, true, true, ""},
		{"paused", 4, 2, false, true, "outcome"},
		{"paused", 4, 2, false, true, "outcome"},
	}
	for i, w := range want {
		got := phases[i]
		if got.Phase != w.phase || got.Tick != w.tick || got.Revision != w.revision ||
			got.Pending != w.pending || got.Paused != w.paused || got.StopReason != w.stopReason {
			t.Fatalf("phase %d = %+v, want phase=%s tick=%d revision=%d pending=%v paused=%v stop=%q",
				i, got, w.phase, w.tick, w.revision, w.pending, w.paused, w.stopReason)
		}
		if got.Order != int64(i) {
			t.Fatalf("phase %d states order %d", i, got.Order)
		}
	}
}

// Every recorded phase name is one the declaration enumerates. The derivation and
// the declaration have to agree; a name the declaration does not list would be a
// value the probe cannot say it observed.
func TestEveryRecordedPhaseNameIsDeclared(t *testing.T) {
	declared := map[string]bool{
		"unconfigured":       true,
		"completion-pending": true,
		"pending":            true,
		"paused":             true,
		"advancing":          true,
	}
	phases := readPhases(t)
	seen := map[string]bool{}
	for _, phase := range phases {
		if !declared[phase.Phase] {
			t.Fatalf("phase %q is not in the declared enumeration", phase.Phase)
		}
		seen[phase.Phase] = true
	}
	// This run must reach the two phases it claims to; a run that stayed in one
	// phase would not show a transition at all.
	if !seen["paused"] || !seen["pending"] {
		t.Fatalf("phases=%v, the run states paused and pending", seen)
	}
}

// The derivation is re-checked from the flags, not trusted. If the tool's
// derivation and this reading ever disagree, one of them is wrong and the test
// says so rather than letting the name stand.
func TestThePhaseDerivationFollowsFromTheFlags(t *testing.T) {
	for _, phase := range readPhases(t) {
		var want string
		switch {
		case phase.CompletionPending:
			want = "completion-pending"
		case phase.Pending && phase.Paused:
			want = "pending"
		case !phase.Pending && phase.Paused:
			want = "paused"
		default:
			want = "advancing"
		}
		if phase.Phase != want {
			t.Fatalf("phase %d: name=%q, the flags give %q (%+v)", phase.Order, phase.Phase, want, phase)
		}
	}
}

// The step advances the tick and the revision, and the second observe of the same
// state reports the same values: observing does not itself change the scheduler.
func TestObservingTwiceDoesNotChangeTheScheduler(t *testing.T) {
	phases := readPhases(t)
	last := phases[len(phases)-1]
	secondLast := phases[len(phases)-2]
	if last.Tick != secondLast.Tick || last.Revision != secondLast.Revision ||
		last.Phase != secondLast.Phase || last.StopReason != secondLast.StopReason {
		t.Fatalf("two observes of the same state differ: %+v vs %+v", secondLast, last)
	}
}
