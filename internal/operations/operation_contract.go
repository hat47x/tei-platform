package operations

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// OperationContractSchemaVersion identifies the per-operation read model that
// binds the derived surface to its typed I/O, rules, update scope and confirmed
// result vocabulary.
const OperationContractSchemaVersion = "tei.operations.operation-contract/v0"

// OperationContract is the reader-facing contract of ONE operation: what it
// takes, what it answers, which rule it must satisfy, what may change, and how
// a refusal is reported. It is derived from the same World as the surface, so
// a consumer (CLI, screen generator, adapter) never needs a second meaning.
type OperationContract struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Operation     string `json:"operation"`
	Kind          string `json:"kind"`
	Target        string `json:"target"`
	Origin        string `json:"origin"`
	// OverriddenBy names the declared Pattern that replaced the derived
	// operation when origin is "overridden". It is copied from the surface so a
	// consumer can find the authored route without reading the surface.
	OverriddenBy string `json:"overriddenBy,omitempty"`
	// Transition is the declared source state, fixed target state and additional
	// validation rules of an explicit named action. It is copied from the
	// operation surface; a named action without it does not receive a contract.
	Transition *application.Transition `json:"transition,omitempty"`
	// TransitionGuards and TransitionGuardReads are copied from the operation
	// surface. The direct-read projection names the existing Operator signature
	// and inputs; TransitionGuardReads is the sorted stored-attribute union to
	// include in the SaveUnit expected-state condition. Neither is an
	// executable verdict.
	TransitionGuards     []semantic.RuleDirectReads `json:"transitionGuards,omitempty"`
	TransitionGuardReads []core.CanonicalID         `json:"transitionGuardReads,omitempty"`
	Inputs               []ContractField            `json:"inputs,omitempty"`
	Outputs              []ContractField            `json:"outputs,omitempty"`
	BusinessKey          []ContractField            `json:"businessKey,omitempty"`
	Rules                []ContractRule             `json:"rules,omitempty"`
	// UpdateScope is what an update may change. The surface derives none today,
	// so the field is present with derived=false instead of absent (an absent
	// field would read like "everything may change"). A transition's fixed
	// state remains in this scope because the operation writes it, and is also
	// named in FixedInputs so the caller's request does not offer it.
	UpdateScope *UpdateScope `json:"updateScope,omitempty"`
	// FixedInputs are the inputs bound by the server rather than supplied by
	// the caller. They remain inside UpdateScope because the operation really
	// writes them, but an API request must not offer a free caller value for
	// them. A normal update has no FixedInputs.
	FixedInputs []FixedInput `json:"fixedInputs,omitempty"`
	// AttributeContract is the per-attribute half of this contract: for every
	// attribute the operation takes or may change, the facets derived from the
	// World (initial value, derivation, required, editable, selection range,
	// checks and related-row policy). The form, the dialogue channel and the API
	// projection read this one value, so they cannot disagree about an attribute.
	AttributeContract *AttributeContract `json:"attributeContract,omitempty"`
	// DetailSet is the multi-level part of a save_collection operation. It names
	// the rows the operation replaces and carries the rules that govern them, and
	// it states plainly when the detail-set guard was not derived. An update that
	// saves only the header carries it when its capability declares detailGuard:
	// the rows are then compared, not replaced. Every other operation has none.
	DetailSet *DetailSetContract `json:"detailSet,omitempty"`
	// Concurrency names how a concurrent change is detected; empty means the
	// contract derived no method, which is a gap rather than "last write wins".
	Concurrency string            `json:"concurrency,omitempty"`
	Outcomes    []ContractOutcome `json:"outcomes,omitempty"`
	Binding     string            `json:"binding,omitempty"`
	Autonomy    string            `json:"autonomy,omitempty"`
	Basis       string            `json:"basis,omitempty"`
	// Execution is the execution face of this operation: run-plan membership,
	// order, dependencies, resume, effect and unknown-effect policy, retry,
	// resources, evidence and delegation. It is derived only from declarations
	// that already exist; absence means the operation is not named by a
	// run-plan, not that it cannot be executed.
	Execution       *OperationExecution `json:"execution,omitempty"`
	AuthorityLimits []string            `json:"authorityLimits"`
}

// DetailSetContract is the multi-level half of a save_collection operation.
type DetailSetContract struct {
	Relation core.CanonicalID `json:"relation"`
	Target   core.CanonicalID `json:"target"`
	Rules    []ContractRule   `json:"rules,omitempty"`
	// Guard says how a concurrent change to the detail set is detected. The
	// derived surface does not declare a detail-set version or digest, so this is
	// "not-derived" with a reason: an empty guard must not read like "last write
	// wins is acceptable".
	Guard       string `json:"guard"`
	GuardReason string `json:"guardReason,omitempty"`
	// DigestInput names the input a caller must state when the guard is digest.
	// A guard a caller cannot satisfy is not a guard, so the contract names the
	// required input instead of leaving the reader to invent one.
	DigestInput core.LocalName `json:"digestInput,omitempty"`
	// Receipt says whether the operation carries an operation identity and a
	// confirmed-result record. The surface derives neither, so it is false with a
	// reason. The handwritten route measured both (cases 6 and 7); the derived
	// operation is not yet wired to them.
	Receipt       bool   `json:"receipt"`
	ReceiptReason string `json:"receiptReason,omitempty"`
}

const (
	detailSetGuardNotDerived    = "not-derived"
	detailSetReceiptNotDerived  = "the derived operation does not carry an OperationID or a confirmed-result record; the handwritten route measured both, and the derivation is not yet wired to them"
	detailSetGuardDerivationGap = "no declaration states a detail-set version or digest, so the contract states the gap instead of assuming a guard"
	// detailDigestInput is the name a caller uses to carry the detail-set digest.
	// It is one fixed name so a screen, a CLI and a binding all ask for the same
	// thing; the value itself is opaque and provider-computed.
	detailDigestInput core.LocalName = "detail_digest"
)

// ContractField is one typed attribute of an input, output or business key.
type ContractField struct {
	Attribute core.CanonicalID `json:"attribute"`
	Type      core.CanonicalID `json:"type,omitempty"`
	Required  bool             `json:"required"`
	Immutable bool             `json:"immutable,omitempty"`
	Role      string           `json:"role,omitempty"`
	Storage   string           `json:"storage,omitempty"`
	Column    string           `json:"column,omitempty"`
}

// ContractRule names one validation the operation must satisfy, with its kind.
type ContractRule struct {
	ID        core.CanonicalID `json:"id"`
	Kind      string           `json:"kind"`
	Attribute core.CanonicalID `json:"attribute,omitempty"`
	// Compared names the second attribute a rule reads, when it declares one
	// (`not-after`, `required-if`). It is carried so an attribute facet can show
	// the rule as one this attribute takes part in, not only as one it constrains.
	Compared core.CanonicalID `json:"compared,omitempty"`
	// GroupBy names the attribute `no-overlap` groups rows by, when declared.
	GroupBy  core.CanonicalID `json:"groupBy,omitempty"`
	Relation core.CanonicalID `json:"relation,omitempty"`
}

// UpdateScope is what an update may change. Derived=false means the surface
// derived no scope and the reason says so.
type UpdateScope struct {
	Derived    bool               `json:"derived"`
	Attributes []core.CanonicalID `json:"attributes,omitempty"`
	Reason     string             `json:"reason,omitempty"`
}

// FixedInput binds one operation input to a value the declaration fixes. It is
// distinct from the client's mutable inputs: the caller must not choose this
// value and the generated request schema must not publish it as a property.
type FixedInput struct {
	Name      core.LocalName   `json:"name"`
	Attribute core.CanonicalID `json:"attribute"`
	Value     string           `json:"value"`
}

// ContractOutcome is one confirmed business result and its payload Data.
type ContractOutcome struct {
	Name    core.LocalName   `json:"name"`
	Payload core.CanonicalID `json:"payload,omitempty"`
}

const contractAuthorityLimit = "contract-is-not-execution-authority"

// BuildOperationContract derives the contract for one operation of one
// application from a loaded World. An unknown operation is an error: a consumer
// must not receive an empty contract that reads like "nothing to declare".
func BuildOperationContract(world ir.World, applicationID, requested core.CanonicalID) (OperationContract, error) {
	surface := DeriveOperationSurface(world, string(applicationID))
	for i := range surface.Operations {
		if surface.Operations[i].ID == string(requested) {
			return contractForOperation(world, applicationID, surface.Operations[i])
		}
	}
	// An operation belongs to the application the caller selected. Do not
	// search other applications: that would return a valid-looking contract for
	// a different selection and could misbind a generated form or navigation.
	//
	// The gap that stopped the derivation is part of the answer. The surface
	// states one gap for create and update, which need the same key.
	why := ""
	for _, gap := range surface.Gaps {
		target := core.CanonicalID(gap.Target)
		if requested == core.CanonicalID(operationID(applicationID, gap.Kind, target)) ||
			gap.Kind == "create" && requested == core.CanonicalID(operationID(applicationID, "update", target)) {
			why = fmt.Sprintf(" (%s: %s)", gap.Reason, gap.Detail)
			break
		}
	}
	return OperationContract{}, &ValidationFailure{
		Stage: StageLoad,
		Err:   fmt.Errorf("operation %s is not derived for application %s%s", requested, applicationID, why),
	}
}

func contractForOperation(world ir.World, applicationID core.CanonicalID, operation Operation) (OperationContract, error) {
	out := OperationContract{
		SchemaVersion:        OperationContractSchemaVersion,
		Effect:               "read-only",
		Operation:            operation.ID,
		Kind:                 operation.Kind,
		Target:               operation.Target,
		Origin:               operation.Origin,
		OverriddenBy:         operation.OverriddenBy,
		Transition:           operation.Transition,
		TransitionGuards:     operation.TransitionGuards,
		TransitionGuardReads: operation.TransitionGuardReads,
		Concurrency:          operation.Concurrency,
		Binding:              operation.Binding,
		Autonomy:             operation.Autonomy,
		Basis:                operation.Basis,
		AuthorityLimits: []string{
			"contract-is-derived-from-the-same-world-as-the-surface",
			contractAuthorityLimit,
			"contract-states-no-update-scope-when-the-surface-derives-none",
		},
	}

	// A declared command names a business procedure (a capability), not a data
	// with a standard operation. It has no derived contract: saying "the data
	// of the operation target is not declared" would blame the data when the
	// real reason is that this operation was authored, not derived. This
	// specific message stays: a command's gap is "no data effect", which is a
	// different fact from "this origin is not carried by the derivation".
	if operation.Kind == "command" {
		return OperationContract{}, &ValidationFailure{
			Stage: StageLoad,
			Err: fmt.Errorf(
				"operation %s is a declared command on capability %s (basis %q); a standard-operation contract is not derived for a declaration with no data effect",
				operation.ID, operation.Target, operation.Basis,
			),
		}
	}
	// The standard contract exists only for operations the derivation carries.
	// A declared-only operation is design intent: the operation surface keeps
	// the declaration and its gap, and an individual Query/Capability contract
	// is a different contract. Reading a standard contract for it would make a
	// design intention look like a derived, typed I/O that this package read
	// from the World.
	if !operation.Carried() {
		return OperationContract{}, &ValidationFailure{
			Stage: StageLoad,
			Err: fmt.Errorf(
				"operation %s has origin %q (basis %q); a standard-operation contract is derived only for an operation the derivation carries (origin derived or overridden). A declared-only operation is design intent: the operation surface keeps its declaration and gap, and an individual Query/Capability contract is a separate contract",
				operation.ID, operation.Origin, operation.Basis,
			),
		}
	}
	if operation.Origin == "derived" && operation.Kind == "update" &&
		strings.HasPrefix(operation.Basis, "declared:") && operation.Transition == nil {
		return OperationContract{}, &ValidationFailure{
			Stage: StageLoad,
			Err: fmt.Errorf(
				"operation %s is a declared named update action with no valid transition declaration; its source state, fixed target state and guard are missing, so no standard operation contract is derived",
				operation.ID,
			),
		}
	}

	data, mapping, aliases, err := mappingForOperation(world, applicationID, core.CanonicalID(operation.Target))
	if err != nil {
		return OperationContract{}, err
	}
	if err := checkOperationDirection(operation, mapping, aliases); err != nil {
		return OperationContract{}, err
	}
	// A read names every identifying attribute as an input; a list names none.
	// The contract refuses a read whose inputs do not identify the record, so a
	// consumer never receives a read that cannot select one row (#8563).
	if operation.Kind == "read" {
		keyIDs, err := addressableKey(data, mapping)
		if err != nil {
			return OperationContract{}, &ValidationFailure{Stage: StageLoad, Err: fmt.Errorf("operation %s: %w", operation.ID, err)}
		}
		if len(keyIDs) == 0 {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err:   fmt.Errorf("operation %s is a read but data %s declares no identifying key, so the contract cannot name the row it reads", operation.ID, data.ID),
			}
		}
		inputs := map[core.CanonicalID]bool{}
		for _, input := range operation.Inputs {
			inputs[core.CanonicalID(input)] = true
		}
		for _, keyID := range keyIDs {
			if !inputs[keyID] {
				return OperationContract{}, &ValidationFailure{
					Stage: StageLoad,
					Err:   fmt.Errorf("operation %s is a read but its inputs omit the identifying attribute %s, so the contract would not select one row", operation.ID, keyID),
				}
			}
		}
	}

	versionAttribute := operationVersionAttribute(world, core.CanonicalID(operation.Target))
	for _, attributeID := range operation.Inputs {
		if operation.Kind == "create" && core.CanonicalID(attributeID) == versionAttribute {
			// The first business version is owned by the store (it starts at 1).
			// A create input for it would ask a caller for a value the save can
			// never accept; update keeps expectedVersion as a read precondition.
			continue
		}
		// An input can be an attribute or the detail set of a many relation. A
		// detail set is named by the relation, carries no column of its own, and
		// its type is the target Data: saying that here keeps a consumer from
		// reading the relation as a scalar attribute.
		if relation, ok := relationOf(data, core.CanonicalID(attributeID)); ok {
			out.Inputs = append(out.Inputs, ContractField{
				Attribute: relation.ID,
				Type:      relation.Target,
				Required:  true,
				Role:      "detail-set",
			})
			continue
		}
		field, err := fieldFromMapping(data, mapping, core.CanonicalID(attributeID), true, true)
		if err != nil {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err:   fmt.Errorf("operation %s input %s: %w", operation.ID, attributeID, err),
			}
		}
		out.Inputs = append(out.Inputs, field)
	}
	// Outputs are the target Data's attributes that the mapping stores. A read
	// returns stored columns only; a write answers with the Data. An attribute
	// the mapping does not store is not an output, and that is stated by omission
	// rather than made an unconditional contract error: the individual virtual
	// attribute contract is a different contract (#8563).
	for _, attribute := range data.Attributes {
		if _, _, stored := columnAndStorage(mapping, attribute.ID); !stored {
			continue
		}
		field, err := fieldFromMapping(data, mapping, attribute.ID, attribute.Required, false)
		if err != nil {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err:   fmt.Errorf("operation %s output %s: %w", operation.ID, attribute.ID, err),
			}
		}
		out.Outputs = append(out.Outputs, field)
	}
	keyIDs, err := addressableKey(data, mapping)
	// A list names no row, so an unusable key only leaves its contract without
	// a business key; every operation that addresses a row is refused.
	if err != nil && operation.Kind != "list" {
		return OperationContract{}, &ValidationFailure{Stage: StageLoad, Err: fmt.Errorf("operation %s: %w", operation.ID, err)}
	}
	for _, attributeID := range keyIDs {
		field, err := fieldFromMapping(data, mapping, attributeID, true, true)
		if err != nil {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err:   fmt.Errorf("operation %s business key %s: %w", operation.ID, attributeID, err),
			}
		}
		out.BusinessKey = append(out.BusinessKey, field)
	}
	for _, ruleID := range operation.Preconditions {
		if rule, ok := ruleFor(world, core.CanonicalID(ruleID)); ok {
			out.Rules = append(out.Rules, rule)
		}
	}
	if operation.Kind == "update" {
		out.UpdateScope = updateScopeFor(world, applicationID, data, mapping)
	}
	if operation.Kind == "update" {
		if capability, ok := capabilityFor(world, core.CanonicalID(operation.Binding)); ok && capability.DetailGuard == semantic.DetailGuardDigest {
			relation, err := semantic.GuardedDetailRelation(data)
			if err != nil {
				return OperationContract{}, &ValidationFailure{Stage: StageLoad, Err: fmt.Errorf("operation %s: %w", operation.ID, err)}
			}
			out.DetailSet = detailSetFor(world, data, []string{string(relation.ID)}, operation.Binding)
		}
		if name := reservedUpdateInputName(out); name != "" {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err: fmt.Errorf(
					"operation %s has an input named %s, which is reserved for the declared update request (expected, expectedVersion, workspaceRevision, detail_digest); rename the attribute",
					operation.ID, name,
				),
			}
		}
	}
	if operation.Transition != nil {
		writable := false
		if out.UpdateScope != nil && out.UpdateScope.Derived {
			for _, attribute := range out.UpdateScope.Attributes {
				if attribute == operation.Transition.Attribute {
					writable = true
					break
				}
			}
		}
		if !writable {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err: fmt.Errorf(
					"operation %s declares transition attribute %s, but the derived update scope does not make that attribute writable",
					operation.ID, operation.Transition.Attribute,
				),
			}
		}
		name, ok := localNameFor(operation.Transition.Attribute)
		if !ok {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err: fmt.Errorf(
					"operation %s declares transition attribute %s with no JSON input name",
					operation.ID, operation.Transition.Attribute,
				),
			}
		}
		for _, key := range out.BusinessKey {
			if key.Attribute == operation.Transition.Attribute {
				return OperationContract{}, &ValidationFailure{
					Stage: StageLoad,
					Err: fmt.Errorf(
						"operation %s binds transition attribute %s as a server-fixed input, but that attribute is also the business key the caller must identify",
						operation.ID, operation.Transition.Attribute,
					),
				}
			}
		}
		out.FixedInputs = append([]FixedInput{{
			Name:      name,
			Attribute: operation.Transition.Attribute,
			Value:     operation.Transition.To,
		}}, out.FixedInputs...)
	}
	if operation.Kind == "save_collection" {
		out.DetailSet = detailSetFor(world, data, operation.Inputs, operation.Binding)
	}
	if operation.Binding != "" {
		if capability, ok := capabilityFor(world, core.CanonicalID(operation.Binding)); ok {
			for _, outcome := range capability.Outcomes {
				out.Outcomes = append(out.Outcomes, ContractOutcome{Name: outcome.Name, Payload: outcome.Payload})
			}
		}
	}
	// The attribute facets are derived last: editability reads the update scope,
	// which is already stated above, so the facet and the scope cannot disagree.
	out.AttributeContract = attributeContractFor(world, out, data)
	out.Execution = operationExecutionFor(world, operation)
	return out, nil
}

// mappingForOperation returns the Data and the ONE persistence mapping the
// application reaches through its database aliases, together with the aliases
// that reach that database. The standard contract is built from storage the
// application can actually reach; a mapping in another database would produce a
// contract the application cannot execute (#8563).
//
// It does not invent a selection among several mappings: more than one reachable
// mapping is refused, and the F4 multiple-mapping policy is not defined here.
func mappingForOperation(world ir.World, applicationID, dataID core.CanonicalID) (semantic.Data, persistence.Mapping, []application.DatabaseRequirement, error) {
	app, ok := applicationFor(world, applicationID)
	if !ok {
		return semantic.Data{}, persistence.Mapping{}, nil, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("application %s is not declared, so no persistence mapping can be resolved", applicationID),
		}
	}
	var data semantic.Data
	declared := false
	for _, namespace := range world.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID == dataID {
				data, declared = candidate, true
				break
			}
		}
	}
	if !declared {
		return semantic.Data{}, persistence.Mapping{}, nil, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("data %s of the operation target is not declared", dataID),
		}
	}
	var mappings []persistence.Mapping
	var aliases []application.DatabaseRequirement
	seenAliases := map[core.LocalName]bool{}
	aliasesOf := map[core.CanonicalID][]string{}
	for _, alias := range app.Databases {
		for _, mapping := range persistenceForDatabase(world.Persistence, alias.TargetDatabase) {
			if mapping.SemanticData != dataID {
				continue
			}
			duplicate := mapping
			already := false
			for _, known := range mappings {
				if known.ID == duplicate.ID {
					already = true
					break
				}
			}
			if !already {
				mappings = append(mappings, duplicate)
			}
			aliasesOf[mapping.ID] = append(aliasesOf[mapping.ID], string(alias.Alias))
			if !seenAliases[alias.Alias] {
				seenAliases[alias.Alias] = true
				aliases = append(aliases, alias)
			}
		}
	}
	switch {
	case len(mappings) == 0:
		return semantic.Data{}, persistence.Mapping{}, nil, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("data %s has no persistence mapping reachable through application %s's database aliases, so the standard contract cannot name storage", dataID, applicationID),
		}
	case len(mappings) > 1:
		return semantic.Data{}, persistence.Mapping{}, nil, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("data %s has more than one persistence mapping reachable through application %s's database aliases (%s), so no contract can choose one", dataID, applicationID, describeReachableMappings(mappings, aliasesOf)),
		}
	}
	return data, mappings[0], aliases, nil
}

// describeReachableMappings names each reachable mapping with the aliases that
// reach it, sorted so the sentence is deterministic.
func describeReachableMappings(mappings []persistence.Mapping, aliasesOf map[core.CanonicalID][]string) string {
	parts := make([]string, 0, len(mappings))
	for _, mapping := range mappings {
		aliases := append([]string(nil), aliasesOf[mapping.ID]...)
		sort.Strings(aliases)
		parts = append(parts, fmt.Sprintf("mapping %s via alias %s", mapping.ID, strings.Join(aliases, ", ")))
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}

// checkOperationDirection refuses a standard contract whose operation kind does
// not match the access the application's alias declares. The surface derives
// only directions the alias allows, so this is a defensive condition: a
// contract must not describe a read through a write-only alias or a write
// through a read-only one (#8563).
func checkOperationDirection(operation Operation, mapping persistence.Mapping, aliases []application.DatabaseRequirement) error {
	needRead := operation.Kind == "list" || operation.Kind == "read"
	needWrite := operation.Kind == "create" || operation.Kind == "update" || operation.Kind == "save_collection"
	if !needRead && !needWrite {
		return nil
	}
	readable, writable := false, false
	for _, alias := range aliases {
		if alias.Access != database.AccessWrite {
			readable = true
		}
		if alias.Access != database.AccessRead {
			writable = true
		}
	}
	switch {
	case needRead && !readable:
		return &ValidationFailure{
			Stage: StageLoad,
			Err: fmt.Errorf(
				"operation %s is a %s but every alias of application through database %s is write-only, so the standard contract would describe a read the application cannot perform",
				operation.ID, operation.Kind, mapping.Database,
			),
		}
	case needWrite && !writable:
		return &ValidationFailure{
			Stage: StageLoad,
			Err: fmt.Errorf(
				"operation %s is a %s but every alias of application through database %s is read-only, so the standard contract would describe a write the application cannot perform",
				operation.ID, operation.Kind, mapping.Database,
			),
		}
	}
	return nil
}

func fieldFromMapping(data semantic.Data, mapping persistence.Mapping, attributeID core.CanonicalID, requiredDefault, requireStored bool) (ContractField, error) {
	var attribute semantic.Attribute
	found := false
	for _, candidate := range data.Attributes {
		if candidate.ID == attributeID {
			attribute, found = candidate, true
			break
		}
	}
	if !found {
		return ContractField{}, fmt.Errorf(
			"attribute %s is not declared under data %s, so the standard contract cannot state its type",
			attributeID, data.ID,
		)
	}
	if attribute.TypeRef == "" {
		return ContractField{}, fmt.Errorf(
			"attribute %s declares no semantic type, so the standard contract cannot state its type",
			attributeID,
		)
	}
	field := ContractField{
		Attribute: attributeID,
		Type:      attribute.TypeRef,
		Required:  attribute.Required || requiredDefault,
		Immutable: attribute.Immutable,
		Role:      attribute.Role,
	}
	if column, storage, ok := columnAndStorage(mapping, attributeID); ok {
		field.Column = column
		field.Storage = storage
	} else if requireStored {
		return ContractField{}, fmt.Errorf(
			"attribute %s is not stored by persistence mapping %s, so the standard contract cannot state a column for it",
			attributeID, mapping.ID,
		)
	}
	return field, nil
}

func columnAndStorage(mapping persistence.Mapping, attributeID core.CanonicalID) (string, string, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attributeID {
			return column.Column, string(column.Storage), true
		}
	}
	return "", "", false
}

func ruleFor(world ir.World, ruleID core.CanonicalID) (ContractRule, bool) {
	for _, namespace := range world.Semantics {
		for _, validation := range namespace.Validations {
			if validation.ID == ruleID {
				return ContractRule{
					ID:        validation.ID,
					Kind:      string(validation.Kind),
					Attribute: validation.Attribute,
					Compared:  validation.Compared,
					GroupBy:   validation.GroupBy,
					Relation:  validation.Relation,
				}, true
			}
		}
	}
	return ContractRule{}, false
}

func capabilityFor(world ir.World, capabilityID core.CanonicalID) (semantic.Capability, bool) {
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if capability.ID == capabilityID {
				return capability, true
			}
		}
	}
	return semantic.Capability{}, false
}

// RecordKey is the ONE place the identifying key of a record is chosen: the
// only candidate key (an authored business identity), else, with none declared,
// the persistence primary key (a physical decision). The surface, the contract,
// the store and the adapter all read it, so no layer chooses again. No
// declaration names one of several candidate keys as the identity, and neither
// ID order nor declaration order is a reason to pick one, so several are
// ambiguous (#8563, #2611).
func RecordKey(data semantic.Data, mapping persistence.Mapping) ([]core.CanonicalID, error) {
	if len(data.CandidateKeys) > 1 {
		// The physical primary key is itself a declaration of the identity. When
		// it is one of several candidates (a schema import emits the primary key
		// and every UNIQUE), it is the identity; no candidate is chosen by order.
		var primary []core.CanonicalID
		for _, key := range data.CandidateKeys {
			if sameAttributes(key.Attributes, mapping.PrimaryKey) {
				primary = append(primary, key.Attributes...)
			}
		}
		if len(primary) > 0 && len(primary) == len(mapping.PrimaryKey) {
			return primary, nil
		}
		ids := make([]string, 0, len(data.CandidateKeys))
		for _, key := range data.CandidateKeys {
			ids = append(ids, string(key.ID))
		}
		sort.Strings(ids)
		return nil, fmt.Errorf("%w: data %s declares %d candidate keys (%s) and no declaration says which one identifies a row",
			ErrAmbiguousRecordKey, data.ID, len(ids), strings.Join(ids, ", "))
	}
	if len(data.CandidateKeys) == 1 && len(data.CandidateKeys[0].Attributes) > 0 {
		return append([]core.CanonicalID(nil), data.CandidateKeys[0].Attributes...), nil
	}
	return append([]core.CanonicalID(nil), mapping.PrimaryKey...), nil
}

// addressableKey is the RecordKey an operation can address a row by: every
// attribute of it is declared with a type and stored by the mapping. It is the
// one condition the surface and the contract share, so the surface does not list
// a row operation whose contract refuses it (#8563).
func addressableKey(data semantic.Data, mapping persistence.Mapping) ([]core.CanonicalID, error) {
	ids, err := RecordKey(data, mapping)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := fieldFromMapping(data, mapping, id, true, true); err != nil {
			return nil, fmt.Errorf("identity key of data %s cannot address a row: %w", data.ID, err)
		}
	}
	return ids, nil
}

// ErrAmbiguousRecordKey reports a Data whose identifying key cannot be chosen.
var ErrAmbiguousRecordKey = errors.New("ambiguous identity key")

// updateScopeFor reads which attributes an update may change from the Database
// Contract the application requires. The Database Contract already declares them
// (`write <attribute>`); the surface does not carry them, so the contract and the
// form read the declaration instead of guessing.
//
// The result is derived only when a required Contract of the target Datasource
// declares writes for this Data's attributes. A write for another Data, a
// missing Contract requirement, or a write attribute the mapping does not store
// leaves the scope underived with a reason rather than a silent empty scope.
func updateScopeFor(world ir.World, applicationID core.CanonicalID, data semantic.Data, mapping persistence.Mapping) *UpdateScope {
	app, ok := applicationFor(world, applicationID)
	if !ok {
		return &UpdateScope{Derived: false, Reason: "the application is not declared, so no Contract requirement can be read"}
	}
	// The datasource must point at the Database that stores this Data.
	var datasource *application.DatabaseRequirement
	for i := range app.Databases {
		if app.Databases[i].TargetDatabase == mapping.Database {
			datasource = &app.Databases[i]
			break
		}
	}
	if datasource == nil {
		return &UpdateScope{Derived: false, Reason: "the application has no datasource for the Database that stores this Data"}
	}
	var writes []core.CanonicalID
	for _, requirement := range datasource.RequiredContracts {
		contract, found := contractFor(world, requirement.ContractID)
		if !found {
			continue
		}
		for _, attribute := range contract.Writes {
			if !attributeBelongsTo(data, attribute) {
				continue
			}
			if _, _, stored := columnAndStorage(mapping, attribute); !stored {
				continue
			}
			writes = append(writes, attribute)
		}
	}
	writes = dedupeIDs(writes)
	if len(writes) == 0 {
		return &UpdateScope{
			Derived: false,
			Reason:  "no required Contract of the target Datasource declares a writable attribute of this Data that the persistence mapping stores",
		}
	}
	return &UpdateScope{Derived: true, Attributes: writes}
}

func applicationFor(world ir.World, applicationID core.CanonicalID) (application.Application, bool) {
	for _, app := range world.Applications {
		if app.ID == applicationID {
			return app, true
		}
	}
	return application.Application{}, false
}

func contractFor(world ir.World, contractID core.CanonicalID) (database.Contract, bool) {
	for _, db := range world.Databases {
		for _, contract := range db.Contracts {
			if contract.ID == contractID {
				return contract, true
			}
		}
	}
	return database.Contract{}, false
}

func attributeBelongsTo(data semantic.Data, attribute core.CanonicalID) bool {
	for _, declared := range data.Attributes {
		if declared.ID == attribute {
			return true
		}
	}
	return false
}

func dedupeIDs(ids []core.CanonicalID) []core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	out := make([]core.CanonicalID, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// relationOf returns the relation a Data declares with the given ID. A relation
// ID (not an attribute ID) names a set of rows, which is how a multi-level save
// takes its detail set.
func relationOf(data semantic.Data, id core.CanonicalID) (semantic.Relation, bool) {
	for _, relation := range data.Relations {
		if relation.ID == id {
			return relation, true
		}
	}
	return semantic.Relation{}, false
}

// detailSetFor reads the multi-level half of a save_collection operation from the
// header Data: which relation names the rows, and which rules govern them.
//
// The guard and the receipt are stated as not-derived with a reason. That is not
// pessimism: the measured handwritten route needs a caller-stated digest for the
// guard and an OperationID for the receipt, and neither is declared anywhere the
// derivation can read.
func detailSetFor(world ir.World, header semantic.Data, inputs []string, bindingID string) *DetailSetContract {
	for _, input := range inputs {
		relation, ok := relationOf(header, core.CanonicalID(input))
		if !ok {
			continue
		}
		out := &DetailSetContract{
			Relation:      relation.ID,
			Target:        relation.Target,
			Guard:         detailSetGuardNotDerived,
			GuardReason:   detailSetGuardDerivationGap,
			Receipt:       false,
			ReceiptReason: detailSetReceiptNotDerived,
		}
		// A capability can explicitly require a detail-set digest. That is a
		// declaration about the binding's input contract, not evidence that the
		// binding compares the digest: the guard is "declared" rather than
		// "derived", and the reason keeps that distinction visible.
		if bindingID != "" {
			if capability, ok := capabilityFor(world, core.CanonicalID(bindingID)); ok && capability.DetailGuard == semantic.DetailGuardDigest {
				out.Guard = "digest"
				out.GuardReason = "the bound capability declares detailGuard digest; the declaration requires the caller to state the detail-set digest and is not proof that the binding compares it"
				// The digest is a caller-supplied opaque value, not a semantic
				// attribute, so it is named here rather than added to Inputs: a
				// consumer that read it as an attribute would look for a column
				// that does not exist.
				out.DigestInput = detailDigestInput
			}
			// A capability can declare that its executions must carry an
			// operation identity and a confirmed-result record. The contract
			// reports the requirement; it does not claim the binding records one.
			if capability, ok := capabilityFor(world, core.CanonicalID(bindingID)); ok && capability.Receipt == semantic.ReceiptRequired {
				out.Receipt = true
				out.ReceiptReason = "the bound capability declares receipt required; the declaration requires the binding to carry an operation identity and a confirmed-result record, and is not evidence that it does"
			}
		}
		// Rules about all the rows of this relation are the detail set's rules.
		for _, namespace := range world.Semantics {
			for _, rule := range namespace.Validations {
				if rule.Relation != relation.ID {
					continue
				}
				out.Rules = append(out.Rules, ruleForValidation(rule))
			}
		}
		sort.Slice(out.Rules, func(i, j int) bool { return out.Rules[i].ID < out.Rules[j].ID })
		return out
	}
	return nil
}

func ruleForValidation(rule semantic.Validation) ContractRule {
	return ContractRule{
		ID:        rule.ID,
		Kind:      string(rule.Kind),
		Attribute: rule.Attribute,
		Compared:  rule.Compared,
		GroupBy:   rule.GroupBy,
		Relation:  rule.Relation,
	}
}

// sameAttributes compares two keys as sets; attribute order is not identity.
func sameAttributes(a, b []core.CanonicalID) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	x, y := append([]core.CanonicalID(nil), a...), append([]core.CanonicalID(nil), b...)
	sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })
	sort.Slice(y, func(i, j int) bool { return y[i] < y[j] })
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}
