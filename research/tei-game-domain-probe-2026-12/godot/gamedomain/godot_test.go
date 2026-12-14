package beargame_test

import (
	"testing"

	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// The observation stream states two steps. Both stop with "outcome", and the
// steps run 0..29 and 30..59. The expectations are written from the file.
func TestTheObservationStreamSaysWhatTheTestExpects(t *testing.T) {
	observations, err := beargame.DecodeObservations(readFixture(t, "bot_conformance_observations.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != 2 {
		t.Fatalf("the stream holds %d observations, want 2", len(observations))
	}
	want := []struct {
		step, startTick, ticks int64
		stopReason             string
	}{
		{0, 0, 30, "outcome"},
		{1, 30, 30, "outcome"},
	}
	for i, w := range want {
		got := observations[i]
		if got.Step != w.step || got.StartTick != w.startTick || got.Ticks != w.ticks || got.StopReason != w.stopReason {
			t.Fatalf("observation %d = %+v, want step=%d start=%d ticks=%d reason=%s",
				i, got, w.step, w.startTick, w.ticks, w.stopReason)
		}
		if len(got.Position) != 3 {
			t.Fatalf("observation %d position=%v, the runner states a triple", i, got.Position)
		}
	}
}

// Both reasons in the real stream are ones the runner asserts on, so the probe
// reports nothing. That is the answer the recorded enumeration can give; it is
// not a statement that no other reason exists in the game.
func TestEveryStopReasonInTheRealStreamIsRecorded(t *testing.T) {
	observations, err := beargame.DecodeObservations(readFixture(t, "bot_conformance_observations.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if findings := beargame.CheckStopReasons(observations); len(findings) != 0 {
		t.Fatalf("findings=%+v, want none: both reasons are in the runner's enumeration", findings)
	}
	if len(beargame.StopReasons) != 4 {
		t.Fatalf("the enumeration lists %d reasons, the runner asserts 4", len(beargame.StopReasons))
	}
}

// A reason the enumeration does not list is reported, not refused: the copy may
// be behind the game. This is the difference between a mirror and an authority,
// and it is stated as a test so the behaviour cannot quietly become a refusal.
func TestAnUnlistedStopReasonIsReportedNotRefused(t *testing.T) {
	observations := []beargame.Observation{
		{Step: 0, Ticks: 30, StopReason: "outcome", Position: []float64{0, 0, 0}},
		{Step: 1, Ticks: 30, StopReason: "budget", Position: []float64{0, 0, 0}},
	}
	findings := beargame.CheckStopReasons(observations)
	if len(findings) != 1 || findings[0].Code != beargame.FindingStopReasonUnrecorded || findings[0].Subject != "step 1" {
		t.Fatalf("findings=%+v, want one STOP_REASON_UNRECORDED for step 1", findings)
	}
}

// The two scenario files state a schema, a seed, a start height and a host kind.
// The smoke scenario uses a scripted host; the timeline scenario uses a timeline
// host. Both are kinds the runner allows.
func TestTheRealScenariosStateWhatTheTestExpects(t *testing.T) {
	for _, tc := range []struct {
		file     string
		wantSeed int64
		wantKind string
	}{
		{"bot_scenario_smoke.json", 7, "scripted"},
		{"bot_scenario_timeline.json", 5, "timeline"},
	} {
		scenarios, err := beargame.DecodeScenarios(readFixture(t, tc.file))
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		if len(scenarios) != 1 {
			t.Fatalf("%s holds %d scenarios, want 1", tc.file, len(scenarios))
		}
		scenario := scenarios[0]
		if scenario.Schema != "bot-scenario-1" {
			t.Fatalf("%s schema=%q", tc.file, scenario.Schema)
		}
		if scenario.Seed != tc.wantSeed {
			t.Fatalf("%s seed=%d, want %d", tc.file, scenario.Seed, tc.wantSeed)
		}
		if scenario.StartHeight == nil || *scenario.StartHeight != 2.0 {
			t.Fatalf("%s start_height=%v, want 2.0", tc.file, scenario.StartHeight)
		}
		host, err := beargame.DecodeHost(scenario)
		if err != nil {
			t.Fatalf("%s host: %v", tc.file, err)
		}
		if host.Kind != tc.wantKind {
			t.Fatalf("%s host kind=%q, want %q", tc.file, host.Kind, tc.wantKind)
		}
	}
}

// Nothing in the two real scenario files is outside what the schema allows, so
// the probe reports nothing about them.
func TestTheRealScenariosProduceNoFindings(t *testing.T) {
	var all []beargame.Scenario
	for _, name := range []string{"bot_scenario_smoke.json", "bot_scenario_timeline.json"} {
		scenarios, err := beargame.DecodeScenarios(readFixture(t, name))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, scenarios...)
	}
	if findings := beargame.CheckScenarios(all); len(findings) != 0 {
		t.Fatalf("findings=%+v, want none for the two real scenarios", findings)
	}
}

// A scenario whose host kind the schema does not allow is reported, which is the
// finding the runner produces as "unsupported host kind".
func TestAnUnsupportedHostKindIsReported(t *testing.T) {
	const document = `{"schema": "bot-scenario-1", "seed": 1, "host": {"kind": "manual"}}`
	scenarios, err := beargame.DecodeScenarios([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	findings := beargame.CheckScenarios(scenarios)
	if len(findings) != 1 || findings[0].Code != beargame.FindingHostKindUnsupported {
		t.Fatalf("findings=%+v, want one HOST_KIND_UNSUPPORTED", findings)
	}
}

// The real observations have a position triple and a positive tick count, so the
// shape checks report nothing. A position of the wrong length is reported, which
// is the part the DSL cannot state because it has no array attribute.
func TestObservationShapes(t *testing.T) {
	observations, err := beargame.DecodeObservations(readFixture(t, "bot_conformance_observations.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if findings := beargame.CheckObservationShapes(observations); len(findings) != 0 {
		t.Fatalf("findings=%+v, want none for the two real observations", findings)
	}
	broken := []beargame.Observation{
		{Step: 0, Ticks: 30, StopReason: "outcome", Position: []float64{1, 0}},
		{Step: 1, Ticks: 0, StopReason: "outcome", Position: []float64{0, 0, 0}},
	}
	findings := beargame.CheckObservationShapes(broken)
	if len(findings) != 2 {
		t.Fatalf("findings=%+v, want POSITION_SHAPE and TICKS_NOT_POSITIVE", findings)
	}
	if findings[0].Code != beargame.FindingPositionShape || findings[1].Code != beargame.FindingTicksNotPositive {
		t.Fatalf("findings=%+v; sorted by code, POSITION_SHAPE comes first", findings)
	}
}
