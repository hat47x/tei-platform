package operations

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
)

// DialogueSessionSchemaVersion identifies the state of one conversation with one
// operation. It is the last step a speech channel needs: it holds the values
// collected so far, refuses a value the contract does not accept, and hands over
// the exact CLI inputs once every slot is answered.
//
// The session is a value, not a service. It holds no authority, opens no
// connection, and does not run the operation: `Inputs` is what the caller passes
// to the existing command route.
const DialogueSessionSchemaVersion = "tei.operations.dialogue-session/v0"

// DialogueSession is one conversation in progress.
type DialogueSession struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Operation     string `json:"operation"`
	Channel       string `json:"channel"`
	// ReadPreconditions are the displayed-read inputs the channel takes from the
	// row the caller read (read-version/read-state). They are carried here so a
	// session's caller sees the same API reservation without reopening the form;
	// they are not slots the dialogue can answer, and Complete does not count
	// them as answers.
	ReadPreconditions []ReadPrecondition `json:"readPreconditions,omitempty"`
	// Filled maps a slot name to the value collected for it. A slot that is not
	// present has not been answered.
	Filled map[string]string `json:"filled"`
	// Remaining names the slots still to answer, in the plan's order.
	Remaining []string `json:"remaining"`
	// Next is the turn to take now, or absent when the plan is complete.
	Next *DialogueTurn `json:"next,omitempty"`
	// Inputs is what the caller passes to the existing command route once every
	// slot is answered. It is keyed by the name that route accepts: the
	// capability's parameter name when the contract declares one, else the slot
	// name. It is absent until the conversation is complete, because a partial
	// set is not an executable request.
	Inputs map[string]string `json:"inputs,omitempty"`
	// ParameterNames is the SAME mapping the channel derived: slot name →
	// capability parameter name, for the pairs whose names differ. A caller
	// that sees Inputs keyed by a parameter name can explain why the slot it
	// asked for carried a different name, without deriving the channel again.
	// It is absent when every name agrees, which is the common case.
	ParameterNames map[string]string `json:"parameterNames,omitempty"`
	// AuthorityLimits states that the session does not execute.
	AuthorityLimits []string `json:"authorityLimits"`

	// The derivation the session works from. They are unexported because they
	// are the same values the channel and the plan already publish; carrying
	// them here keeps the session a pure function of them.
	kind           string
	outcomes       []DialogueOutcome
	slots          []DialogueSlot
	parameterNames map[string]string
	plan           DialogueTurnPlan
}

var dialogueSessionAuthorityLimits = []string{
	"dialogue-session-is-derived-from-the-dialogue-channel",
	"dialogue-session-is-not-execution-authority",
	"inputs-are-what-the-existing-command-route-accepts-not-a-new-route",
	"a-refused-value-is-not-kept-in-the-session",
	"complete-means-the-channel-slots-are-answered-not-that-the-readPreconditions-were-supplied",
}

// StartDialogueSession begins a conversation for one channel of one operation.
// A channel the read model marks unsupported is an error: a conversation would
// collect values for something that cannot be sent.
func StartDialogueSession(world ir.World, applicationID, operationID core.CanonicalID, channelName string) (DialogueSession, error) {
	channel, err := BuildDialogueChannel(world, applicationID, operationID)
	if err != nil {
		return DialogueSession{}, err
	}
	plan, err := BuildDialogueTurnPlan(world, applicationID, operationID, channelName)
	if err != nil {
		return DialogueSession{}, err
	}
	out := DialogueSession{
		SchemaVersion:     DialogueSessionSchemaVersion,
		Effect:            dialogueChannelEffectRO,
		Operation:         channel.Operation,
		Channel:           channelName,
		ReadPreconditions: append([]ReadPrecondition(nil), channel.ReadPreconditions...),
		Filled:            map[string]string{},
		AuthorityLimits:   append([]string(nil), dialogueSessionAuthorityLimits...),
	}
	// The parameter map is carried with the channel so a caller does not have to
	// look it up again; the session applies it when it emits Inputs, and
	// publishes it so a caller can explain the name pairs it sees.
	out.kind = channel.Kind
	out.outcomes = append([]DialogueOutcome(nil), channel.Outcomes...)
	out.parameterNames = channel.ParameterNames
	out.ParameterNames = channel.ParameterNames
	out.slots = askedDialogueSlots(channel.Slots)
	out.plan = plan
	out.refresh()
	return out, nil
}

// Answer records one raw value for one slot. The value is checked against the
// slot's declaration; a refused value is NOT kept, so a caller that ignores
// Accepted cannot accidentally run with it.
func (s *DialogueSession) Answer(slotName, raw string) (DialogueBinding, error) {
	if s.plan.Turns == nil && len(s.slots) == 0 {
		return DialogueBinding{}, fmt.Errorf("the session is not started")
	}
	channel := DialogueChannel{Operation: s.Operation, Slots: s.slots, ParameterNames: s.parameterNames}
	binding, err := BuildDialogueBinding(channel, slotName, raw)
	if err != nil {
		return DialogueBinding{}, err
	}
	if !binding.Accepted {
		return binding, nil
	}
	// A slot answered twice is refused rather than overwritten: a conversation
	// that silently replaces an answer loses the value the person first gave.
	if _, exists := s.Filled[binding.Slot]; exists {
		return DialogueBinding{
			SchemaVersion: DialogueBindingSchemaVersion,
			Effect:        dialogueChannelEffectRO,
			Slot:          binding.Slot,
			Reason:        "the slot was already answered; start a new session to change it",
		}, nil
	}
	if s.Filled == nil {
		s.Filled = map[string]string{}
	}
	s.Filled[binding.Slot] = raw
	s.refresh()
	return binding, nil
}

// Complete reports whether every channel slot has been answered. It does not
// report that the displayed-read ReadPreconditions were supplied: those values
// are separate from the dialogue answers and a request without them is still
// refused. A caller must read ReadPreconditions as well as Complete.
func (s DialogueSession) Complete() bool {
	return len(s.Remaining) == 0
}

// refresh recomputes Remaining, Next and Inputs from the answers so far.
func (s *DialogueSession) refresh() {
	names := make([]string, 0, len(s.slots))
	for _, slot := range s.slots {
		names = append(names, slot.Name)
	}
	sort.Strings(names)
	remaining := make([]string, 0, len(names))
	for _, name := range names {
		if _, answered := s.Filled[name]; !answered {
			remaining = append(remaining, name)
		}
	}
	s.Remaining = remaining
	if len(remaining) > 0 {
		// The next turn is the first unanswered slot's ask turn, taken from the
		// plan so the session and the plan cannot disagree about what to ask.
		s.Inputs = nil
		next := s.planAskTurn(remaining[0])
		s.Next = &next
		return
	}
	// Every slot is answered: emit the names the command route accepts.
	inputs := map[string]string{}
	for _, name := range names {
		target := name
		if parameter, ok := s.parameterNames[name]; ok {
			target = parameter
		}
		inputs[target] = s.Filled[name]
	}
	s.Inputs = inputs
	// An operation with no slot (a list) is ready as soon as it starts. A
	// confirmation turn would ask about input that was never given, which reads
	// as nonsense to a listener and invents a premise the contract lacks.
	if len(names) == 0 {
		s.Next = nil
		return
	}
	confirm := DialogueTurn{
		ID:     "confirm",
		Kind:   dialogueTurnConfirm,
		Prompt: dialogueConfirmationPrompt(s.planKind(), s.outcomes),
		Why:    "every slot is answered; the caller confirms before the existing route runs",
	}
	s.Next = &confirm
}

// planKind is the operation kind the plan was built for.
func (s DialogueSession) planKind() string { return s.kind }

// CommandLine renders the inputs as the argv a caller passes to the existing
// command route, in a stable order. It is text for a person to read, not a
// process to run.
func (s DialogueSession) CommandLine() string {
	if len(s.Inputs) == 0 {
		return ""
	}
	names := make([]string, 0, len(s.Inputs))
	for name := range s.Inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, "-input "+name+"="+s.Inputs[name])
	}
	return strings.Join(parts, " ")
}

// planAskTurn returns the ask turn for one slot from the plan, so the session
// asks in the same words the plan published.
func (s DialogueSession) planAskTurn(slot string) DialogueTurn {
	for _, turn := range s.plan.Turns {
		if turn.Kind == dialogueTurnAsk && turn.Slot == slot {
			return turn
		}
	}
	// A slot with no ask turn should not happen: the plan asks every slot. If it
	// does, name the slot rather than returning an empty prompt.
	return DialogueTurn{
		ID:     "ask:" + slot,
		Kind:   dialogueTurnAsk,
		Slot:   slot,
		Prompt: slot + " を入力する",
		Why:    "the plan published no ask turn for this slot",
	}
}

// Report returns what a channel may say after the existing route ran the
// operation and answered with the named outcome. The words are the contract's
// confirmed outcomes: a channel that reported a result the contract does not
// declare would be inventing a completion nobody agreed to.
//
// This does not run the operation and does not judge which outcome actually
// happened — the existing command route answers that. It only supplies the
// words, so every channel reports the same business result in the same words
// the contract declared.
func (s DialogueSession) Report(outcomeName string) (DialogueOutcome, error) {
	for _, outcome := range s.outcomes {
		if outcome.Outcome == outcomeName {
			return outcome, nil
		}
	}
	known := make([]string, 0, len(s.outcomes))
	for _, outcome := range s.outcomes {
		known = append(known, outcome.Outcome)
	}
	return DialogueOutcome{}, fmt.Errorf(
		"outcome %q is not one the contract declares for %s; the declared outcomes are %s",
		outcomeName, s.Operation, strings.Join(known, ", "))
}
