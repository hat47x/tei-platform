package operations

import (
	"fmt"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

// updateCommandInputBindings returns the input bindings of the command Pattern
// whose http-api binding supplies this operation's route. A Pattern that
// declares no input bindings leaves the capability's parameter names as its
// only spelling, so there is no binding to compare; callers keep that legacy
// shape. A declared binding is the promise that the request field name and the
// Capability parameter name write the same attribute.
func updateCommandInputBindings(world ir.World, capabilityID, basis string) []application.CommandInputBinding {
	if capabilityID == "" {
		return nil
	}
	declaredBy := patternIDFromDeclaredBasis(basis)
	for i := range world.Applications {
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
						return command.Inputs
					}
				}
			}
		}
	}
	return nil
}

// validateUpdateCapabilityInputs refuses a declared update whose Capability
// parameter names cannot be used as the request-field names. The generated
// route and Host put the request field names (the attribute-local names) into
// the Command input map. If a Capability input is named after another
// attribute, or is not a Key or client-mutable field at all, the Command can
// write an attribute different from the one the caller stated (including its
// expected value). Refusing at derivation keeps the request field, its bound
// attribute, and the Capability parameter one identity. It is called for the
// record Pattern, which decides the column written, and for the http-api one.
func validateUpdateCapabilityInputs(world ir.World, operationID core.CanonicalID, capabilityID string, bindings []application.CommandInputBinding, out DeclaredUpdate, propertyAttributes map[string]core.CanonicalID) error {
	if len(bindings) == 0 {
		// A Pattern that declares no input binding has no alternate spelling to
		// compare; keep its existing derivation instead of guessing a binding.
		return nil
	}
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
			return fmt.Errorf("operation %s: Capability %s input %s has no command input binding naming the attribute its request field must write", operationID, capabilityID, name)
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
