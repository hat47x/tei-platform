package targetgen

import (
	"encoding/json"
	"fmt"
	"sort"

	"tei/internal/codegen/record"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/standardcomponent"
)

// standardComponentLoad is the part of the loaded Workspace the reading needs:
// the same three values standardcomponent.Resolve takes. Passing them together
// keeps the generator from resolving against a different World or a different
// binding set than the view and the operation surface do.
type standardComponentLoad struct {
	world      ir.World
	components []standardcomponent.Component
	bindings   []standardcomponent.Binding
}

// mustJSON serialises the reading for its fingerprint. The value is a slice of
// structs with no channels or functions, so json.Marshal cannot fail here; the
// fallback keeps a programming mistake visible instead of silently hashing
// nothing.
func mustJSON(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		return []byte(fmt.Sprintf("unserialisable standard component reading: %v", err))
	}
	return raw
}

// This file connects the Workspace's standard business parts to the Target
// Generator (#2507 / #1127 / #7154). The view, `tei standard-bindings` and the
// operation surface already resolve them; before this the generator never
// looked at a standard component at all, so a Workspace that declares injected
// functions and the Standards they name got an application that carried
// neither, with nothing said about it.
//
// The connection is a reading, not a second resolver: it calls the one
// standardcomponent.Resolve the other entry points call, and it does not lower
// a function or grant it any authority. What it adds is the sentence the
// generator owes a caller: "these standard functions exist in your Workspace,
// this is the state they resolved to, and this target does not carry them".

// The codes a StandardFunctionReport can carry. They are the same vocabulary a
// SkippedRule carries, so a caller has one set of words for why something the
// Workspace declared is not in the application.
const (
	// StandardFunctionNotCarried means the function resolved as injected but
	// the Go application target carries Rules, not injected standard
	// functions, so the application does not have it.
	StandardFunctionNotCarried = "STANDARD_FUNCTION_NOT_CARRIED"
	// StandardFunctionUnresolved means the function did not resolve as
	// injected (an item or Context value is unbound or unresolved), so the
	// generator will not claim the Workspace's meaning for it either.
	StandardFunctionUnresolved = "STANDARD_FUNCTION_UNRESOLVED"
	// StandardValidationNotCarried means a Validation a standard function
	// names is declared in the Workspace but was not lowered into this
	// application, so the function it belongs to has no check here.
	StandardValidationNotCarried = "STANDARD_VALIDATION_NOT_CARRIED"
	// StandardValidationCarried means the Validation a standard function
	// names is in this application as a lowered Rule.
	StandardValidationCarried = "STANDARD_VALIDATION_CARRIED"
)

// StandardValidationReport is one Validation a standard function names, and
// whether this generation lowered it.
type StandardValidationReport struct {
	ID string `json:"id"`
	// Carried is true when the Rule is in the application this generation
	// lowers; Code says so in the shared vocabulary.
	Carried bool   `json:"carried"`
	Code    string `json:"code"`
}

// StandardFunctionReport is one standard function the Workspace declares,
// after the one resolve, with what this generation does about it. It is a
// report, not a lowering: the application does not gain a function here.
type StandardFunctionReport struct {
	Application      string `json:"application"`
	Component        string `json:"component"`
	ComponentVersion string `json:"componentVersion"`
	Function         string `json:"function"`
	Intent           string `json:"intent"`
	Injection        string `json:"injection"`
	Status           string `json:"status"`
	Reason           string `json:"reason,omitempty"`
	// Code is the machine-readable reason this generation does not carry the
	// function; Status and Reason say the same thing for a person.
	Code        string                     `json:"code"`
	Validations []StandardValidationReport `json:"validations"`
}

// standardComponentReading is the generator's reading of the Workspace's
// standard business parts: one entry per declared function, sorted by
// application, component and function.
//
// It takes the same resolved Report the other entry points use. A Workspace
// that declares no standard component yields an empty list and no inputs, so a
// Workspace without them is unaffected.
func standardComponentReading(loaded standardComponentLoad, lowered map[core.CanonicalID]bool) ([]StandardFunctionReport, []record.ExternalInput, error) {
	if len(loaded.components) == 0 && len(loaded.bindings) == 0 {
		return nil, nil, nil
	}
	report, err := standardcomponent.Resolve(loaded.world, loaded.components, loaded.bindings)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve the Workspace's standard components: %w", err)
	}
	var functions []StandardFunctionReport
	for _, binding := range report.Applications {
		for _, function := range binding.Functions {
			entry := StandardFunctionReport{
				Application:      string(binding.Application),
				Component:        string(binding.Component),
				ComponentVersion: binding.ComponentVersion,
				Function:         string(function.ID),
				Intent:           function.Intent,
				Injection:        function.Injection,
				Status:           function.Status,
				Reason:           function.Reason,
			}
			for _, composition := range function.Composition {
				if composition.Kind != "validation" {
					continue
				}
				inApplication := lowered[composition.ID]
				code := StandardValidationNotCarried
				if inApplication {
					code = StandardValidationCarried
				}
				entry.Validations = append(entry.Validations, StandardValidationReport{
					ID: string(composition.ID), Carried: inApplication, Code: code,
				})
			}
			sort.Slice(entry.Validations, func(i, j int) bool { return entry.Validations[i].ID < entry.Validations[j].ID })
			// The function's status is the generator's own judgment, not the
			// resolve's: an injected function is still not carried by a target
			// that has no function surface, and an unresolved one is not
			// claimed as meaning either.
			switch {
			case function.Injection != "injected":
				if entry.Status == "" {
					entry.Status = "unresolved"
				}
				// The resolve states why it is not injected (an unbound item,
				// an unresolved Context value). Keep that reason and add only
				// what the resolve does not say: this generation does not
				// claim the meaning of an unresolved function either.
				if entry.Reason == "" {
					entry.Reason = "the standard function did not resolve as injected"
				}
				entry.Reason = addReason(entry.Reason, "this generation does not claim its meaning")
				entry.Code = StandardFunctionUnresolved
			default:
				if entry.Status == "" {
					entry.Status = "not-carried"
				}
				entry.Reason = addReason(entry.Reason, "the Go application target carries Rules, not injected standard functions")
				entry.Code = StandardFunctionNotCarried
			}
			functions = append(functions, entry)
		}
	}
	sort.Slice(functions, func(i, j int) bool {
		if functions[i].Application != functions[j].Application {
			return functions[i].Application < functions[j].Application
		}
		if functions[i].Component != functions[j].Component {
			return functions[i].Component < functions[j].Component
		}
		return functions[i].Function < functions[j].Function
	})
	// Keep the resolved bindings in the fingerprint: two bindings can inject
	// the same functions while supplying different attributes or Context.
	// Keep the target's dispositions as well, without hashing unrelated World
	// data or introducing a second resolver.
	observed := struct {
		Bindings    []standardcomponent.ApplicationBinding `json:"bindings"`
		Diagnostics []standardcomponent.Diagnostic         `json:"diagnostics"`
		Functions   []StandardFunctionReport               `json:"functions"`
	}{report.Applications, report.Diagnostics, functions}
	input := record.ExternalInput{
		ID:     "standard-components",
		Digest: record.Fingerprint(mustJSON(observed)),
	}
	return functions, []record.ExternalInput{input}, nil
}

// standardFunctionRefusal reports the first Rule the caller named that a standard
// function also names, when that function did not resolve as injected. The Rule
// and the function are both named: the caller needs to know which declaration to
// fix, and "the function did not resolve" is why the Rule cannot be claimed.
func standardFunctionRefusal(named []string, functions []StandardFunctionReport) *RuleNotLowerableError {
	byRule := map[string]StandardFunctionReport{}
	for _, function := range functions {
		if function.Code != StandardFunctionUnresolved {
			continue
		}
		for _, validation := range function.Validations {
			byRule[validation.ID] = function
		}
	}
	for _, id := range named {
		function, ok := byRule[id]
		if !ok {
			continue
		}
		return &RuleNotLowerableError{
			ID:   id,
			Code: StandardFunctionUnresolved,
			Reason: fmt.Sprintf(
				"standard function %s of %s did not resolve as injected: %s",
				function.Function, function.Component, function.Reason),
		}
	}
	return nil
}

// addReason appends one sentence to a reason without repeating it.
func addReason(reason, sentence string) string {
	if reason == "" {
		return sentence
	}
	return reason + "; " + sentence
}
