package operations

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
)

// DialogueTurnPlanSchemaVersion identifies the ordered turn plan derived from
// one dialogue channel. It is the part of a conversation that is a consequence
// of the contract: which value is asked for, in which order, when to confirm,
// and what to report. Speech recognition and intent classification are not
// here; they supply raw text for one slot at a time.
const DialogueTurnPlanSchemaVersion = "tei.operations.dialogue-turn-plan/v0"

// DialogueTurnPlan is the deterministic script a channel follows for one
// operation. Two derivations of the same channel produce the same plan.
type DialogueTurnPlan struct {
	SchemaVersion   string         `json:"schemaVersion"`
	Effect          string         `json:"effect"`
	Operation       string         `json:"operation"`
	Channel         string         `json:"channel"`
	Turns           []DialogueTurn `json:"turns"`
	AuthorityLimits []string       `json:"authorityLimits"`
}

// DialogueTurn is one step of the plan. Kind is "ask", "confirm" or "report".
// An ask turn names exactly one slot, so a channel asks for one value at a
// time and a partial answer is never read as a complete one.
type DialogueTurn struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Slot   string `json:"slot,omitempty"`
	Prompt string `json:"prompt"`
	// Why says where the turn comes from: the contract, or the channel's order.
	Why string `json:"why"`
}

// DialogueTurnKind values are the closed set of turns a plan uses. A plan has
// no turn that runs the operation: execution is the existing command route, and
// the plan stops at the confirmed input.
const (
	dialogueTurnAsk     = "ask"
	dialogueTurnConfirm = "confirm"
	dialogueTurnReport  = "report"
)

var dialogueTurnPlanAuthorityLimits = []string{
	"turn-plan-is-derived-from-the-dialogue-channel",
	"turn-plan-is-not-execution-authority",
	"the-plan-stops-at-confirmed-input-and-does-not-run-the-operation",
	"a-refused-value-is-not-coerced-into-a-slot",
}

// BuildDialogueTurnPlan derives the ordered turns for one channel of one
// operation. Only channels the channel read model marks as derived get a plan;
// an unsupported channel is an error, because a plan would tell a conversation
// to collect inputs for something that cannot be sent.
func BuildDialogueTurnPlan(world ir.World, applicationID, operationID core.CanonicalID, channelName string) (DialogueTurnPlan, error) {
	channel, err := BuildDialogueChannel(world, applicationID, operationID)
	if err != nil {
		return DialogueTurnPlan{}, err
	}
	var chosen *ChannelProjection
	for i := range channel.Projections {
		if channel.Projections[i].Channel == channelName {
			chosen = &channel.Projections[i]
			break
		}
	}
	if chosen == nil {
		return DialogueTurnPlan{}, fmt.Errorf("operation %s has no channel %q; the channels are %s",
			operationID, channelName, strings.Join(dialogueChannelNames(channel), ", "))
	}
	if chosen.Support != dialogueChannelDerived {
		return DialogueTurnPlan{}, fmt.Errorf("channel %q cannot drive %s: %s", channelName, operationID, chosen.Reason)
	}

	out := DialogueTurnPlan{
		SchemaVersion:   DialogueTurnPlanSchemaVersion,
		Effect:          dialogueChannelEffectRO,
		Operation:       channel.Operation,
		Channel:         channelName,
		AuthorityLimits: append([]string(nil), dialogueTurnPlanAuthorityLimits...),
	}
	// Asking is one slot per turn, in the channel's slot order. An optional slot
	// is asked too: "no value" is an answer, and a channel that skipped it would
	// make the caller's silence mean "not given" without saying so.
	for _, slot := range dialogueSlotsFor(channel, channelName) {
		out.Turns = append(out.Turns, DialogueTurn{
			ID:     "ask:" + slot.Name,
			Kind:   dialogueTurnAsk,
			Slot:   slot.Name,
			Prompt: slot.Prompt,
			Why:    "the contract declares this slot" + dialogueSlotWhy(slot),
		})
	}
	// An operation with no slot (a list) has nothing to confirm: a confirmation
	// turn would ask about input that was never given.
	if len(channel.Slots) > 0 {
		out.Turns = append(out.Turns, DialogueTurn{
			ID:     "confirm",
			Kind:   dialogueTurnConfirm,
			Prompt: dialogueConfirmationPrompt(channel.Kind, channel.Outcomes),
			Why:    dialogueConfirmationWhy(channel.Kind),
		})
	}
	for _, outcome := range channel.Outcomes {
		out.Turns = append(out.Turns, DialogueTurn{
			ID:     "report:" + outcome.Outcome,
			Kind:   dialogueTurnReport,
			Prompt: outcome.Message,
			Why:    "the contract declares this confirmed outcome",
		})
	}
	return out, nil
}

// dialogueSlotsFor returns the slots a channel actually asks for. A deferred
// slot is supplied from the screen, so the conversation asks for it too: the
// channel must be able to say where the value came from.
func dialogueSlotsFor(channel DialogueChannel, channelName string) []DialogueSlot {
	_ = channelName
	return askedDialogueSlots(channel.Slots)
}

// askedDialogueSlots leaves out a value the caller cannot supply, such as a
// server-fixed transition state. A key is read-only because an update does not
// change it, but the caller still has to say which row is meant.
func askedDialogueSlots(slots []DialogueSlot) []DialogueSlot {
	var out []DialogueSlot
	for _, slot := range slots {
		if !slot.ReadOnly || slot.Key || slot.Role != "" {
			out = append(out, slot)
		}
	}
	return out
}

func dialogueSlotWhy(slot DialogueSlot) string {
	switch {
	case slot.Role == dialogueChannelDetail:
		return "; it is a row set, so the value is supplied from the screen"
	case slot.Role == dialogueChannelDigest:
		return "; it is an opaque digest, so the value is supplied from the screen"
	case slot.Key:
		return "; it identifies the row"
	case slot.FixedValue != "":
		return "; the server binds this value from the transition declaration"
	case slot.ReadOnly:
		return "; the contract does not offer it as editable input"
	default:
		return ""
	}
}

// dialogueConfirmationPrompt is what the channel says before the input is
// handed on. A write is confirmed before it is sent, because a wrong value
// changes a business record. A read is confirmed as the question it asks,
// because the input only selects what is shown.
func dialogueConfirmationPrompt(kind string, outcomes []DialogueOutcome) string {
	if isWriteKind(kind) {
		if len(outcomes) == 1 {
			return outcomes[0].Confirmation
		}
		return "入力した内容で実行します。よろしいですか"
	}
	return "入力した条件で読み取ります。よろしいですか"
}

// dialogueConfirmationWhy says why that confirmation turn exists.
func dialogueConfirmationWhy(kind string) string {
	if isWriteKind(kind) {
		return "a write is confirmed before it is sent, because a wrong value changes a business record"
	}
	return "a read is confirmed as the question it asks, because the input only selects what is shown"
}

func dialogueChannelNames(channel DialogueChannel) []string {
	out := make([]string, 0, len(channel.Projections))
	for _, projection := range channel.Projections {
		out = append(out, projection.Channel)
	}
	return out
}

// NextDialogueTurn returns the first turn the conversation has not taken yet.
// Filled names the slots whose value is already known. A name that is not a slot
// of this plan is an error rather than being ignored: a conversation that keeps
// an answer nobody asked for has bound it to the wrong thing.
func NextDialogueTurn(plan DialogueTurnPlan, filled []string) (DialogueTurn, error) {
	slots := map[string]bool{}
	for _, turn := range plan.Turns {
		if turn.Kind == dialogueTurnAsk && turn.Slot != "" {
			slots[turn.Slot] = true
		}
	}
	answered := map[string]bool{}
	for _, name := range filled {
		if !slots[name] {
			return DialogueTurn{}, fmt.Errorf("%q is not a slot of this plan; its slots are %s",
				name, strings.Join(dialoguePlanSlots(plan), ", "))
		}
		if answered[name] {
			return DialogueTurn{}, fmt.Errorf("slot %q was answered more than once", name)
		}
		answered[name] = true
	}
	for _, turn := range plan.Turns {
		if turn.Kind == dialogueTurnAsk && answered[turn.Slot] {
			continue
		}
		if turn.Kind == dialogueTurnReport && len(answered) < len(slots) {
			continue
		}
		return turn, nil
	}
	return DialogueTurn{}, fmt.Errorf("every turn of %s has been taken", plan.Operation)
}

func dialoguePlanSlots(plan DialogueTurnPlan) []string {
	var out []string
	for _, turn := range plan.Turns {
		if turn.Kind == dialogueTurnAsk && turn.Slot != "" {
			out = append(out, turn.Slot)
		}
	}
	return out
}

// DialogueBindingSchemaVersion identifies the result of binding one raw value to
// one slot.
const DialogueBindingSchemaVersion = "tei.operations.dialogue-binding/v0"

// DialogueBinding is what a channel learned from one raw value. It is not an
// execution input: a channel that binds a value has only established that the
// value can be the slot's value, and the errand still runs through the existing
// command route.
type DialogueBinding struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Slot          string `json:"slot"`
	Accepted      bool   `json:"accepted"`
	Reason        string `json:"reason,omitempty"`
}

// BindDialogueValue checks one raw value against one slot's declaration. It is
// deliberately strict: a value the declaration does not accept is refused with
// a reason, and is never coerced into the slot. The check covers the declared
// value set and the primitive spellings a channel can hear; it does not claim
// the value is semantically valid for the business rule, which the operation
// contract's rules decide at read or write time.
func BuildDialogueBinding(channel DialogueChannel, slotName, raw string) (DialogueBinding, error) {
	var slot *DialogueSlot
	for i := range channel.Slots {
		if channel.Slots[i].Name == slotName {
			slot = &channel.Slots[i]
			break
		}
	}
	if slot == nil {
		names := make([]string, 0, len(channel.Slots))
		for _, candidate := range channel.Slots {
			names = append(names, candidate.Name)
		}
		return DialogueBinding{}, fmt.Errorf("%q is not a slot of %s; the slots are %s",
			slotName, channel.Operation, strings.Join(names, ", "))
	}
	out := DialogueBinding{
		SchemaVersion: DialogueBindingSchemaVersion,
		Effect:        dialogueChannelEffectRO,
		Slot:          slot.Name,
	}
	// A row set and an opaque digest are supplied from the screen, not spoken.
	if slot.Role == dialogueChannelDetail || slot.Role == dialogueChannelDigest {
		out.Reason = "this slot is supplied from the screen, not from a spoken value"
		return out, nil
	}
	if slot.ReadOnly && !slot.Key {
		out.Reason = "the contract does not offer this slot as editable input"
		return out, nil
	}
	if strings.TrimSpace(raw) == "" {
		if slot.Required {
			out.Reason = "the slot is required and the value is empty"
			return out, nil
		}
		// An empty answer to an optional slot means "no value", which is an
		// answer rather than a refusal.
		out.Accepted = true
		out.Reason = "the slot is optional, so no value was given"
		return out, nil
	}
	if len(slot.Values) > 0 && !dialogueValueDeclared(slot.Values, raw) {
		out.Reason = "the value is not one of the declared values: " + strings.Join(slot.Values, ", ")
		return out, nil
	}
	if reason, ok := dialoguePrimitiveRefusal(slot.Primitive, slot.Type, raw); !ok {
		out.Reason = reason
		return out, nil
	}
	out.Accepted = true
	out.Reason = "the value matches the slot's declaration"
	return out, nil
}

func dialogueValueDeclared(values []string, raw string) bool {
	for _, value := range values {
		if value == raw {
			return true
		}
	}
	return false
}

// dialoguePrimitiveRefusal checks the spellings a channel can hear against the
// primitive the declared type denotes. The primitive arrives already resolved
// by the channel derivation — the same resolution the screen's control and the
// API's schema read — so an alias of a number is checked as a number here
// without a second type table. ok is true when the value is acceptable.
//
// The check falls back to the declared type when no primitive was resolved, so
// a channel a caller assembled by hand keeps the behaviour it declared. A type
// neither names is accepted: an unknown type is not evidence against the value,
// and inventing a grammar for it would refuse valid input.
func dialoguePrimitiveRefusal(primitive, typeRef, raw string) (string, bool) {
	if primitive == "" {
		primitive = typeRef
	}
	switch primitive {
	case "std.integer", "std.decimal", "std.money", "std.number":
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return "the type expects a number", false
		}
		dotSeen, digitSeen := false, false
		for i, r := range trimmed {
			switch {
			case r >= '0' && r <= '9':
				digitSeen = true
			case (r == '-' || r == '+') && i == 0:
			case r == '.' && !dotSeen && primitive != "std.integer":
				dotSeen = true
			default:
				return "the type " + typeRef + " expects a number, not " + raw, false
			}
		}
		if !digitSeen {
			return "the type " + typeRef + " expects a number, not " + raw, false
		}
	case "std.boolean":
		switch strings.ToLower(raw) {
		case "true", "false":
		default:
			return "the type std.boolean expects true or false, not " + raw, false
		}
	}
	return "", true
}
