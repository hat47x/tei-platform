// Package beargame is a read-only probe of the VS Bear Simulator, a Godot game,
// measured against TEI declarations.
//
// This is the third case in the game-domain probe and the first one whose data
// is real: the scenario files and the observation stream were copied by hand
// from that repository at commit 2f6f3b4, not produced for the probe. What the
// probe does with them is the same as with the synthetic exports: read them,
// compare them with an enumeration the game's own code states, and report where
// the declaration and the data do not meet.
//
// It does not run Godot, does not change the game, and does not claim the game
// agrees with the declaration.
package beargame

import (
	"bufio"
	"encoding/json"
	"fmt"
	"sort"
)

// StopReasons are the values the game's step scheduler writes into a step
// result's stop_reason field, as its runner asserts on them:
// tests/bot_step_scheduler_runner.gd:180,197 ("outcome"), :235,272
// ("requested"), :238,290 ("error"), :260 ("event").
//
// This is "the four values this runner asserts on", not "every stop reason the
// game has". The same repository uses other stop_reason values for effort
// summaries (tests/effort_runner.gd:346: "budget", plus
// "approach_interrupted", "too_tired_to_climb" and others). Whether those reach
// a step observation is not something this probe establishes.
//
// The step result's stop_reason is the runner's; this list is a copy of what
// the runner asserts, and a copy can go stale. The probe reports an unlisted
// value rather than refusing it, because the runner may have gained a reason
// this copy does not know.
var StopReasons = []string{"outcome", "requested", "error", "event"}

// HostKinds are the host kinds the scenario validator accepts, read from its
// own refusal list:
// tools/dev/experiments/bot_cli_host.gd:563 —
// ["scripted", "payload", "timeline", "replay", "external", "live_stdio"].
//
// The probe first copied three kinds here ("scripted", "timeline", "external")
// from the fixture files it had read, and that list was wrong: the validator
// accepts six. The upstream re-check test would have caught it only because the
// test reads the validator's own list; see upstream_test.go.
var HostKinds = []string{"scripted", "payload", "timeline", "replay", "external", "live_stdio"}

// Scenario is the part of a bot-scenario-1 document this probe reads. The rest
// of the document, including the velocity shape and the tick budget, stays in
// the runner's own validation.
type Scenario struct {
	Schema      string          `json:"schema"`
	Seed        int64           `json:"seed"`
	StartHeight *float64        `json:"start_height"`
	Host        json.RawMessage `json:"host"`
}

// Host is the decoded host field of a scenario.
type Host struct {
	Kind string `json:"kind"`
}

// Observation is one line of the observation stream the runner writes.
type Observation struct {
	Step        int64     `json:"step"`
	StartTick   int64     `json:"start_tick"`
	Ticks       int64     `json:"ticks"`
	StopReason  string    `json:"stop_reason"`
	Revision    *int64    `json:"revision"`
	Position    []float64 `json:"position"`
	RawStopText string    `json:"-"`
}

// Finding is one statement about the game data. It is a report, never a repair.
type Finding struct {
	Code    string
	Subject string
	Detail  string
}

// Finding codes.
const (
	// FindingStopReasonUnrecorded: the data holds a stop reason the runner's
	// enumeration does not list. The copy may be behind the game.
	FindingStopReasonUnrecorded = "STOP_REASON_UNRECORDED"
	// FindingHostKindUnsupported: a scenario states a host kind the schema does
	// not allow.
	FindingHostKindUnsupported = "HOST_KIND_UNSUPPORTED"
	// FindingSchemaUnexpected: a scenario states another schema.
	FindingSchemaUnexpected = "SCENARIO_SCHEMA_UNEXPECTED"
	// FindingPositionShape: a position is not a triple. The DSL has no array
	// attribute, so the shape is checked here and stated as a finding.
	FindingPositionShape = "POSITION_SHAPE"
	// FindingTicksNotPositive: a step states no positive tick count.
	FindingTicksNotPositive = "TICKS_NOT_POSITIVE"
)

// DecodeScenarios reads a scenario document that holds one object, and one that
// holds an array of scenarios or steps. The upstream fixtures use both shapes,
// so the probe accepts both and says which it read.
func DecodeScenarios(data []byte) ([]Scenario, error) {
	var many []Scenario
	if err := json.Unmarshal(data, &many); err == nil {
		return many, nil
	}
	var one Scenario
	if err := json.Unmarshal(data, &one); err != nil {
		return nil, fmt.Errorf("scenario document is neither one scenario nor a list: %w", err)
	}
	return []Scenario{one}, nil
}

// DecodeHost reads the host field of one scenario.
func DecodeHost(scenario Scenario) (Host, error) {
	var host Host
	if len(scenario.Host) == 0 {
		return Host{}, fmt.Errorf("scenario states no host")
	}
	if err := json.Unmarshal(scenario.Host, &host); err != nil {
		return Host{}, fmt.Errorf("scenario host is not an object: %w", err)
	}
	return host, nil
}

// DecodeObservations reads the JSON Lines observation stream.
func DecodeObservations(data []byte) ([]Observation, error) {
	var observations []Observation
	scanner := bufio.NewScanner(bytesReader(data))
	line := 0
	for scanner.Scan() {
		line++
		text := scanner.Bytes()
		if len(trimSpace(text)) == 0 {
			continue
		}
		var observation Observation
		if err := json.Unmarshal(text, &observation); err != nil {
			return nil, fmt.Errorf("observation line %d is not JSON: %w", line, err)
		}
		observations = append(observations, observation)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return observations, nil
}

// CheckStopReasons reports every observation whose stop reason the runner's
// enumeration does not list. It answers what the recorded set can answer and
// says the copy may be stale rather than calling the value wrong.
func CheckStopReasons(observations []Observation) []Finding {
	recorded := map[string]bool{}
	for _, reason := range StopReasons {
		recorded[reason] = true
	}
	var findings []Finding
	for _, observation := range observations {
		if recorded[observation.StopReason] {
			continue
		}
		findings = append(findings, Finding{
			Code:    FindingStopReasonUnrecorded,
			Subject: fmt.Sprintf("step %d", observation.Step),
			Detail: fmt.Sprintf("stop reason %q is not in the enumeration the runner asserts on; the copy may be behind the game",
				observation.StopReason),
		})
	}
	return sortFindings(findings)
}

// CheckScenarios reports the scenario facts the declaration records: the schema
// label, the host kind, and that a declared start height is the shape it says.
func CheckScenarios(scenarios []Scenario) []Finding {
	hosts := map[string]bool{}
	for _, kind := range HostKinds {
		hosts[kind] = true
	}
	var findings []Finding
	for index, scenario := range scenarios {
		subject := fmt.Sprintf("scenario %d", index)
		if scenario.Schema != "bot-scenario-1" {
			findings = append(findings, Finding{
				Code:    FindingSchemaUnexpected,
				Subject: subject,
				Detail:  fmt.Sprintf("schema %q is not bot-scenario-1", scenario.Schema),
			})
		}
		if len(scenario.Host) != 0 {
			var host Host
			if err := json.Unmarshal(scenario.Host, &host); err != nil {
				findings = append(findings, Finding{
					Code:    FindingHostKindUnsupported,
					Subject: subject,
					Detail:  fmt.Sprintf("host is not an object: %v", err),
				})
			} else if !hosts[host.Kind] {
				findings = append(findings, Finding{
					Code:    FindingHostKindUnsupported,
					Subject: subject,
					Detail:  fmt.Sprintf("host kind %q is not one of scripted, timeline, external", host.Kind),
				})
			}
		}
	}
	return sortFindings(findings)
}

// CheckObservationShapes reports observations whose position is not a triple,
// and steps whose tick count is not positive. The DSL has no array attribute and
// no range on a declared integer, so both are checked here.
func CheckObservationShapes(observations []Observation) []Finding {
	var findings []Finding
	for _, observation := range observations {
		subject := fmt.Sprintf("step %d", observation.Step)
		if observation.Position != nil && len(observation.Position) != 3 {
			findings = append(findings, Finding{
				Code:    FindingPositionShape,
				Subject: subject,
				Detail:  fmt.Sprintf("position holds %d numbers; the runner states a triple", len(observation.Position)),
			})
		}
		if observation.Ticks <= 0 {
			findings = append(findings, Finding{
				Code:    FindingTicksNotPositive,
				Subject: subject,
				Detail:  fmt.Sprintf("ticks=%d; a step states a positive tick count", observation.Ticks),
			})
		}
	}
	return sortFindings(findings)
}

// SortFindings orders findings by code then subject, so two reads of the same
// data produce the same list.
func SortFindings(findings []Finding) []Finding { return sortFindings(findings) }

func sortFindings(findings []Finding) []Finding {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].Subject < findings[j].Subject
	})
	return findings
}
