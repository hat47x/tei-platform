package operations

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/ir"
)

// DialogueIndexSchemaVersion identifies the application-level index of what a
// conversational channel can say. One per-operation channel is not enough to
// boot a voice or natural-language UI: the entry point must learn which
// utterances exist before a person says one, and it must be able to tell an
// ambiguous target from a missing one.
const DialogueIndexSchemaVersion = "tei.operations.dialogue-index/v0"

// DialogueIndex is every derived operation of one application, projected for a
// channel, with the targets that more than one operation names called out.
//
// It is the level above one dialogue channel, the same way the application
// screen is the level above one operation form. It adds no meaning: each entry
// is a channel derived from an operation contract.
type DialogueIndex struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Application   string `json:"application"`
	// Channel is the speech channel this index was built for.
	Channel string `json:"channel"`
	// Entries are the operations this channel can drive, in operation-ID order.
	Entries []DialogueIndexEntry `json:"entries"`
	// AmbiguousTargets names a target that more than one entry names. A caller
	// that matched a person's phrase to a target must ask which operation is
	// meant; it must not pick the first.
	//
	// This is measured, not hypothesised: on
	// reference/model-driven-pattern the roster application gives
	// school.student four operations (list, read, create, update) and
	// school.course three. Exact-utterance collisions were measured at zero,
	// so the ambiguity that actually exists is the target, not the sentence.
	AmbiguousTargets []DialogueTargetAmbiguity `json:"ambiguousTargets"`
	// Unsupported lists operations this channel cannot drive, with the reason
	// the channel read model already states. They are kept so an index never
	// reads as "this application has fewer operations".
	Unsupported     []DialogueIndexGap `json:"unsupported,omitempty"`
	AuthorityLimits []string           `json:"authorityLimits"`
}

// DialogueIndexEntry is one operation as a speech channel sees it.
type DialogueIndexEntry struct {
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	Target    string `json:"target"`
	// Phrase is the channel's canonical way to say this operation. It names the
	// target and the kind of thing being done, so it is unique per operation.
	// Only the speech channels have utterances; for the others Phrase is empty
	// and PhraseDerived is false, so a lookup by phrase cannot match "".
	Phrase        string `json:"phrase"`
	PhraseDerived bool   `json:"phraseDerived"`
	// Slots are the values the phrase asks for.
	Slots []string `json:"slots,omitempty"`
	// ParameterNames maps a slot name to the capability parameter name the CLI
	// accepts, for the pairs whose names differ. Absent means the names agree or
	// the capability declares no command binding. It is carried here as well as
	// on the channel so a caller that booted from this index does not have to
	// derive each channel again to translate a collected value.
	ParameterNames map[string]string `json:"parameterNames,omitempty"`
	// DeferredSlots are supplied from the screen, not by speech.
	DeferredSlots []string `json:"deferredSlots,omitempty"`
	// Route and Method carry the http-api transport the operation's interaction
	// command declares (U13). They sit on http-api entries only and are absent
	// when no binding declares them: an empty string would read as a route.
	// The values are the ones `tei operation-api` publishes in paths and the
	// channel projection carries, so the three derivations agree on where a
	// caller goes.
	Route  string `json:"route,omitempty"`
	Method string `json:"method,omitempty"`
	// Origin and OverriddenBy are copied from the operation surface so an
	// entry says whether a declaration replaced the derived operation and
	// which declaration did so. They are a reading, not execution authority.
	Origin       string `json:"origin"`
	OverriddenBy string `json:"overriddenBy,omitempty"`
}

// DialogueTargetAmbiguity is one target that more than one operation names.
type DialogueTargetAmbiguity struct {
	Target     string   `json:"target"`
	Operations []string `json:"operations"`
	Kinds      []string `json:"kinds"`
	Reason     string   `json:"reason"`
	// ResolvedBy names what a caller may use to disambiguate. It is a fact about
	// the contracts (the operations differ in kind), not a new vocabulary.
	ResolvedBy string `json:"resolvedBy"`
}

// DialogueIndexGap is one operation the channel cannot drive.
type DialogueIndexGap struct {
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	Reason    string `json:"reason"`
}

var dialogueIndexAuthorityLimits = []string{
	"dialogue-index-is-derived-from-the-operation-contracts",
	"dialogue-index-is-not-execution-authority",
	"an-ambiguous-target-means-ask-which-operation-it-does-not-rank-candidates",
	"unsupported-entries-are-listed-so-the-index-is-not-read-as-a-smaller-application",
}

// BuildDialogueIndex derives, for one application and one speech channel, every
// operation the channel can drive and every target more than one of them names.
//
// The index is deterministic: entries are ordered by operation ID and the
// ambiguous targets by target ID, so two derivations of the same World compare
// equal.
func BuildDialogueIndex(world ir.World, applicationID core.CanonicalID, channelName string) (DialogueIndex, error) {
	if !dialogueChannelKnown(channelName) {
		return DialogueIndex{}, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("channel %q is not one of the dialogue channels", channelName),
		}
	}
	// The surface filters silently by application, so an unknown application
	// would otherwise yield an empty, successful index that reads like "no
	// operations". Report the application itself.
	if !applicationExists(world, applicationID) {
		return DialogueIndex{}, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("application %s is not declared, so no dialogue index can be derived", applicationID),
		}
	}

	surface := DeriveOperationSurface(world, string(applicationID))
	out := DialogueIndex{
		SchemaVersion:    DialogueIndexSchemaVersion,
		Effect:           dialogueChannelEffectRO,
		Application:      string(applicationID),
		Channel:          channelName,
		Entries:          []DialogueIndexEntry{},
		AmbiguousTargets: []DialogueTargetAmbiguity{},
		AuthorityLimits:  append([]string(nil), dialogueIndexAuthorityLimits...),
	}

	byTarget := map[string][]DialogueIndexEntry{}
	for _, operation := range surface.Operations {
		channel, err := BuildDialogueChannel(world, applicationID, core.CanonicalID(operation.ID))
		if err != nil {
			// An operation the surface derives but the channel cannot build is a
			// gap in the derivation, not a silent omission: report it with the
			// reason rather than dropping the operation.
			out.Unsupported = append(out.Unsupported, DialogueIndexGap{
				Operation: operation.ID,
				Kind:      operation.Kind,
				Reason:    "the dialogue channel could not be derived: " + err.Error(),
			})
			continue
		}
		projection, ok := dialogueProjectionFor(channel, channelName)
		if !ok {
			out.Unsupported = append(out.Unsupported, DialogueIndexGap{
				Operation: operation.ID,
				Kind:      operation.Kind,
				Reason:    "the channel is not part of this channel read model",
			})
			continue
		}
		if projection.Support != dialogueChannelDerived {
			out.Unsupported = append(out.Unsupported, DialogueIndexGap{
				Operation: operation.ID,
				Kind:      operation.Kind,
				Reason:    projection.Reason,
			})
			continue
		}
		phrase, slots := dialogueUtteranceFor(channel, channelName)
		entry := DialogueIndexEntry{
			Operation:      operation.ID,
			Kind:           operation.Kind,
			Target:         operation.Target,
			Origin:         operation.Origin,
			OverriddenBy:   operation.OverriddenBy,
			Phrase:         phrase,
			PhraseDerived:  phrase != "",
			Slots:          slots,
			ParameterNames: channel.ParameterNames,
			DeferredSlots:  append([]string(nil), projection.DeferredSlots...),
			Route:          projection.Route,
			Method:         projection.Method,
		}
		out.Entries = append(out.Entries, entry)
		byTarget[entry.Target] = append(byTarget[entry.Target], entry)
	}

	sort.Slice(out.Entries, func(i, j int) bool { return out.Entries[i].Operation < out.Entries[j].Operation })
	sort.Slice(out.Unsupported, func(i, j int) bool { return out.Unsupported[i].Operation < out.Unsupported[j].Operation })

	for target, entries := range byTarget {
		if len(entries) < 2 {
			continue
		}
		ids := make([]string, 0, len(entries))
		kinds := make([]string, 0, len(entries))
		for _, entry := range entries {
			ids = append(ids, entry.Operation)
			kinds = append(kinds, entry.Kind)
		}
		sort.Strings(ids)
		sort.Strings(kinds)
		out.AmbiguousTargets = append(out.AmbiguousTargets, DialogueTargetAmbiguity{
			Target:     target,
			Operations: ids,
			Kinds:      kinds,
			Reason:     "more than one derived operation names this target",
			ResolvedBy: "the operation kind (list, read, create, update, save_collection) or the operation ID",
		})
	}
	sort.Slice(out.AmbiguousTargets, func(i, j int) bool {
		return out.AmbiguousTargets[i].Target < out.AmbiguousTargets[j].Target
	})
	return out, nil
}

func dialogueChannelKnown(name string) bool {
	for _, known := range []string{
		dialogueChannelGUIForm, dialogueChannelCLI, dialogueChannelHTTPAPI,
		dialogueChannelNatural, dialogueChannelVoice,
	} {
		if name == known {
			return true
		}
	}
	return false
}

func dialogueProjectionFor(channel DialogueChannel, name string) (ChannelProjection, bool) {
	for _, projection := range channel.Projections {
		if projection.Channel == name {
			return projection, true
		}
	}
	return ChannelProjection{}, false
}

// dialogueUtteranceFor returns the phrase and the slots a channel asks for.
func dialogueUtteranceFor(channel DialogueChannel, name string) (string, []string) {
	for _, utterance := range channel.Utterances {
		if utterance.Channel == name {
			return utterance.Template, append([]string(nil), utterance.Slots...)
		}
	}
	return "", nil
}

// applicationExists reports whether an application ID is declared.
func applicationExists(world ir.World, applicationID core.CanonicalID) bool {
	for _, app := range world.Applications {
		if app.ID == applicationID {
			return true
		}
	}
	return false
}
