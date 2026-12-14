package beargame_test

import (
	"encoding/json"

	gamedomain "tei/research/tei-game-domain-probe-2026-12/gamedomain"
)

// recordWithStopReason builds a record of bear.step_observation that holds one
// stop reason. It is the test's own construction, used where a case needs a value
// the runs do not state.
func recordWithStopReason(reason string) gamedomain.Record {
	text := reason
	return gamedomain.Record{
		Data:    "bear.step_observation",
		TextVal: map[string]*string{"bear.step_observation.stop_reason": &text},
	}
}

// jsonUnmarshal is json.Unmarshal, named here so a test that reads one raw
// record does not import encoding/json for a single call.
func jsonUnmarshal(raw []byte, target any) error { return json.Unmarshal(raw, target) }
