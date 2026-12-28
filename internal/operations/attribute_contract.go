package operations

import (
	"sort"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// AttributeContractSchemaVersion identifies the per-attribute half of one
// operation contract: for every attribute the operation takes or may change,
// what the World declares about its initial value, derivation, requiredness,
// editability, selection range, checks and related-row policy.
//
// It is a projection of the same World the operation contract reads, not a second
// meaning. Every facet states whether the World declared it ("declared") or not
// ("not-declared") together with the reason; a facet the World does not declare
// is reported, never invented. The contract carries no execution authority.
const AttributeContractSchemaVersion = "tei.operations.attribute-contract/v0"

// Facet states. "declared" means a declaration in the World states the facet.
// "not-declared" means no declaration states it, and Reason says so; it never
// means the opposite is true.
const (
	attributeFacetDeclared      = "declared"
	attributeFacetExplicitEmpty = "explicit-empty"
	attributeFacetNotDeclared   = "not-declared"
)

// Reason codes are a CLOSED set. A consumer branches on a code, not on the
// free-text Reason: prose may be reworded or translated without breaking a
// consumer that reads a code, and a code added here is a contract change a
// consumer can see. Reason stays for people; the code is the machine contract.
//
// The closed set is enumerated ONCE in attributeReasonCodeTable: code, meaning
// and group. The design document points at this table instead of copying the
// list a second time (ADR-0051 §2.5, #8534). "not-declared" keeps its meaning:
// no declaration exists, which is not "the facet is forbidden".
const (
	reasonNoValueClause              = "no-value-clause"
	reasonNoDerivationDeclaration    = "no-derivation-declaration"
	reasonNoRequirementDeclaration   = "no-requirement-declaration"
	reasonImmutableAttribute         = "immutable-attribute"
	reasonReadOperationWritesNothing = "read-operation-writes-nothing"
	reasonBusinessKeyNotAnEdit       = "business-key-not-an-edit"
	reasonNoUpdateScope              = "no-update-scope"
	reasonAttributeNotInUpdateScope  = "attribute-not-in-update-scope"
	reasonNoValueVocabulary          = "no-value-vocabulary"
	reasonNoMaxLength                = "no-max-length"
	reasonNoCheckRule                = "no-check-rule"
	reasonNoRelationKey              = "no-relation-key"
	reasonNoOnDeletePolicy           = "no-on-delete-policy"
	reasonNoBoundCapability          = "no-bound-capability"
	reasonNoEffectRuleForOperation   = "no-effect-rule-for-operation"
	// reasonUnsupportedOperationKind is the refusal for an operation kind the
	// closed set does not name. An unknown kind is never read as permission to
	// edit; it is stated as this gap instead (ADR-0051 §2.5, #8534).
	reasonUnsupportedOperationKind = "unsupported-operation-kind"
)

// The two groups partition the closed set: a code either reports a declaration
// the World does not state, or it reports this operation's refusal to edit.
const (
	attributeReasonGroupNoDeclaration = "no-declaration"
	attributeReasonGroupEditRefusal   = "edit-refusal"
)

// AttributeReasonCode is one entry of the closed vocabulary: the code a
// consumer branches on, the sentence the code means, and the group that says
// whether the code reports a missing declaration or an edit refusal.
type AttributeReasonCode struct {
	Code    string `json:"code"`
	Meaning string `json:"meaning"`
	Group   string `json:"group"`
}

// attributeReasonCodeTable is the single source of truth for the closed set. A
// code from outside it is a vocabulary change, not a silent string change; the
// design document's reason-code section is one line pointing here.
var attributeReasonCodeTable = []AttributeReasonCode{
	{Code: reasonAttributeNotInUpdateScope, Meaning: "the derived update scope does not name this attribute, so the operation is not stated as writing it", Group: attributeReasonGroupEditRefusal},
	{Code: reasonBusinessKeyNotAnEdit, Meaning: "the business key identifies the row; a write operation does not change it", Group: attributeReasonGroupEditRefusal},
	{Code: reasonImmutableAttribute, Meaning: "the attribute is declared immutable, so no operation may write it", Group: attributeReasonGroupEditRefusal},
	{Code: reasonNoBoundCapability, Meaning: "the operation declares no bound capability, so no effect rule can be read for it", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoCheckRule, Meaning: "no validation rule the operation must satisfy names this attribute", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoDerivationDeclaration, Meaning: "no declaration states that this attribute's value is computed from other values", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoEffectRuleForOperation, Meaning: "the bound capability declares no effect rule, so no related-update intent names this operation", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoMaxLength, Meaning: "the attribute declares no max-length, so no character limit is stated", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoOnDeletePolicy, Meaning: "the relation using this attribute as a key declares no on-delete policy", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoRelationKey, Meaning: "no relation of this data declares this attribute as a key", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoRequirementDeclaration, Meaning: "neither the attribute, the operation input, nor the business key requires this attribute", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoUpdateScope, Meaning: "the contract derives no update scope, so no attribute is stated as writable", Group: attributeReasonGroupEditRefusal},
	{Code: reasonNoValueClause, Meaning: "the attribute declares no value clause, so there is no initial value to propose", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonNoValueVocabulary, Meaning: "the declared type states no value vocabulary, so no selection range is stated", Group: attributeReasonGroupNoDeclaration},
	{Code: reasonReadOperationWritesNothing, Meaning: "this kind only reads; it declares no write", Group: attributeReasonGroupEditRefusal},
	{Code: reasonUnsupportedOperationKind, Meaning: "the operation kind is not one this contract reads, so it is not read as permission to edit", Group: attributeReasonGroupEditRefusal},
}

// AttributeReasonCodes lists every reason code this derivation may emit, in
// report order. A consumer that branches on a code reads this set, so a new
// reason is a visible vocabulary change rather than a silent string change.
func AttributeReasonCodes() []string {
	out := make([]string, 0, len(attributeReasonCodeTable))
	for _, entry := range attributeReasonCodeTable {
		out = append(out, entry.Code)
	}
	return out
}

// AttributeContract is the set of per-attribute facets of one operation. It is
// carried inside OperationContract and read by the form, the dialogue channel and
// the API projection, so the three consumers cannot disagree about one attribute.
type AttributeContract struct {
	SchemaVersion string `json:"schemaVersion"`
	// Effect states that this derivation is a read model; it grants nothing.
	Effect string `json:"effect"`
	// Attributes is ordered by canonical attribute ID, so the document is
	// deterministic and two readings of the same World compare byte for byte.
	Attributes []AttributeOperationContract `json:"attributes"`
	// RelatedUpdateEffects is the operation-level related-update intent the World
	// declares through EffectRule. Per-attribute facets carry the relation's
	// on-delete (delete) policy only; an update-time related-row policy is not
	// read out of that deletion policy.
	RelatedUpdateEffects RelatedUpdateEffectsFacet `json:"relatedUpdateEffects"`
	AuthorityLimits      []string                  `json:"authorityLimits"`
}

// RelatedUpdateEffectsFacet is the operation-level half of "related updates": the
// EffectRule declarations whose OnCapability is the capability the operation is
// bound to. It is an operation facet, not an attribute facet, because an
// EffectRule declares what runs around a capability and does not name which
// attribute change triggers it.
type RelatedUpdateEffectsFacet struct {
	State      string               `json:"state"`
	Reason     string               `json:"reason,omitempty"`
	ReasonCode string               `json:"reasonCode,omitempty"`
	Rules      []DeclaredEffectRule `json:"rules,omitempty"`
}

// DeclaredEffectRule is one EffectRule as the contract reads it. It is copied from
// the declaration; the contract does not claim the rule ran or was received.
type DeclaredEffectRule struct {
	ID            core.CanonicalID `json:"id"`
	OnCapability  core.CanonicalID `json:"onCapability"`
	Stage         string           `json:"stage,omitempty"`
	EffectKind    string           `json:"effectKind"`
	EffectData    core.CanonicalID `json:"effectData"`
	ViaCapability core.CanonicalID `json:"viaCapability,omitempty"`
	OnFailure     string           `json:"onFailure,omitempty"`
}

// AttributeOperationContract is the contract for one attribute of one operation.
// Name is the transport name a screen, the CLI and the API body use.
type AttributeOperationContract struct {
	Attribute      core.CanonicalID    `json:"attribute"`
	Name           core.LocalName      `json:"name"`
	Type           core.CanonicalID    `json:"type,omitempty"`
	InitialValue   InitialValueFacet   `json:"initialValue"`
	Derivation     DerivationFacet     `json:"derivation"`
	Required       RequiredFacet       `json:"required"`
	Editable       EditableFacet       `json:"editable"`
	SelectionRange SelectionRangeFacet `json:"selectionRange"`
	Checks         ChecksFacet         `json:"checks"`
	OnDelete       OnDeleteFacet       `json:"onDelete"`
}

// InitialValueFacet is the declared initial value of an attribute. State is
// "not-declared" when the attribute states no `value` clause, "explicit-empty"
// when it states an empty one, and "declared" otherwise.
//
// The `value` clause is an input suggestion for a new record. It is not a stored
// default (no DEFAULT is emitted) and not an allowed-value constraint (the value
// is not the only value the attribute may hold); the authority limits say so.
type InitialValueFacet struct {
	State  string `json:"state"`
	Value  string `json:"value,omitempty"`
	Source string `json:"source,omitempty"`
	// Reason and ReasonCode are set when State is not-declared. The code is the
	// machine-readable "why"; the reason is for people.
	Reason     string `json:"reason,omitempty"`
	ReasonCode string `json:"reasonCode,omitempty"`
}

// DerivationFacet states whether the World declares that the attribute's value is
// computed from other values. No declaration states that today, so the facet
// reports the gap instead of inventing a computation.
type DerivationFacet struct {
	State      string `json:"state"`
	Reason     string `json:"reason,omitempty"`
	ReasonCode string `json:"reasonCode,omitempty"`
}

// RequiredFacet states the attribute is required and where that requirement comes
// from. Sources are the declarations that ask for a value: "attribute",
// "operation-input", "business-key". It carries no state: whether a requirement
// exists is the bool and the sources, and a missing one is named by ReasonCode
// (ADR-0051 §2.2, #8534).
type RequiredFacet struct {
	Required bool     `json:"required"`
	Sources  []string `json:"sources,omitempty"`
	// Reason and ReasonCode explain a not-required attribute; required=true has
	// no gap to name because the sources say what asked for the value.
	Reason     string `json:"reason,omitempty"`
	ReasonCode string `json:"reasonCode,omitempty"`
}

// EditableFacet states whether this operation may write the attribute's stored
// value. Editable=false does not mean a screen must not accept a value: a read
// operation's key is typed by the caller although the operation writes nothing.
// It carries no state: the bool says the answer and the reason codes name the
// declarations that made it (ADR-0051 §2.2, #8534). Reasons and ReasonCodes are
// aligned (Reasons[i] explains ReasonCodes[i]).
type EditableFacet struct {
	Editable    bool     `json:"editable"`
	Reasons     []string `json:"reasons,omitempty"`
	ReasonCodes []string `json:"reasonCodes,omitempty"`
}

// SelectionRangeFacet states the value vocabulary the attribute's declared type
// declares and the character limit the attribute declares. Both are declarations;
// a missing one is "not-declared", not an empty allowed set. ReasonCodes lists
// which declaration is missing: a facet can miss the vocabulary and the width.
type SelectionRangeFacet struct {
	State       string   `json:"state"`
	Values      []string `json:"values,omitempty"`
	MaxLength   *int     `json:"maxLength,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	ReasonCodes []string `json:"reasonCodes,omitempty"`
}

// ChecksFacet lists the operation's validation rules that name this attribute.
// Rule is the same rule the operation contract carries; Role says whether the
// attribute is the constrained one ("constrains") or the attribute whose value
// the rule reads ("reads").
type ChecksFacet struct {
	State      string           `json:"state"`
	Reason     string           `json:"reason,omitempty"`
	ReasonCode string           `json:"reasonCode,omitempty"`
	Rules      []AttributeCheck `json:"rules,omitempty"`
}

// AttributeCheck is one validation rule as it touches one attribute. Role is one
// of the closed set constrains / reads: the attribute's own value is constrained,
// or the attribute is read by the rule as the second subject.
type AttributeCheck struct {
	ID       core.CanonicalID `json:"id"`
	Kind     string           `json:"kind"`
	Relation core.CanonicalID `json:"relation,omitempty"`
	Role     string           `json:"role"`
}

const (
	attributeCheckConstrains = "constrains"
	attributeCheckReads      = "reads"
)

// OnDeleteFacet states the related-row policy the World declares for attributes
// that a Relation uses as a key. The World declares `on-delete` only: it says
// what a related delete does, not what an update does. A relation with no
// `on-delete` is carried with OnDeleteState "not-declared"; the facet is not
// silently read as an empty policy. The name says what it reads: the earlier
// name `relatedUpdates` suggested an update policy the declaration does not
// state, and that name now belongs to RelatedUpdateEffects (ADR-0051 §2.5, #8534).
type OnDeleteFacet struct {
	State       string                 `json:"state"`
	Reason      string                 `json:"reason,omitempty"`
	ReasonCodes []string               `json:"reasonCodes,omitempty"`
	Relations   []RelationUpdatePolicy `json:"relations,omitempty"`
}

// RelationUpdatePolicy is one declared related-row policy for one relation. When
// OnDeleteState is not-declared, OnDeleteReasonCode says which declaration is
// missing; a relation without an on-delete policy is a stated gap, not an empty
// policy that reads like "nothing happens on delete".
type RelationUpdatePolicy struct {
	Relation           core.CanonicalID `json:"relation"`
	Target             core.CanonicalID `json:"target"`
	Cardinality        string           `json:"cardinality,omitempty"`
	OnDelete           string           `json:"onDelete,omitempty"`
	OnDeleteState      string           `json:"onDeleteState"`
	OnDeleteReasonCode string           `json:"onDeleteReasonCode,omitempty"`
}

// AttributeContractAuthorityLimits is the fixed set of statements this derivation
// makes about its own authority. A facet never grants a write, a default, an
// allowed-value constraint or a database policy.
func AttributeContractAuthorityLimits() []string {
	return []string{
		"attribute-contract-is-derived-from-the-same-world-as-the-operation-contract",
		"attribute-contract-is-not-execution-authority",
		"initial-value-is-an-input-suggestion-not-a-stored-default-or-an-allowed-value",
		"not-declared-states-that-no-declaration-exists-not-that-the-facet-is-forbidden",
		"reason-codes-are-a-closed-set-and-free-text-reasons-are-not-a-machine-contract",
		"related-row-policy-is-declared-intent-not-proof-that-a-provider-enforces-it",
		"related-update-effects-are-declared-intent-not-proof-that-a-provider-ran-them",
	}
}

// attributeContractFor derives the per-attribute contract of one operation from
// the World and the operation contract it belongs to. It reads the same
// declarations the contract already read, so a facet cannot disagree with the
// field it describes.
func attributeContractFor(world ir.World, contract OperationContract, data semantic.Data) *AttributeContract {
	attributes := make(map[core.CanonicalID]semantic.Attribute, len(data.Attributes))
	for _, attribute := range data.Attributes {
		attributes[attribute.ID] = attribute
	}
	values := typeValueIndex(world)

	keyed := map[core.CanonicalID]bool{}
	for _, field := range contract.BusinessKey {
		keyed[field.Attribute] = true
	}
	inputs := map[core.CanonicalID]ContractField{}
	for _, field := range contract.Inputs {
		if field.Role == "detail-set" {
			// A detail set is a relation, not an attribute; its rows carry the
			// target Data's attributes and are not facets of the header.
			continue
		}
		inputs[field.Attribute] = field
	}
	scope := map[core.CanonicalID]bool{}
	if contract.UpdateScope != nil && contract.UpdateScope.Derived {
		for _, attributeID := range contract.UpdateScope.Attributes {
			scope[attributeID] = true
		}
	}

	ids := make([]core.CanonicalID, 0, len(inputs)+len(scope)+len(keyed))
	for attributeID := range inputs {
		ids = append(ids, attributeID)
	}
	for attributeID := range scope {
		ids = append(ids, attributeID)
	}
	for attributeID := range keyed {
		ids = append(ids, attributeID)
	}
	ids = dedupeIDs(ids)
	out := &AttributeContract{
		SchemaVersion:        AttributeContractSchemaVersion,
		Effect:               "read-only",
		RelatedUpdateEffects: relatedUpdateEffectsFacet(world, contract.Binding),
		AuthorityLimits:      AttributeContractAuthorityLimits(),
	}
	for _, attributeID := range ids {
		attribute, ok := attributes[attributeID]
		if !ok {
			// An attribute the Data does not declare cannot be given facets: its
			// meaning is not in this World, and inventing one would be a second
			// definition. The operation contract reports the field itself.
			continue
		}
		name, ok := localNameFor(attributeID)
		if !ok {
			continue
		}
		field := inputs[attributeID]
		facet := AttributeOperationContract{
			Attribute:      attributeID,
			Name:           name,
			Type:           attribute.TypeRef,
			InitialValue:   initialValueFacet(attribute),
			Derivation:     derivationFacet(),
			Required:       requiredFacet(attribute, field, keyed[attributeID]),
			Editable:       editableFacet(attribute, contract, attributeID, keyed[attributeID], inputs, scope),
			SelectionRange: selectionRangeFacet(attribute, values),
			Checks:         checksFacet(contract, attributeID),
			OnDelete:       onDeleteFacet(data, attributeID),
		}
		out.Attributes = append(out.Attributes, facet)
	}
	sort.Slice(out.Attributes, func(i, j int) bool {
		return out.Attributes[i].Attribute < out.Attributes[j].Attribute
	})
	return out
}

// initialValueFacet reads the attribute's `value` clause tri-state. A nil pointer
// is "not-declared", a pointer to an empty string is "explicit-empty" and any
// other pointer is "declared".
func initialValueFacet(attribute semantic.Attribute) InitialValueFacet {
	if attribute.Value == nil {
		return InitialValueFacet{
			State:      attributeFacetNotDeclared,
			Reason:     "the attribute declares no value clause, so there is no initial value to propose",
			ReasonCode: reasonNoValueClause,
		}
	}
	if *attribute.Value == "" {
		return InitialValueFacet{State: attributeFacetExplicitEmpty, Source: "attribute-value-clause"}
	}
	return InitialValueFacet{State: attributeFacetDeclared, Value: *attribute.Value, Source: "attribute-value-clause"}
}

// derivationFacet reports that the World declares no computed value for any
// attribute. Adding a "computed" declaration is a separate design decision; this
// derivation does not guess one from the presence of a rule or an operator.
func derivationFacet() DerivationFacet {
	return DerivationFacet{
		State:      attributeFacetNotDeclared,
		Reason:     "no declaration states that this attribute's value is computed from other values; a rule that checks a value is not a declaration that computes it",
		ReasonCode: reasonNoDerivationDeclaration,
	}
}

// requiredFacet combines the attribute's own requirement with the operation's
// required input and the business key, keeping the sources visible instead of
// collapsing them into one flag.
func requiredFacet(attribute semantic.Attribute, input ContractField, key bool) RequiredFacet {
	sources := make([]string, 0, 3)
	if attribute.Required {
		sources = append(sources, "attribute")
	}
	if input.Attribute != "" && input.Required {
		sources = append(sources, "operation-input")
	}
	if key {
		sources = append(sources, "business-key")
	}
	required := len(sources) > 0
	facet := RequiredFacet{Required: required, Sources: sources}
	if !required {
		facet.Reason = "neither the attribute, the operation input, nor the business key requires this attribute"
		facet.ReasonCode = reasonNoRequirementDeclaration
	}
	return facet
}

// requiredValueSources reports whether the required sources ask for a value
// that cannot be empty. "operation-input" asks for the request item itself and
// is stated by the API's required array; a create input the operation alone
// names may still be sent empty (date and number as NULL, text as empty text).
// Only the attribute's own requirement and the business key require a value.
func requiredValueSources(sources []string) bool {
	for _, source := range sources {
		if source == "attribute" || source == "business-key" {
			return true
		}
	}
	return false
}

// editableFacet states whether the operation may write the attribute's stored
// value, from the write basis of each kind (ADR-0051 §2.5):
//
//   - list and read cannot save; their key is an identifying input, not an edit.
//   - create may write the inputs it takes.
//   - update writes only the attributes its derived scope names, never the key.
//   - save_collection's header inputs are the key and the detail set; the key
//     identifies the row and the detail rows are not header attributes, so no
//     header attribute is stated as writable.
//   - an operation kind outside that closed set is not read as allowed: it is
//     refused with unsupported-operation-kind.
//
// An immutable attribute is never written, whatever the operation kind.
func editableFacet(attribute semantic.Attribute, contract OperationContract, attributeID core.CanonicalID, key bool, inputs map[core.CanonicalID]ContractField, scope map[core.CanonicalID]bool) EditableFacet {
	var reasons, codes []string
	editable := true
	deny := func(reason, code string) {
		editable = false
		reasons = append(reasons, reason)
		codes = append(codes, code)
	}
	if attribute.Immutable {
		deny("the attribute is declared immutable", reasonImmutableAttribute)
	}
	switch contract.Kind {
	case "list", "read":
		deny("the operation only reads; it declares no write", reasonReadOperationWritesNothing)
	case "create":
		// Every input a create takes is an edit it may apply; the input set is
		// the write basis, and the facets are built from that same set.
	case "update":
		if key {
			deny("the business key identifies the row; an update does not change it", reasonBusinessKeyNotAnEdit)
		}
		// A key is already not an edit; the scope gap is reported only for the
		// attributes whose editability would otherwise be read as allowed.
		if editable {
			switch {
			case contract.UpdateScope == nil || !contract.UpdateScope.Derived:
				deny("the contract derives no update scope, so no attribute is stated as writable", reasonNoUpdateScope)
			case !scope[attributeID]:
				deny("the derived update scope does not name this attribute", reasonAttributeNotInUpdateScope)
			}
		}
	case "save_collection":
		// The header inputs of a save_collection are the key and the detail
		// set. A key names the row it saves; the detail rows are target-Data
		// attributes, not header attributes, so the header states no edit here.
		if key {
			deny("the business key identifies the row a save_collection saves under; it is not a header edit", reasonBusinessKeyNotAnEdit)
		} else if editable {
			deny("a save_collection's header inputs are the key and the detail set, so no header attribute is stated as writable", reasonNoUpdateScope)
		}
	default:
		deny("the operation kind is not one this contract reads, so it is not read as permission to edit", reasonUnsupportedOperationKind)
	}
	if len(reasons) == 0 {
		reasons, codes = nil, nil
	}
	return EditableFacet{Editable: editable, Reasons: reasons, ReasonCodes: codes}
}

// selectionRangeFacet reads the declared value vocabulary of the attribute's type
// and the attribute's declared character limit. The vocabulary is read from the
// declared type itself, the same way the API projection reads it: an alias that
// carries values states them on the alias.
func selectionRangeFacet(attribute semantic.Attribute, values map[core.CanonicalID][]string) SelectionRangeFacet {
	facet := SelectionRangeFacet{State: attributeFacetNotDeclared}
	if declared := values[attribute.TypeRef]; len(declared) > 0 {
		facet.Values = append([]string(nil), declared...)
		facet.State = attributeFacetDeclared
	}
	if attribute.MaxLength != nil {
		width := *attribute.MaxLength
		facet.MaxLength = &width
		facet.State = attributeFacetDeclared
	}
	if facet.State == attributeFacetNotDeclared {
		facet.Reason = "the declared type states no value vocabulary and the attribute states no max-length, so no selection range is declared"
		facet.ReasonCodes = []string{reasonNoValueVocabulary, reasonNoMaxLength}
	}
	return facet
}

// checksFacet lists the operation's rules that name the attribute, either as the
// constrained attribute or as the second attribute the rule reads. Rules the
// operation does not carry as preconditions are not shown here: the operation
// contract is the selection.
func checksFacet(contract OperationContract, attributeID core.CanonicalID) ChecksFacet {
	var rules []AttributeCheck
	for _, rule := range contract.Rules {
		if rule.Attribute == attributeID {
			rules = append(rules, AttributeCheck{ID: rule.ID, Kind: rule.Kind, Relation: rule.Relation, Role: attributeCheckConstrains})
			continue
		}
		if rule.Compared == attributeID {
			rules = append(rules, AttributeCheck{ID: rule.ID, Kind: rule.Kind, Relation: rule.Relation, Role: attributeCheckReads})
			continue
		}
		if rule.GroupBy == attributeID {
			rules = append(rules, AttributeCheck{ID: rule.ID, Kind: rule.Kind, Relation: rule.Relation, Role: attributeCheckReads})
		}
	}
	if len(rules) == 0 {
		return ChecksFacet{
			State:      attributeFacetNotDeclared,
			Reason:     "no validation rule the operation must satisfy names this attribute",
			ReasonCode: reasonNoCheckRule,
		}
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].ID != rules[j].ID {
			return rules[i].ID < rules[j].ID
		}
		return rules[i].Role < rules[j].Role
	})
	return ChecksFacet{State: attributeFacetDeclared, Rules: rules}
}

// onDeleteFacet reads the relations of the owning Data that use the attribute as
// a source key, and the `on-delete` policy each declares. The declaration states
// what a related delete does. It does not state what an update to the related row
// does, so the facet never reads an update policy out of it.
func onDeleteFacet(data semantic.Data, attributeID core.CanonicalID) OnDeleteFacet {
	var relations []RelationUpdatePolicy
	for _, relation := range data.Relations {
		for _, key := range relation.Keys {
			if key.SourceAttribute != attributeID {
				continue
			}
			policy := RelationUpdatePolicy{
				Relation:    relation.ID,
				Target:      relation.Target,
				Cardinality: string(relation.Cardinality),
			}
			if relation.OnDelete != "" {
				policy.OnDelete = relation.OnDelete
				policy.OnDeleteState = attributeFacetDeclared
			} else {
				policy.OnDeleteState = attributeFacetNotDeclared
				policy.OnDeleteReasonCode = reasonNoOnDeletePolicy
			}
			relations = append(relations, policy)
			break
		}
	}
	if len(relations) == 0 {
		return OnDeleteFacet{
			State:       attributeFacetNotDeclared,
			Reason:      "no relation of this data declares this attribute as a key, so no on-delete policy names it",
			ReasonCodes: []string{reasonNoRelationKey},
		}
	}
	declared := false
	for _, relation := range relations {
		if relation.OnDeleteState == attributeFacetDeclared {
			declared = true
			break
		}
	}
	state := attributeFacetNotDeclared
	reason := "the relation(s) using this attribute as a key declare no on-delete policy; the facet states that gap instead of an empty policy"
	var codes []string
	if declared {
		state = attributeFacetDeclared
		reason = ""
	} else {
		codes = []string{reasonNoOnDeletePolicy}
	}
	sort.Slice(relations, func(i, j int) bool { return relations[i].Relation < relations[j].Relation })
	return OnDeleteFacet{State: state, Reason: reason, ReasonCodes: codes, Relations: relations}
}

// relatedUpdateEffectsFacet reads the EffectRule declarations bound to the
// capability the operation runs through. An operation with no binding, or a
// binding with no rule, states the gap with a reason code instead of an empty
// list: an empty list would read like "this operation has no related effects".
func relatedUpdateEffectsFacet(world ir.World, binding string) RelatedUpdateEffectsFacet {
	if binding == "" {
		return RelatedUpdateEffectsFacet{
			State:      attributeFacetNotDeclared,
			Reason:     "the operation declares no bound capability, so no effect rule can be read for it",
			ReasonCode: reasonNoBoundCapability,
		}
	}
	var rules []DeclaredEffectRule
	for _, namespace := range world.Semantics {
		for _, rule := range namespace.EffectRules {
			if string(rule.OnCapability) != binding {
				continue
			}
			rules = append(rules, DeclaredEffectRule{
				ID:            rule.ID,
				OnCapability:  rule.OnCapability,
				Stage:         rule.Stage,
				EffectKind:    string(rule.EffectKind),
				EffectData:    rule.EffectData,
				ViaCapability: rule.ViaCapability,
				OnFailure:     rule.OnFailure,
			})
		}
	}
	if len(rules) == 0 {
		return RelatedUpdateEffectsFacet{
			State:      attributeFacetNotDeclared,
			Reason:     "the bound capability declares no effect rule, so no related-update intent names this operation",
			ReasonCode: reasonNoEffectRuleForOperation,
		}
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return RelatedUpdateEffectsFacet{State: attributeFacetDeclared, Rules: rules}
}

// attributeContractFacets indexes the contract's attributes for consumers that
// carry one field at a time (the form, the dialogue channel, the API projection).
func attributeContractFacets(contract OperationContract) map[core.CanonicalID]AttributeOperationContract {
	if contract.AttributeContract == nil {
		return nil
	}
	out := make(map[core.CanonicalID]AttributeOperationContract, len(contract.AttributeContract.Attributes))
	for _, facet := range contract.AttributeContract.Attributes {
		out[facet.Attribute] = facet
	}
	return out
}

// readOnlyForFacet renders the facet for a form control. A read operation's key is
// typed by the caller even though the operation writes nothing, and a create
// takes the first value of a required immutable attribute even though no later
// update may change it. "Not writable" is not the same as "the control refuses
// input". Every other operation shows a control as read-only exactly when the
// contract states the attribute is not writable by it.
func readOnlyForFacet(facet AttributeOperationContract, kind string) bool {
	if kind == "read" || kind == "create" {
		return false
	}
	return !facet.Editable.Editable
}

// OperationKinds is the closed set of operation kinds this package reads, in
// report order. A kind outside it is not read as a standard operation: the
// attribute contract states unsupported-operation-kind, and `tei validate`
// rejects a derived operation whose kind is outside the set (ADR-0051 §2.5,
// #8534). Declared commands are in the set because they are listed on the
// surface; a command's standard-operation contract is refused separately.
var OperationKinds = []string{"list", "read", "create", "update", "save_collection", "command"}

// operationKindsClosedSet indexes OperationKinds for the membership tests below.
var operationKindsClosedSet = func() map[string]bool {
	out := make(map[string]bool, len(OperationKinds))
	for _, kind := range OperationKinds {
		out[kind] = true
	}
	return out
}()

// IsKnownOperationKind reports whether kind is in the closed set. The test reads
// this set instead of keeping a second list, so a new kind is a visible
// vocabulary change.
func IsKnownOperationKind(kind string) bool {
	return operationKindsClosedSet[kind]
}

// OperationKindsOutsideTheSet lists the operations of one surface whose kind is
// outside the closed set, as "operation kind=..." strings in operation order.
// It is the check `tei validate` runs so an unregistered kind cannot be silently
// read as a standard operation.
func OperationKindsOutsideTheSet(ops []Operation) []string {
	var out []string
	for _, op := range ops {
		if IsKnownOperationKind(op.Kind) {
			continue
		}
		out = append(out, op.ID+" kind="+op.Kind)
	}
	return out
}
