package operations

import (
	"fmt"
	"sort"

	"tei/internal/core"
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
	SchemaVersion string          `json:"schemaVersion"`
	Effect        string          `json:"effect"`
	Operation     string          `json:"operation"`
	Kind          string          `json:"kind"`
	Target        string          `json:"target"`
	Origin        string          `json:"origin"`
	Inputs        []ContractField `json:"inputs,omitempty"`
	Outputs       []ContractField `json:"outputs,omitempty"`
	BusinessKey   []ContractField `json:"businessKey,omitempty"`
	Rules         []ContractRule  `json:"rules,omitempty"`
	// UpdateScope is what an update may change. The surface derives none today,
	// so the field is present with derived=false instead of absent (an absent
	// field would read like "everything may change").
	UpdateScope *UpdateScope `json:"updateScope,omitempty"`
	// Concurrency names how a concurrent change is detected; empty means the
	// contract derived no method, which is a gap rather than "last write wins".
	Concurrency     string            `json:"concurrency,omitempty"`
	Outcomes        []ContractOutcome `json:"outcomes,omitempty"`
	Binding         string            `json:"binding,omitempty"`
	Autonomy        string            `json:"autonomy,omitempty"`
	Basis           string            `json:"basis,omitempty"`
	AuthorityLimits []string          `json:"authorityLimits"`
}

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
	Relation  core.CanonicalID `json:"relation,omitempty"`
}

// UpdateScope is what an update may change. Derived=false means the surface
// derived no scope and the reason says so.
type UpdateScope struct {
	Derived    bool               `json:"derived"`
	Attributes []core.CanonicalID `json:"attributes,omitempty"`
	Reason     string             `json:"reason,omitempty"`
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
func BuildOperationContract(world ir.World, applicationID, operationID core.CanonicalID) (OperationContract, error) {
	surface := DeriveOperationSurface(world, string(applicationID))
	for i := range surface.Operations {
		if surface.Operations[i].ID == string(operationID) {
			return contractForOperation(world, surface.Operations[i])
		}
	}
	// The operation may belong to an application the filter excluded, so try
	// every application before deciding the ID is unknown.
	for _, app := range world.Applications {
		candidate := DeriveOperationSurface(world, string(app.ID))
		for i := range candidate.Operations {
			if candidate.Operations[i].ID == string(operationID) {
				return contractForOperation(world, candidate.Operations[i])
			}
		}
	}
	return OperationContract{}, &ValidationFailure{
		Stage: StageLoad,
		Err:   fmt.Errorf("operation %s is not derived for application %s", operationID, applicationID),
	}
}

func contractForOperation(world ir.World, operation Operation) (OperationContract, error) {
	out := OperationContract{
		SchemaVersion: OperationContractSchemaVersion,
		Effect:        "read-only",
		Operation:     operation.ID,
		Kind:          operation.Kind,
		Target:        operation.Target,
		Origin:        operation.Origin,
		Concurrency:   operation.Concurrency,
		Binding:       operation.Binding,
		Autonomy:      operation.Autonomy,
		Basis:         operation.Basis,
		AuthorityLimits: []string{
			"contract-is-derived-from-the-same-world-as-the-surface",
			contractAuthorityLimit,
			"contract-states-no-update-scope-when-the-surface-derives-none",
		},
	}

	data, mapping, err := dataAndMapping(world, core.CanonicalID(operation.Target))
	if err != nil {
		return OperationContract{}, err
	}

	for _, attributeID := range operation.Inputs {
		out.Inputs = append(out.Inputs, fieldFor(data, mapping, core.CanonicalID(attributeID), true))
	}
	// Outputs are the target Data's attributes that the mapping stores. A read
	// returns stored columns only; a write answers with the Data.
	for _, attribute := range data.Attributes {
		if _, _, stored := columnAndStorage(mapping, attribute.ID); !stored {
			continue
		}
		out.Outputs = append(out.Outputs, fieldFor(data, mapping, attribute.ID, attribute.Required))
	}
	for _, attributeID := range surfaceKeyIDs(data, mapping) {
		out.BusinessKey = append(out.BusinessKey, fieldFor(data, mapping, attributeID, true))
	}
	for _, ruleID := range operation.Preconditions {
		if rule, ok := ruleFor(world, core.CanonicalID(ruleID)); ok {
			out.Rules = append(out.Rules, rule)
		}
	}
	if operation.Kind == "update" {
		out.UpdateScope = &UpdateScope{
			Derived: false,
			Reason:  "the operation surface names the business key and the expected-state comparison, not the attributes an update may change",
		}
	}
	if operation.Binding != "" {
		if capability, ok := capabilityFor(world, core.CanonicalID(operation.Binding)); ok {
			for _, outcome := range capability.Outcomes {
				out.Outcomes = append(out.Outcomes, ContractOutcome{Name: outcome.Name, Payload: outcome.Payload})
			}
		}
	}
	return out, nil
}

func dataAndMapping(world ir.World, dataID core.CanonicalID) (semantic.Data, persistence.Mapping, error) {
	var data semantic.Data
	exists := false
	for _, namespace := range world.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID == dataID {
				data, exists = candidate, true
				break
			}
		}
	}
	if !exists {
		return semantic.Data{}, persistence.Mapping{}, &ValidationFailure{
			Stage: StageLoad,
			Err:   fmt.Errorf("data %s of the operation target is not declared", dataID),
		}
	}
	var found *persistence.Mapping
	for i := range world.Persistence {
		mapping := world.Persistence[i]
		if mapping.SemanticData != dataID {
			continue
		}
		if found != nil {
			return semantic.Data{}, persistence.Mapping{}, &ValidationFailure{
				Stage: StageLoad,
				Err:   fmt.Errorf("data %s has more than one persistence mapping, so no contract can choose one", dataID),
			}
		}
		duplicate := mapping
		found = &duplicate
	}
	if found == nil {
		return data, persistence.Mapping{}, nil
	}
	return data, *found, nil
}

func fieldFor(data semantic.Data, mapping persistence.Mapping, attributeID core.CanonicalID, requiredDefault bool) ContractField {
	field := ContractField{Attribute: attributeID, Required: requiredDefault}
	for _, attribute := range data.Attributes {
		if attribute.ID != attributeID {
			continue
		}
		field.Type = attribute.TypeRef
		field.Required = attribute.Required || requiredDefault
		field.Immutable = attribute.Immutable
		field.Role = attribute.Role
		break
	}
	if column, storage, ok := columnAndStorage(mapping, attributeID); ok {
		field.Column = column
		field.Storage = storage
	}
	return field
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

// surfaceKeyIDs repeats the surface's key preference: the first candidate key
// by ID, else the persistence primary key.
func surfaceKeyIDs(data semantic.Data, mapping persistence.Mapping) []core.CanonicalID {
	keys := append([]semantic.CandidateKey(nil), data.CandidateKeys...)
	sort.Slice(keys, func(i, j int) bool { return keys[i].ID < keys[j].ID })
	if len(keys) > 0 && len(keys[0].Attributes) > 0 {
		return append([]core.CanonicalID(nil), keys[0].Attributes...)
	}
	return append([]core.CanonicalID(nil), mapping.PrimaryKey...)
}
