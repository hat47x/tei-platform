package operations

import (
	"fmt"
	"sort"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// EventEnvelopeSchemaVersion identifies the read-only projection of the events an
// application's patterns declare through hooks.
const EventEnvelopeSchemaVersion = "tei.operations.event-envelope/v0"

// EventEnvelopeTransportNotDerived is the value each event's transport field
// carries today. A hook declares what a step produces and which capability it
// uses; it declares no channel, no endpoint, no media type and no credential, so
// none is invented here.
const EventEnvelopeTransportNotDerived = "not-derived"

// EventEnvelopeSurface is what an application's declared hooks say about the
// events its patterns produce.
//
// It is the read-only counterpart of the API documents: `operation-api` says what
// an operation takes and answers over a route that is not derived, and this says
// what a pattern's hook produces and which capability runs it, over a channel
// that is likewise not derived.
//
// The value it carries is deliberately narrow. A hook's `produces` names the
// Data or attribute the event carries; the hook's `uses` names the capability
// that runs; `reads` names what it reads to decide. What the event does NOT say
// — who consumes it, over which channel, with which retry rule, and whether it
// was ever delivered — is stated as not-derived, because the declaration does not
// carry it.
type EventEnvelopeSurface struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Application is the application whose patterns are read. It is empty when
	// every application in the World was read.
	Application string `json:"application,omitempty"`
	// ApplicationFound states whether the requested application ID is declared
	// in the Workspace. It is absent when no filter was given. With a filter it
	// is always present: false means the name is not declared, so an empty
	// document reads as "nothing was narrowed to" rather than "this
	// application declares no events here".
	ApplicationFound *bool  `json:"applicationFound,omitempty"`
	WorldFingerprint string `json:"worldFingerprint,omitempty"`
	ModelRevision    string `json:"modelRevision,omitempty"`
	// Events lists one entry per declared hook that produces something. A hook
	// that produces nothing is listed under HooksWithoutOutput instead, so a
	// reader can tell "declares a hook" from "declares an event".
	Events []EventEnvelope `json:"events"`
	// HooksWithoutOutput names hooks that declare no `produces`. They run, but
	// what they carry is not stated by the declaration.
	HooksWithoutOutput []EventHookWithoutOutput `json:"hooksWithoutOutput,omitempty"`
	// PatternsWithoutHook names the patterns that declare no hook at all. It
	// exists for the same reason HooksWithoutOutput does: "this pattern
	// declares no hook" and "this pattern was never examined" are different
	// facts, and only declarations.patterns plus this list tells them apart.
	PatternsWithoutHook []EventPatternWithoutHook `json:"patternsWithoutHook,omitempty"`
	// Declarations counts what was read, so "no events" is distinguishable from
	// "nothing was examined".
	Declarations EventEnvelopeDeclarations `json:"declarations"`
	// AuthorityLimits states what this answer does not grant.
	AuthorityLimits []string `json:"authorityLimits"`
}

// EventEnvelope is one declared event.
type EventEnvelope struct {
	// Pattern names the pattern that declares the hook. An event is declared by
	// a pattern, not by a capability, so the pattern is part of its identity.
	Pattern core.CanonicalID `json:"pattern"`
	// Hook names the hook within the pattern. A pattern may declare more than
	// one hook, so the pair identifies the event.
	Hook string `json:"hook"`
	// Phase is the declared phase ("before" / "after" / whatever the
	// declaration says). It is copied verbatim.
	Phase string `json:"phase"`
	// Scope is the unit the hook decides for. An empty value means the
	// pattern's own unit, which the declaration says rather than assuming.
	Scope string `json:"scope,omitempty"`
	// Produces names what the event carries: the Data or attribute the hook
	// declares it produces.
	Produces []core.CanonicalID `json:"produces"`
	// Uses names the capability the hook runs.
	Uses []core.CanonicalID `json:"uses,omitempty"`
	// Reads names what the hook reads to decide.
	Reads []core.CanonicalID `json:"reads,omitempty"`
	// Failure is the declared failure handling, copied verbatim.
	Failure string `json:"failure,omitempty"`
	// Transport states that no channel is derived, with the reason.
	Transport EventEnvelopeTransport `json:"transport"`
	// Unresolved names what could not be resolved for this event.
	Unresolved []EventEnvelopeGap `json:"unresolved,omitempty"`
}

// EventEnvelopeTransport states the delivery behaviour TEI does not declare.
type EventEnvelopeTransport struct {
	Channel       string `json:"channel"`
	Destination   string `json:"destination"`
	MessageFormat string `json:"messageFormat"`
	Delivery      string `json:"delivery"`
	Reason        string `json:"reason"`
}

// EventHookWithoutOutput names a hook that declares no output.
type EventHookWithoutOutput struct {
	Pattern core.CanonicalID `json:"pattern"`
	Hook    string           `json:"hook"`
	Phase   string           `json:"phase"`
}

// EventPatternWithoutHook names one pattern that declared no hook.
//
// The application is part of it because a World may declare the same pattern
// ID under more than one application, and the reader needs to know which.
type EventPatternWithoutHook struct {
	Application string `json:"application"`
	Pattern     string `json:"pattern"`
}

type EventEnvelopeGap = ProjectionGap

// EventEnvelopeDeclarations counts the declarations this projection read.
type EventEnvelopeDeclarations struct {
	Patterns            int `json:"patterns"`
	Hooks               int `json:"hooks"`
	HooksWithOutput     int `json:"hooksWithOutput"`
	HooksWithoutOutput  int `json:"hooksWithoutOutput"`
	PatternsWithoutHook int `json:"patternsWithoutHook"`
}

// EventEnvelopeAuthorityLimits is the fixed set of statements this projection
// makes about its own authority.
func EventEnvelopeAuthorityLimits() []string {
	return []string{
		"event-envelope-is-a-derived-read-only-projection",
		"declared-event-is-not-a-delivered-message",
		"event-transport-is-not-derived-from-a-hook",
		"no-channel-or-credential-is-granted",
		"local-commit-is-not-external-receipt",
	}
}

// DeriveEventEnvelopeSurface projects the events an application's patterns
// declare through their hooks.
//
// An application filter restricts the result to that application's patterns. A
// hook whose `uses` names a capability the World does not declare is reported as
// unresolved rather than dropped: a hook that cannot run is exactly the kind of
// declaration somebody must see.
func DeriveEventEnvelopeSurface(world ir.World, applicationFilter string) EventEnvelopeSurface {
	out := EventEnvelopeSurface{
		SchemaVersion:   EventEnvelopeSchemaVersion,
		Effect:          "read-only",
		Application:     applicationFilter,
		Events:          []EventEnvelope{},
		AuthorityLimits: EventEnvelopeAuthorityLimits(),
	}

	capabilities := semanticCapabilityIndex(world)
	attributes := semanticAttributeIndex(world)
	data := semanticDataIndex(world)

	if applicationFilter != "" {
		found := ApplicationDeclaredInWorld(world, core.CanonicalID(applicationFilter))
		out.ApplicationFound = &found
	}

	applications := append([]application.Application(nil), world.Applications...)
	sort.Slice(applications, func(i, j int) bool { return applications[i].ID < applications[j].ID })

	for _, app := range applications {
		if applicationFilter != "" && string(app.ID) != applicationFilter {
			continue
		}
		patterns := append([]application.Pattern(nil), app.Patterns...)
		sort.Slice(patterns, func(i, j int) bool { return patterns[i].ID < patterns[j].ID })
		for _, pattern := range patterns {
			out.Declarations.Patterns++
			// A pattern declares its hooks inside its interaction block, so a
			// pattern with no interaction declares no hook.
			//
			// A pattern that declares no hook is NAMED rather than skipped
			// silently. Counting the patterns without naming the ones that
			// declared nothing leaves a reader unable to tell "declares no hook"
			// from "was never examined".
			if pattern.Interaction == nil || len(pattern.Interaction.Hooks) == 0 {
				out.Declarations.PatternsWithoutHook++
				out.PatternsWithoutHook = append(out.PatternsWithoutHook, EventPatternWithoutHook{
					Application: string(app.ID),
					Pattern:     string(pattern.ID),
				})
				continue
			}
			hooks := append([]application.Hook(nil), pattern.Interaction.Hooks...)
			// A pattern may declare several hooks; the declaration gives no
			// name for them, so the phase and the order are what distinguish
			// them. Naming by phase keeps the answer deterministic.
			sort.SliceStable(hooks, func(i, j int) bool { return hooks[i].Phase < hooks[j].Phase })
			for index, hook := range hooks {
				out.Declarations.Hooks++
				name := hookName(hook, index)
				if len(hook.Produces) == 0 {
					out.Declarations.HooksWithoutOutput++
					out.HooksWithoutOutput = append(out.HooksWithoutOutput, EventHookWithoutOutput{
						Pattern: pattern.ID,
						Hook:    name,
						Phase:   hook.Phase,
					})
					continue
				}
				out.Declarations.HooksWithOutput++
				event := EventEnvelope{
					Pattern:  pattern.ID,
					Hook:     name,
					Phase:    hook.Phase,
					Scope:    hook.Scope,
					Produces: append([]core.CanonicalID(nil), hook.Produces...),
					Uses:     append([]core.CanonicalID(nil), hook.Uses...),
					Reads:    append([]core.CanonicalID(nil), hook.Reads...),
					Failure:  hook.Failure,
					Transport: EventEnvelopeTransport{
						Channel:       EventEnvelopeTransportNotDerived,
						Destination:   EventEnvelopeTransportNotDerived,
						MessageFormat: EventEnvelopeTransportNotDerived,
						Delivery:      EventEnvelopeTransportNotDerived,
						Reason:        "a hook declares what a step produces and which capability runs it; it declares no channel, endpoint, media type or credential, so none is derived",
					},
				}
				for _, capability := range event.Uses {
					if _, ok := capabilities[capability]; !ok {
						event.Unresolved = append(event.Unresolved, EventEnvelopeGap{
							Subject: string(pattern.ID) + "/" + name,
							Reason:  "unknown-capability",
							Detail:  "the hook uses capability " + string(capability) + ", which the World does not declare",
						})
					}
				}
				for _, produced := range event.Produces {
					if _, ok := data[produced]; ok {
						continue
					}
					if _, ok := attributes[produced]; ok {
						continue
					}
					event.Unresolved = append(event.Unresolved, EventEnvelopeGap{
						Subject: string(pattern.ID) + "/" + name,
						Reason:  "unknown-produced",
						Detail:  "the hook declares it produces " + string(produced) + ", which the World declares as neither Data nor attribute",
					})
				}
				// The hook's `reads` is resolved the same way `uses` and
				// `produces` are. A hook that reads an attribute nobody declares
				// would otherwise project as a clean event, which is the silent
				// pass the other two checks exist to prevent.
				for _, read := range event.Reads {
					if _, ok := data[read]; ok {
						continue
					}
					if _, ok := attributes[read]; ok {
						continue
					}
					event.Unresolved = append(event.Unresolved, EventEnvelopeGap{
						Subject: string(pattern.ID) + "/" + name,
						Reason:  "unknown-read",
						Detail:  "the hook declares it reads " + string(read) + ", which the World declares as neither Data nor attribute",
					})
				}
				out.Events = append(out.Events, event)
			}
		}
	}

	sort.Slice(out.Events, func(i, j int) bool {
		if out.Events[i].Pattern != out.Events[j].Pattern {
			return out.Events[i].Pattern < out.Events[j].Pattern
		}
		return out.Events[i].Hook < out.Events[j].Hook
	})
	sort.Slice(out.HooksWithoutOutput, func(i, j int) bool {
		if out.HooksWithoutOutput[i].Pattern != out.HooksWithoutOutput[j].Pattern {
			return out.HooksWithoutOutput[i].Pattern < out.HooksWithoutOutput[j].Pattern
		}
		return out.HooksWithoutOutput[i].Hook < out.HooksWithoutOutput[j].Hook
	})
	if len(out.HooksWithoutOutput) == 0 {
		out.HooksWithoutOutput = nil
	}
	return out
}

// EventEnvelopeWorkspace reads a Workspace root and derives the event envelope
// surface, adding the fingerprints the other read-only commands publish.
func EventEnvelopeWorkspace(root, applicationID string) (EventEnvelopeSurface, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return EventEnvelopeSurface{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return EventEnvelopeSurface{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	out := DeriveEventEnvelopeSurface(loaded.World, applicationID)
	worldFP, _, err := workspaceProjectionFingerprints(loaded.World, idx)
	if err != nil {
		return EventEnvelopeSurface{}, err
	}
	out.WorldFingerprint = worldFP
	out.ModelRevision = sourceindex.ModelRevision(idx)
	return out, nil
}

// hookName names one hook of a pattern. The declaration gives a hook a phase
// but no name, so the phase and its ordinal make the name. Two hooks of the same
// phase are told apart by the ordinal rather than being collapsed.
func hookName(hook application.Hook, index int) string {
	name := hook.Phase
	if name == "" {
		name = "hook"
	}
	return fmt.Sprintf("%s[%d]", name, index)
}

// semanticAttributeIndex indexes every declared attribute by canonical ID.
func semanticAttributeIndex(world ir.World) map[core.CanonicalID]semantic.Attribute {
	out := map[core.CanonicalID]semantic.Attribute{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				if _, exists := out[attribute.ID]; exists {
					continue
				}
				out[attribute.ID] = attribute
			}
		}
	}
	return out
}
