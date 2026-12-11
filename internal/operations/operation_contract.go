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
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Operation     string `json:"operation"`
	Kind          string `json:"kind"`
	Target        string `json:"target"`
	Origin        string `json:"origin"`
	// OverriddenBy names the declared Pattern that replaced the derived
	// operation when origin is "overridden". It is copied from the surface so a
	// consumer can find the authored route without reading the surface.
	OverriddenBy string          `json:"overriddenBy,omitempty"`
	Inputs       []ContractField `json:"inputs,omitempty"`
	Outputs      []ContractField `json:"outputs,omitempty"`
	BusinessKey  []ContractField `json:"businessKey,omitempty"`
	Rules        []ContractRule  `json:"rules,omitempty"`
	// UpdateScope is what an update may change. The surface derives none today,
	// so the field is present with derived=false instead of absent (an absent
	// field would read like "everything may change").
	UpdateScope *UpdateScope `json:"updateScope,omitempty"`
	// AttributeContract is the per-attribute half of this contract: for every
	// attribute the operation takes or may change, the facets derived from the
	// World (initial value, derivation, required, editable, selection range,
	// checks and related-row policy). The form, the dialogue channel and the API
	// projection read this one value, so they cannot disagree about an attribute.
	AttributeContract *AttributeContract `json:"attributeContract,omitempty"`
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
		OverriddenBy:  operation.OverriddenBy,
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

	// A declared command names a business procedure (a capability), not a data
	// with a standard operation. It has no derived contract: saying "the data
	// of the operation target is not declared" would blame the data when the
	// real reason is that this operation was authored, not derived.
	if operation.Kind == "command" {
		return OperationContract{}, &ValidationFailure{
			Stage: StageLoad,
			Err: fmt.Errorf(
				"operation %s is a declared command on capability %s (basis %q); a standard-operation contract is not derived for a declaration with no data effect",
				operation.ID, operation.Target, operation.Basis,
			),
		}
	}
	// A declared operation has no derivation to fall back on for its physical
	// shape. The contract is built from a persistence mapping, so the mapping
	// must be one the application can actually reach: a mapping in another
	// database would produce a contract the application cannot execute.
	if operation.Origin == "declared" && !persistenceReachable(world, applicationID, core.CanonicalID(operation.Target)) {
		return OperationContract{}, &ValidationFailure{
			Stage: StageLoad,
			Err: fmt.Errorf(
				"operation %s is declared (basis %q) and no persistence mapping for %s is reachable through application %s's database aliases; a standard contract would describe storage the application cannot reach",
				operation.ID, operation.Basis, operation.Target, applicationID,
			),
		}
	}

	data, mapping, err := dataAndMapping(world, core.CanonicalID(operation.Target))
	if err != nil {
		if operation.Origin == "declared" {
			return OperationContract{}, &ValidationFailure{
				Stage: StageLoad,
				Err: fmt.Errorf(
					"operation %s is declared (basis %q) and has no derived contract: %w",
					operation.ID, operation.Basis, err,
				),
			}
		}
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
	// The attribute facets are derived last: editability reads the update scope,
	// which is already stated above, so the facet and the scope cannot disagree.
	out.AttributeContract = attributeContractFor(world, out, data)
	return out, nil
}

// persistenceReachable reports whether the application can reach a persistence
// mapping for the data through one of its database aliases. It is the same
// reachability the derivation uses, so a declared operation cannot receive a
// contract from a mapping the application does not alias.
func persistenceReachable(world ir.World, applicationID, dataID core.CanonicalID) bool {
	var app *application.Application
	for i := range world.Applications {
		if world.Applications[i].ID == applicationID {
			app = &world.Applications[i]
			break
		}
	}
	if app == nil {
		return false
	}
	for _, alias := range app.Databases {
		for _, mapping := range persistenceForDatabase(world.Persistence, alias.TargetDatabase) {
			if mapping.SemanticData == dataID {
				return true
			}
		}
	}
	return false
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
