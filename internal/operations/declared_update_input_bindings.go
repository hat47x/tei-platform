package operations

import (
	"fmt"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// updateScopeForCapabilityInputs narrows an update's derived write scope to
// the attributes its bound Capability can actually supply. A Database Contract
// may permit several writes and several operations may share that Contract:
// one operation's Capability need not name every permitted attribute. A field
// the Command does not accept was previously offered as a request property and
// silently ignored, which is neither a write nor a refusal. It is removed from
// this operation's request scope; a caller that sends it is refused by the
// existing closed-request check of the generated route or Host. An input no Pattern
// binds supplies the attribute of its own name, as the Command resolves it. A
// Capability that names no single item without a binding keeps the scope: a
// standard Adapter writes the row it is given. A transition's fixed target attribute
// stays in the scope when it is a permitted write: the server binds it even if
// the Capability does not name it as an input.
func updateScopeForCapabilityInputs(world ir.World, applicationID core.CanonicalID, operation Operation, binding string, scope *UpdateScope, fixedTransition core.CanonicalID) *UpdateScope {
	if scope == nil || !scope.Derived || binding == "" {
		return scope
	}
	bindings := updateInputBindingsForOperation(world, applicationID, operation, binding)
	capability, ok := capabilityFor(world, core.CanonicalID(binding))
	if !ok || len(bindings) == 0 && (len(capability.Inputs) == 0 || takesTheRow(capability)) {
		return scope
	}
	inputs := map[string]bool{}
	for _, input := range capability.Inputs {
		inputs[string(input.Name)] = true
	}
	bound := attributesBoundToInputs(bindings, inputs)
	attributes := make([]core.CanonicalID, 0, len(scope.Attributes))
	for _, attribute := range scope.Attributes {
		if attribute == fixedTransition {
			attributes = append(attributes, attribute)
			continue
		}
		name, ok := localNameFor(attribute)
		if (ok && inputs[string(name)]) || bound[attribute] {
			attributes = append(attributes, attribute)
		}
	}
	narrowed := *scope
	narrowed.Attributes = attributes
	return &narrowed
}

// takesTheRow reports whether any input of a Capability is the Data it changes
// (input order sales.order), even beside single items.
func takesTheRow(capability semantic.Capability) bool {
	for _, input := range capability.Inputs {
		if capability.Effect != nil && string(input.Type) == string(capability.Effect.Data) {
			return true
		}
	}
	return false
}

// attributesBoundToInputs returns the attributes this operation's Patterns bind
// to one of the Capability's inputs, whatever the input's name. It must read
// only this operation's Patterns: another Pattern of the same Capability may
// bind a different attribute and must not widen this operation's scope.
func attributesBoundToInputs(bindings []application.CommandInputBinding, inputs map[string]bool) map[core.CanonicalID]bool {
	bound := map[core.CanonicalID]bool{}
	for _, binding := range bindings {
		if inputs[string(binding.Name)] {
			bound[binding.Attribute] = true
		}
	}
	return bound
}

// updateInputBindingsForOperation returns the input bindings that belong to
// this operation: those of its own http-api/declared Pattern and those of the
// record Patterns whose Command runs its Capability on its target Data. A
// different Pattern in the same application that happens to name the same
// Capability is not included; it must not widen this operation's scope.
func updateInputBindingsForOperation(world ir.World, applicationID core.CanonicalID, operation Operation, capabilityID string) []application.CommandInputBinding {
	var out []application.CommandInputBinding
	out = append(out, updateCommandInputBindings(world, applicationID, capabilityID, routeBasis(operation.Basis, operation.OverriddenBy))...)
	for i := range world.Applications {
		if world.Applications[i].ID != applicationID {
			continue
		}
		for j := range world.Applications[i].Patterns {
			pattern := &world.Applications[i].Patterns[j]
			if pattern.Kind != application.PatternRecord || string(pattern.Data) != operation.Target || pattern.Interaction == nil {
				continue
			}
			for k := range pattern.Interaction.Commands {
				command := &pattern.Interaction.Commands[k]
				if string(command.Capability) == capabilityID && len(command.Inputs) > 0 {
					out = append(out, command.Inputs...)
				}
			}
		}
	}
	return out
}

// updateCommandInputBindings returns the input bindings of the command Pattern
// whose http-api binding supplies this operation's route, limited to the
// operation's application. If the Capability has no such binding or more than
// one, it returns nil rather than taking a route by iteration order. A Pattern
// that declares no input bindings leaves the capability's parameter names as
// its only spelling. A declared binding is the promise that the request field name and the
// Capability parameter name write the same attribute.
func updateCommandInputBindings(world ir.World, applicationID core.CanonicalID, capabilityID, basis string) []application.CommandInputBinding {
	if capabilityID == "" {
		return nil
	}
	declaredBy := patternIDFromDeclaredBasis(basis)
	var found []application.CommandInputBinding
	matches := 0
	for i := range world.Applications {
		if applicationID != "" && world.Applications[i].ID != applicationID {
			continue
		}
		for j := range world.Applications[i].Patterns {
			pattern := &world.Applications[i].Patterns[j]
			if pattern.Kind != application.PatternCommand || string(pattern.Capability) != capabilityID {
				continue
			}
			if declaredBy != "" && string(pattern.ID) != declaredBy {
				continue
			}
			if pattern.Interaction == nil {
				continue
			}
			for k := range pattern.Interaction.Commands {
				command := &pattern.Interaction.Commands[k]
				if string(command.Capability) != capabilityID {
					continue
				}
				for _, binding := range command.Bindings {
					if binding.Entry == "http-api" {
						matches++
						found = command.Inputs
					}
				}
			}
		}
	}
	if matches != 1 {
		return nil
	}
	return found
}

// refuseAmbiguousUpdate keeps a derived update from borrowing a route or
// record Pattern merely because it shares a Capability with another
// operation. A declared basis names its own Pattern and is not ambiguous. A
// derived basis has no Pattern identity of its own: more than one http-api
// binding for the Capability, or more than one record Pattern for its target
// Data and Capability, is refused rather than resolved by iteration order.
func refuseAmbiguousUpdate(world ir.World, applicationID core.CanonicalID, operation Operation) error {
	if operation.Kind != "update" || operation.Binding == "" {
		return nil
	}
	if patternIDFromDeclaredBasis(routeBasis(operation.Basis, operation.OverriddenBy)) == "" {
		var routePatterns []string
		for i := range world.Applications {
			if world.Applications[i].ID != applicationID {
				continue
			}
			for j := range world.Applications[i].Patterns {
				pattern := &world.Applications[i].Patterns[j]
				if pattern.Kind != application.PatternCommand || string(pattern.Capability) != operation.Binding || pattern.Interaction == nil {
					continue
				}
				for k := range pattern.Interaction.Commands {
					command := &pattern.Interaction.Commands[k]
					if string(command.Capability) != operation.Binding {
						continue
					}
					for _, binding := range command.Bindings {
						if binding.Entry == "http-api" {
							routePatterns = append(routePatterns, string(pattern.ID))
						}
					}
				}
			}
		}
		if len(routePatterns) > 1 {
			return fmt.Errorf("operation %s: derived basis has no Pattern of its own, but Capability %s has more than one http-api binding (%v); refusing to choose a route by iteration order", operation.ID, operation.Binding, routePatterns)
		}
	}
	var recordPatterns []string
	for i := range world.Applications {
		if world.Applications[i].ID != applicationID {
			continue
		}
		for j := range world.Applications[i].Patterns {
			pattern := &world.Applications[i].Patterns[j]
			if pattern.Kind != application.PatternRecord || string(pattern.Data) != operation.Target || pattern.Interaction == nil {
				continue
			}
			for k := range pattern.Interaction.Commands {
				if string(pattern.Interaction.Commands[k].Capability) == operation.Binding {
					recordPatterns = append(recordPatterns, string(pattern.ID))
				}
			}
		}
	}
	if len(recordPatterns) > 1 {
		return fmt.Errorf("operation %s: more than one record Pattern runs Capability %s for Data %s (%v); refusing to choose one by iteration order", operation.ID, operation.Binding, operation.Target, recordPatterns)
	}
	return nil
}

// validateUpdateCapabilityInputs refuses a declared update whose Capability
// parameter names cannot be used as the request-field names. The generated
// route and Host put the request field names (the attribute-local names) into
// the Command input map. If a Capability input is named after another
// attribute, or is not a Key or client-mutable field at all, the Command can
// write an attribute different from the one the caller stated. The Host still
// compares the expected value with the stated attribute, so that comparison
// matches and does not reveal the write to the other one. Refusing at derivation keeps the request field, its bound
// attribute, and the Capability parameter one identity. It is called for the
// record Pattern, which decides the column written, and for the http-api one.
func validateUpdateCapabilityInputs(world ir.World, operationID core.CanonicalID, capabilityID string, bindings []application.CommandInputBinding, out DeclaredUpdate, propertyAttributes map[string]core.CanonicalID) error {
	boundAttributes := map[string]core.CanonicalID{}
	for _, binding := range bindings {
		name := string(binding.Name)
		if existing, duplicate := boundAttributes[name]; duplicate && existing != binding.Attribute {
			return fmt.Errorf("operation %s: Capability %s input %s is bound to two attributes (%s, %s)", operationID, capabilityID, name, existing, binding.Attribute)
		}
		boundAttributes[name] = binding.Attribute
	}
	capability, ok := capabilityFor(world, core.CanonicalID(capabilityID))
	if !ok {
		return fmt.Errorf("operation %s: Capability %s is not declared", operationID, capabilityID)
	}
	if len(bindings) == 0 && takesTheRow(capability) {
		// The Command refuses every request of this route for the missing input,
		// so no value is dropped.
		return nil
	}

	// A Key or a client-mutable input is a request field supplied by the caller.
	// The server supplies FixedInputs, which need not be Capability inputs.
	requestAttributes := map[string]core.CanonicalID{}
	inputAttributes := map[string]core.CanonicalID{}
	for _, fixed := range out.FixedInputs {
		inputAttributes[string(fixed.Name)] = fixed.Attribute
	}
	for _, name := range out.Key {
		attribute, known := propertyAttributes[name]
		if !known {
			return fmt.Errorf("operation %s: the request key %s names no attribute, so the Capability input binding cannot be checked", operationID, name)
		}
		requestAttributes[name] = attribute
	}
	for name, attribute := range out.Mutable {
		requestAttributes[name] = core.CanonicalID(attribute)
	}
	for name, attribute := range requestAttributes {
		inputAttributes[name] = attribute
	}
	capabilityInputs := map[string]bool{}
	for _, input := range capability.Inputs {
		name := string(input.Name)
		capabilityInputs[name] = true
		attribute, supplied := inputAttributes[name]
		if !supplied {
			return fmt.Errorf("operation %s: Capability %s input %s is not a Key or client-mutable field of the declared update request; the generated route cannot provide it", operationID, capabilityID, name)
		}
		bound, hasBinding := boundAttributes[name]
		if !hasBinding {
			// The Command resolves an unbound input by its attribute-local name,
			// which is the request field's own attribute.
			continue
		}
		if bound != attribute {
			return fmt.Errorf("operation %s: Capability %s input %s is bound to attribute %s, but the request field named %s is attribute %s; refusing to write a different attribute", operationID, capabilityID, name, bound, name, attribute)
		}
	}
	for name := range requestAttributes {
		if !capabilityInputs[name] {
			return fmt.Errorf("operation %s: declared update field %s is not an input of Capability %s, so the route would accept a write that the Command cannot make", operationID, name, capabilityID)
		}
	}
	return nil
}
