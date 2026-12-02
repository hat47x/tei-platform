package beargame_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// The four files below were copied by hand from the VS Bear Simulator at commit
// 2f6f3b4. Their digests are written here from the copy, not from the upstream
// repository, so this test catches a change to the copy and cannot see a change
// upstream.
//
// A reader who wants to re-check against the game itself needs the sibling
// checkout; this probe does not do that, and does not claim it.
var transcribedFiles = map[string]string{
	"bot_scenario_smoke.json":            "3f4aa13630a41bb3b30c831b7323c20d9f73fdeee74408f523b42f9db1078b0e",
	"bot_scenario_timeline.json":         "8f204f9a534d4dc79a96a61b357eae0fb88cdd9dfa8570076dc168ed54d49d7f",
	"bot_conformance_observations.jsonl": "975cf14219c87e06ba847f677a9df5ec2a5e6e33cea608cc528ab59585fcd66a",
	"bot_conformance_schedules.jsonl":    "0d3be0407d3e81cbc83cb5821a9f3286c10c3bed22727bb6906863d383451a86",
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "godot", name))
	if err != nil {
		t.Fatalf("transcribed file %s: %v", name, err)
	}
	return raw
}

// The copy is the copy that was recorded. A file that changed without the
// digest changing would be a silent edit of upstream data.
func TestTranscribedFilesMatchTheirRecordedDigests(t *testing.T) {
	if len(transcribedFiles) != 4 {
		t.Fatalf("the record names %d files, the probe transcribes 4", len(transcribedFiles))
	}
	for name, want := range transcribedFiles {
		sum := sha256.Sum256(readFixture(t, name))
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Fatalf("%s digest=%s, the record states %s; the copy changed", name, got, want)
		}
	}
}
