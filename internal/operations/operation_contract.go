package operations

import (
	"fmt"
	"sort"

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
	// DetailSet is the multi-level part of a save_collection operation. It names
	// the rows the operation replaces and carries the rules that govern them, and
	// it states plainly when the detail-set guard was not derived. It is absent
	// for every operation that saves one Data.
	DetailSet *DetailSetContract `json:"detailSet,omitempty"`
	// Concurrency names how a concurrent change is detected; empty means the
	// contract derived no method, which is a gap rather than "last write wins".
	Concurrency     string            `json:"concurrency,omitempty"`
	Outcomes        []ContractOutcome `json:"outcomes,omitempty"`
	Binding         string            `json:"binding,omitempty"`
	Autonomy        string            `json:"autonomy,omitempty"`
	Basis           string            `json:"basis,omitempty"`
	AuthorityLimits []string          `json:"authorityLimits"`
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
	// DigestSource says where a caller obtains the value of DigestInput. A
	// required input without a source is a field no caller can fill, so the two
	// are published together. The value refers to fields this contract already
	// carries (Binding, Relation, BusinessKey) instead of copying them, and the
	// reason states that no derived read operation returns the digest.
	DigestSource       string `json:"digestSource,omitempty"`
	DigestSourceReason string `json:"digestSourceReason,omitempty"`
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
	// detailDigestSourceBinding means the digest is computed by the provider of
	// the operation's Binding over the rows of DetailSet.Relation that belong to
	// the header named by BusinessKey, read before the save. It is the same
	// provider that compares the digest, so the read and the comparison cannot
	// disagree on the serialisation.
	detailDigestSourceBinding       = "binding"
	detailDigestSourceBindingReason = "the provider of the bound capability computes the digest over the detail rows of the header named by the business key; the caller reads it from that provider before the save and states it unchanged. No derived read operation returns it, so the contract names the provider instead of a read"
	// detailDigestNameCollision is the guard reason when the fixed input name is
	// already a local name of the header Data. A form posts local names, so
	// publishing the input would make one posted name mean two things.
	detailDigestNameCollision = "the bound capability declares detailGuard digest, but the header Data already declares an attribute or relation named detail_digest, so the contract cannot name the digest input without ambiguity; the guard cannot be satisfied until one of them is renamed"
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
			return contractForOperation(world, applicationID, surface.Operations[i])
		}
	}
	// An operation belongs to the application the caller selected. Do not
	// search other applications: that would return a valid-looking contract for
	// a different selection and could misbind a generated form or navigation.
	return OperationContract{}, &ValidationFailure{
		Stage: StageLoad,
		Err:   fmt.Errorf("operation %s is not derived for application %s", operationID, applicationID),
	}
}

func contractForOperation(world ir.World, applicationID core.CanonicalID, operation Operation) (OperationContract, error) {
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
		out.UpdateScope = updateScopeFor(world, applicationID, data, mapping)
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
				if headerDeclaresLocalName(header, detailDigestInput) {
					out.GuardReason = detailDigestNameCollision
				} else {
					out.DigestInput = detailDigestInput
					out.DigestSource = detailDigestSourceBinding
					out.DigestSourceReason = detailDigestSourceBindingReason
				}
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

// headerDeclaresLocalName reports whether an attribute or a relation of the
// header Data has the given local name, which is the name a form posts.
func headerDeclaresLocalName(header semantic.Data, name core.LocalName) bool {
	for _, attribute := range header.Attributes {
		if local, ok := localNameFor(attribute.ID); ok && local == name {
			return true
		}
	}
	for _, relation := range header.Relations {
		if local, ok := localNameFor(relation.ID); ok && local == name {
			return true
		}
	}
	return false
}

func ruleForValidation(rule semantic.Validation) ContractRule {
	return ContractRule{
		ID:        rule.ID,
		Kind:      string(rule.Kind),
		Attribute: rule.Attribute,
		Relation:  rule.Relation,
	}
}
