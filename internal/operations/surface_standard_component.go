package operations

import (
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/standardcomponent"
)

// OriginStandardComponent names an operation a plugin-provided standard
// business component injects into an application. It is a third origin beside
// "derived" (the standard CRUD derivation) and "declared" (an authored
// Pattern): the operation exists because a component's item groups and Context
// were bound to this application's own semantic attributes, not because the
// application wrote it.
//
// The origin records where the operation came from. It does not make the
// operation executable: an injected function still names an existing
// Capability, Pattern or Validation, and running it is a separate authority.
const OriginStandardComponent = "standard-component"

// standardFunctionKind is the operation kind of an injected standard function.
// It is not list/read/create/update/retire, which name derived data
// operations; a standard function composes existing declarations and may
// neither read nor write a persistence mapping directly.
const standardFunctionKind = "standard-function"

// DeriveStandardComponentOperations projects the operations an application
// gains from the standard business components its bindings resolve.
//
// The projection reuses standardcomponent.Resolve: it never re-reads the
// declarations, never selects a plugin and never invokes a capability. For
// every injected function it emits one operation whose autonomy comes from the
// Pattern the function composes — a query composed with a browse/record/
// reference/header-detail Pattern is unattended, a command is human-gated, and
// an intent this version cannot map is human-gated rather than guessed.
//
// A component binding that does not resolve, and a function that is not
// injected, are reported as gaps: the projection does not turn a declaration
// that cannot be bound into a working operation.
func DeriveStandardComponentOperations(
	world ir.World,
	components []standardcomponent.Component,
	bindings []standardcomponent.Binding,
	applicationFilter string,
) ([]Operation, []SurfaceGap, []SurfaceConflict) {
	ops := []Operation{}
	gaps := []SurfaceGap{}
	conflicts := []SurfaceConflict{}
	if len(components) == 0 || len(bindings) == 0 {
		return ops, gaps, conflicts
	}
	report, err := standardcomponent.Resolve(world, components, bindings)
	if err != nil {
		// A serialization failure of a normalized World is a programming
		// error, not a declaration state; the caller's own load would have
		// failed first. Report nothing rather than invent operations.
		return ops, []SurfaceGap{{
			Target: "", Kind: standardFunctionKind, Reason: "unresolved",
			Detail: err.Error(),
		}}, conflicts
	}

	capabilities := capabilityDeclarations(world)
	for _, app := range report.Applications {
		if applicationFilter != "" && string(app.Application) != applicationFilter {
			continue
		}
		if app.Status == standardcomponent.StatusUnresolved {
			gaps = append(gaps, SurfaceGap{
				Target: string(app.Component),
				Kind:   standardFunctionKind,
				Reason: "unresolved",
				Detail: app.Status,
			})
			continue
		}
		for _, fn := range app.Functions {
			if fn.Injection == "injected" {
				ops = append(ops, standardComponentOperation(app, fn, capabilities))
				continue
			}
			gaps = append(gaps, SurfaceGap{
				Target: string(app.Component),
				Kind:   standardFunctionKind,
				Reason: "not-injected",
				Detail: string(fn.ID) + " " + fn.Reason,
			})
		}
	}
	return ops, gaps, conflicts
}

// standardComponentOperation builds one operation for an injected standard
// function. The inputs are the bound attributes of the function's input group,
// so a reader sees which of the application's own attributes the function
// consumes without re-deriving the binding.
func standardComponentOperation(
	app standardcomponent.ApplicationBinding,
	fn standardcomponent.FunctionReport,
	capabilities map[core.CanonicalID]semantic.Capability,
) Operation {
	operation := Operation{
		ID:       string(fn.ID),
		Kind:     standardFunctionKind,
		Target:   string(app.Component),
		Origin:   OriginStandardComponent,
		Autonomy: "human-gated",
		Basis:    "standard-component " + string(app.Component) + "@" + app.ComponentVersion,
	}
	for _, input := range fn.Inputs {
		operation.Inputs = append(operation.Inputs, string(input.Attribute))
	}
	for _, composition := range fn.Composition {
		switch composition.Kind {
		case "capability":
			operation.Binding = string(composition.ID)
			if capability, ok := capabilities[composition.ID]; ok && capability.Effect != nil {
				operation.Effects = append(operation.Effects,
					string(capability.Effect.Kind)+" "+string(capability.Effect.Data))
			}
		case "pattern":
			if patternKind := patternKindOf(composition); patternKind != "" {
				operation.Autonomy = patternAutonomy(fn.Intent, patternKind)
			}
		case "validation":
			operation.Preconditions = append(operation.Preconditions, string(composition.ID))
		}
	}
	sort.Strings(operation.Inputs)
	sort.Strings(operation.Effects)
	sort.Strings(operation.Preconditions)
	return operation
}

// patternKindOf reads the kind out of a composition detail the resolver wrote
// as "kind <patternKind>". It returns "" when the detail does not name one.
func patternKindOf(composition standardcomponent.CompositionReport) string {
	prefix := "kind "
	if !strings.HasPrefix(composition.Detail, prefix) {
		return ""
	}
	return strings.TrimPrefix(composition.Detail, prefix)
}

// patternAutonomy maps a standard function's intent and the kind of the
// Pattern it composes onto the autonomy vocabulary the surface already
// publishes. An intent this version does not map stays human-gated: a wrong
// "unattended" would let a caller skip a person.
func patternAutonomy(intent, patternKind string) string {
	switch intent {
	case "query":
		switch patternKind {
		case "browse", "record", "reference", "header-detail":
			return "unattended"
		}
		return "human-gated"
	case "command":
		return "human-gated"
	default:
		return "human-gated"
	}
}

// capabilityDeclarations indexes the capability declarations of the World so
// the operation's effect and effect rules read the same declarations the
// surface uses for its derived write operations. It is a second index built
// over the same World, not a second model.
func capabilityDeclarations(world ir.World) map[core.CanonicalID]semantic.Capability {
	out := map[core.CanonicalID]semantic.Capability{}
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if _, exists := out[capability.ID]; exists {
				continue
			}
			out[capability.ID] = capability
		}
	}
	return out
}
