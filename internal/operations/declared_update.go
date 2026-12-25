package operations

import (
	"encoding/json"
	"fmt"
	"sort"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// DeclaredUpdate is the one-row update an application declares for HTTP: the
// route and method of its `bind http-api` command, the permanent key, the
// attributes its Contract lets an update write, and the record pattern the
// existing Command path executes. Everything is read from the declaration and
// the derived operation contract; nothing is a transport default.
//
// An ordinary caller of the generated declared route also states what it read:
// the value of each mutable input it sends (Expected), and the business row
// version when the mapping declares one (ExpectedVersion). The generated route
// attaches the Workspace revision it was generated from (WorkspaceRevision)
// itself; a caller does not supply that field. The reserved body-field names
// are the contract constants below.
type DeclaredUpdate struct {
	Operation   string
	Application string
	// Pattern is the record pattern whose command runs the Capability.
	Pattern    string
	Capability string
	Route      string
	Method     string
	// Key lists the Capability input names that carry the permanent key.
	Key []string
	// Mutable maps each client-changeable input name to its Attribute. A
	// transition state is not here even though UpdateScope still allows the
	// operation to write it; it is a FixedInput instead.
	Mutable map[string]string
	// FixedInputs are inputs the server binds from the declared transition.
	// They are not in Mutable and the caller cannot choose their value. A
	// transition whose only write is the fixed state has one FixedInput and no
	// Mutable entries; a normal update has no FixedInputs.
	FixedInputs []FixedInput
	// Versioned is true when the persistence mapping declares a business row
	// version for the target Data.
	Versioned bool
	// DetailRelation is the detail set whose digest the caller must state
	// (detail_digest), because the Capability declares `detailGuard digest`.
	// Empty means no guard is declared and the field is not accepted.
	DetailRelation core.CanonicalID
	// Transition is the declared source state, fixed target state and extra
	// validation rules of an explicit named action. It is nil for ordinary
	// updates. The save boundary, not this derivation, evaluates it.
	Transition *application.Transition
	// TransitionGuards is the existing direct-read projection of Requires;
	// TransitionGuardReads is the sorted stored-attribute union those guards
	// read. A caller that evaluates a guard before saving must also include
	// these attributes in the save's expected-state comparison.
	TransitionGuards     []semantic.RuleDirectReads
	TransitionGuardReads []core.CanonicalID
}

// The body fields beyond the derived inputs.
const (
	DeclaredUpdateExpectedField          = "expected"
	DeclaredUpdateExpectedVersionField   = "expectedVersion"
	DeclaredUpdateWorkspaceRevisionField = "workspaceRevision"
	DeclaredUpdateDetailDigestField      = string(detailDigestInput)
)

// DeriveDeclaredUpdate derives the declared update of operationID. It refuses
// an operation that is not an update, has no declared http-api binding, has no
// derived write scope, or whose route does not use POST with a JSON body.
func DeriveDeclaredUpdate(world ir.World, applicationID, operationID core.CanonicalID) (DeclaredUpdate, error) {
	api, err := BuildOperationAPI(world, applicationID, operationID)
	if err != nil {
		return DeclaredUpdate{}, err
	}
	op := api.XTeiOperation
	if op.Kind != "update" {
		return DeclaredUpdate{}, fmt.Errorf("operation %s is a %s, not an update", operationID, op.Kind)
	}
	if op.UpdateScope == nil || !op.UpdateScope.Derived || len(op.UpdateScope.Attributes) == 0 {
		return DeclaredUpdate{}, fmt.Errorf("operation %s derives no writable attribute, so no field may change", operationID)
	}
	if op.Binding == "" {
		return DeclaredUpdate{}, fmt.Errorf("operation %s has no bound Capability", operationID)
	}
	route, err := declaredPostRoute(api, operationID)
	if err != nil {
		return DeclaredUpdate{}, err
	}
	raw, err := json.Marshal(api.Components.Schemas[api.Operation+apiRequestSchemaSuffix])
	if err != nil {
		return DeclaredUpdate{}, err
	}
	var schema struct {
		Properties map[string]struct {
			Attribute string `json:"x-tei-attribute"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		return DeclaredUpdate{}, err
	}
	out := DeclaredUpdate{
		Operation:            api.Operation,
		Application:          string(applicationID),
		Capability:           op.Binding,
		Route:                route,
		Method:               "POST",
		Mutable:              map[string]string{},
		FixedInputs:          append([]FixedInput(nil), op.FixedInputs...),
		Transition:           op.Transition,
		TransitionGuards:     append([]semantic.RuleDirectReads(nil), op.TransitionGuards...),
		TransitionGuardReads: append([]core.CanonicalID(nil), op.TransitionGuardReads...),
	}
	if op.DetailSet != nil {
		out.DetailRelation = op.DetailSet.Relation
	}
	for _, name := range op.BusinessKey {
		out.Key = append(out.Key, string(name))
	}
	keyed := map[string]bool{}
	for _, name := range out.Key {
		keyed[name] = true
	}
	writable := map[string]bool{}
	for _, attribute := range op.UpdateScope.Attributes {
		writable[string(attribute)] = true
	}
	editable := map[core.CanonicalID]bool{}
	if op.AttributeContract != nil {
		for _, facet := range op.AttributeContract.Attributes {
			editable[facet.Attribute] = facet.Editable.Editable
		}
	}
	fixedByContract := map[string]bool{}
	for name, property := range schema.Properties {
		if property.Attribute == "" {
			switch name {
			case DeclaredUpdateExpectedField, DeclaredUpdateExpectedVersionField, DeclaredUpdateWorkspaceRevisionField, DeclaredUpdateDetailDigestField:
				// Reserved request fields are not semantic write attributes:
				// their values are read value/version guards handled below.
				continue
			}
		}
		if keyed[name] {
			continue
		}
		if canEdit, known := editable[core.CanonicalID(property.Attribute)]; known && !canEdit {
			// The request schema keeps the property to carry the contract's
			// non-editable statement, but no generated route may offer it as
			// a caller-chosen mutable input.
			fixedByContract[name] = true
			continue
		}
		if !writable[property.Attribute] {
			return DeclaredUpdate{}, fmt.Errorf("operation %s: input %s is neither key nor writable", operationID, name)
		}
		out.Mutable[name] = property.Attribute
	}
	// The Command requires every input its Capability declares. One that this
	// request may not carry would leave no request able to save, so it is refused
	// here and not at the first save.
	if capability, ok := capabilityFor(world, core.CanonicalID(op.Binding)); ok {
		for _, input := range capability.Inputs {
			if fixedByContract[string(input.Name)] {
				return DeclaredUpdate{}, fmt.Errorf("operation %s: Capability %s requires input %s, which an update may not change; remove it from the Capability's inputs", operationID, op.Binding, input.Name)
			}
		}
	}
	if op.Transition != nil && len(out.FixedInputs) != 1 {
		return DeclaredUpdate{}, fmt.Errorf("operation %s declares a transition but exposes %d server-fixed inputs", operationID, len(out.FixedInputs))
	}
	if op.Transition == nil && len(out.FixedInputs) != 0 {
		return DeclaredUpdate{}, fmt.Errorf("operation %s exposes server-fixed inputs without a transition", operationID)
	}
	for _, fixed := range out.FixedInputs {
		if _, collision := out.Mutable[string(fixed.Name)]; collision {
			return DeclaredUpdate{}, fmt.Errorf("operation %s: server-fixed input %s is also listed as a client-mutable input", operationID, fixed.Name)
		}
		if !writable[string(fixed.Attribute)] {
			return DeclaredUpdate{}, fmt.Errorf("operation %s: server-fixed input %s names attribute %s outside the writable scope", operationID, fixed.Name, fixed.Attribute)
		}
	}
	if len(out.Mutable) == 0 && len(out.FixedInputs) == 0 {
		return DeclaredUpdate{}, fmt.Errorf("operation %s exposes no changeable input", operationID)
	}
	for _, mapping := range world.Persistence {
		if string(mapping.SemanticData) == string(op.Target) && mapping.VersionAttribute != "" {
			out.Versioned = true
		}
	}
	pattern, bindings, err := recordPatternRunning(world, applicationID, operationID, op)
	if err != nil {
		return DeclaredUpdate{}, err
	}
	out.Pattern = pattern
	propertyAttributes := map[string]core.CanonicalID{}
	for name, property := range schema.Properties {
		if property.Attribute != "" {
			propertyAttributes[name] = core.CanonicalID(property.Attribute)
		}
	}
	routeBindings := updateCommandInputBindings(world, applicationID, op.Binding, routeBasis(op.Basis, op.OverriddenBy))
	for _, inputs := range [][]application.CommandInputBinding{bindings, routeBindings} {
		if err := validateUpdateCapabilityInputs(world, operationID, op.Binding, inputs, out, propertyAttributes); err != nil {
			return DeclaredUpdate{}, err
		}
	}
	return out, nil
}

// declaredPostRoute returns the one route the operation declares with
// `bind http-api` and method post.
func declaredPostRoute(api OperationAPI, operationID core.CanonicalID) (string, error) {
	var route, method string
	for path, item := range api.Paths {
		for verb := range item {
			if route != "" {
				return "", fmt.Errorf("operation %s declares more than one route", operationID)
			}
			route, method = path, verb
		}
	}
	if route == "" || api.XTeiTransport.Binding != "http-api" {
		return "", fmt.Errorf("operation %s declares no http-api binding", operationID)
	}
	if method != "post" {
		return "", fmt.Errorf("operation %s declares method %s; a declared %s uses post", operationID, method, api.XTeiOperation.Kind)
	}
	return route, nil
}

// recordPatternRunning returns the record pattern the Command path runs: it
// carries the Capability as a command of the target Data. The bindings are the
// ones that command declares for its inputs.
func recordPatternRunning(world ir.World, applicationID, operationID core.CanonicalID, op APIOperationRef) (string, []application.CommandInputBinding, error) {
	var patterns []string
	var bindings []application.CommandInputBinding
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.Kind != application.PatternRecord || pattern.Data != op.Target || pattern.Interaction == nil {
				continue
			}
			for _, command := range pattern.Interaction.Commands {
				if string(command.Capability) == op.Binding {
					patterns = append(patterns, string(pattern.ID))
					bindings = command.Inputs
				}
			}
		}
	}
	sort.Strings(patterns)
	if len(patterns) != 1 {
		return "", nil, fmt.Errorf("operation %s: want exactly one record pattern of %s running %s, found %v", operationID, op.Target, op.Binding, patterns)
	}
	return patterns[0], bindings, nil
}
