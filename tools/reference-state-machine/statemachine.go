// Package statemachine is the read-only reference for the state/event
// family's operation (DSF-10 of the facet catalog). It validates a declared
// event sequence against a declared state machine, and names every refused
// transition instead of guessing.
//
// The declared transitions are the only allowed moves: an event the machine
// does not declare for the current state is refused, not routed somewhere
// plausible. The final state is reported so a reader can see where the walk
// ended; a refused walk is not silently truncated.
package statemachine

import (
	"fmt"
	"sort"
)

// Machine is the declared state machine: states, events, and transitions.
// The transition is the only rule that decides where an event goes.
type Machine struct {
	States      []string     `json:"states"`
	Events      []string     `json:"events"`
	Transitions []Transition `json:"transitions"`
	Initial     string       `json:"initial"`
}

// Transition is one declared move: event e in state from goes to state to.
type Transition struct {
	Event string `json:"event"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// Step is one walked event with the state it produced.
type Step struct {
	Index int    `json:"index"`
	Event string `json:"event"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// Refusal is one refused event with the reason. The code set is closed so a
// reader can count refusal types.
type Refusal struct {
	Index  int    `json:"index"`
	Event  string `json:"event"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// Refusal codes. The set is closed.
const (
	RefusalUnknownEvent         = "UNKNOWN_EVENT"
	RefusalUndeclaredTransition = "UNDECLARED_TRANSITION"
	RefusalUnknownFromState     = "UNKNOWN_FROM_STATE"
)

// Walk is the result of validating one event sequence against the machine.
// Steps are the accepted moves in order; Refusals name every event the
// declaration does not allow at its position. Final is the state the walk
// ended in.
type Walk struct {
	Steps    []Step    `json:"steps"`
	Refusals []Refusal `json:"refusals,omitempty"`
	Final    string    `json:"final"`
	Total    int       `json:"totalEvents"`
	Accepted int       `json:"acceptedEvents"`
	Refused  int       `json:"refusedEvents"`
}

// WalkEvents validates the declared event sequence against the machine. The
// walk continues past refusals (the refusal is recorded, the event does not
// move the state), so the caller sees every problem in one pass.
func WalkEvents(m Machine, events []string) Walk {
	declared := map[string]map[string]string{} // event -> from -> to
	declaredEvents := map[string]bool{}
	declaredStates := map[string]bool{}
	for _, t := range m.Transitions {
		if declared[t.Event] == nil {
			declared[t.Event] = map[string]string{}
		}
		declared[t.Event][t.From] = t.To
		declaredEvents[t.Event] = true
		declaredStates[t.From] = true
		declaredStates[t.To] = true
	}

	walk := Walk{Total: len(events), Final: m.Initial}
	current := m.Initial
	for i, ev := range events {
		if !declaredEvents[ev] {
			walk.Refusals = append(walk.Refusals, Refusal{
				Index: i, Event: ev, Code: RefusalUnknownEvent,
				Detail: fmt.Sprintf("event %q is not declared in the machine", ev),
			})
			continue
		}
		to, ok := declared[ev][current]
		if !ok {
			walk.Refusals = append(walk.Refusals, Refusal{
				Index: i, Event: ev, Code: RefusalUndeclaredTransition,
				Detail: fmt.Sprintf("state %q declares no %q transition", current, ev),
			})
			continue
		}
		if !declaredStates[current] {
			walk.Refusals = append(walk.Refusals, Refusal{
				Index: i, Event: ev, Code: RefusalUnknownFromState,
				Detail: fmt.Sprintf("state %q is not declared in the machine", current),
			})
			continue
		}
		walk.Steps = append(walk.Steps, Step{Index: i, Event: ev, From: current, To: to})
		current = to
	}
	walk.Final = current
	walk.Accepted = len(walk.Steps)
	walk.Refused = len(walk.Refusals)
	return walk
}

// SortedStates returns the machine's declared states in canonical order for
// deterministic reports.
func SortedStates(m Machine) []string {
	states := make([]string, len(m.States))
	copy(states, m.States)
	sort.Strings(states)
	return states
}
