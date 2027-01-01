package operations

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// OperationFormSchemaVersion identifies the screen-facing read model derived from
// ONE operation contract. It is a projection of the contract, not a second
// meaning: labels, required flags, defaults and outcomes all come from the same
// World the surface and the contract read.
const OperationFormSchemaVersion = "tei.operations.operation-form/v0"

// OperationForm is what a screen needs to build one form for one operation
// without resolving any meaning of its own.
type OperationForm struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	Operation     string `json:"operation"`
	Title         string `json:"title"`
	Kind          string `json:"kind"`
	Target        string `json:"target"`
	// Origin and OverriddenBy are carried from the contract so a screen can say
	// that a declaration replaced the derived operation and which one it was,
	// instead of presenting the derivation as the authored route.
	Origin       string           `json:"origin"`
	OverriddenBy string           `json:"overriddenBy,omitempty"`
	Fields       []FormField      `json:"fields,omitempty"`
	Actions      []FormAction     `json:"actions,omitempty"`
	Messages     []FormMessage    `json:"messages,omitempty"`
	BusinessKey  []core.LocalName `json:"businessKey,omitempty"`
	// Binding is the capability that executes this operation, when the
	// workspace declares one. It is carried unchanged from the contract so a
	// screen can tell a write it may offer to run from one with no executor.
	// The form itself stays a read projection: the binding says who WOULD run,
	// not that running is authorised.
	Binding string `json:"binding,omitempty"`
	// UpdateScope is carried unchanged from the contract so a screen cannot
	// present an editable form for an update whose scope was never derived.
	UpdateScope *UpdateScope `json:"updateScope,omitempty"`
	// FixedInputs are carried from the contract. They are values the server
	// binds from a transition declaration, not caller choices; the matching
	// fields below are read-only and carry FixedValue.
	FixedInputs []FixedInput `json:"fixedInputs,omitempty"`
	// ReadPreconditions names the displayed-read inputs the API also reserves:
	// expectedVersion and expected. They are values the caller read before the
	// update, not new writable choices; readPreconditionsFor names which fields
	// the expected object carries and whether the API requires it.
	ReadPreconditions []ReadPrecondition `json:"readPreconditions,omitempty"`
	// DetailSet is carried unchanged from the contract so a screen cannot present
	// a multi-level save as detail-guarded when the contract states no guard.
	DetailSet *DetailSetContract `json:"detailSet,omitempty"`
	// RelatedUpdateEffects is the operation-level related-update intent carried
	// from the contract's attribute contract. The effects are declared for the
	// operation (around its bound capability), not for one attribute.
	RelatedUpdateEffects *RelatedUpdateEffectsFacet `json:"relatedUpdateEffects,omitempty"`
	AuthorityLimits      []string                   `json:"authorityLimits"`
}

// FormField is one input control a screen renders.
type FormField struct {
	// Attribute preserves the contract identity; Name remains the transport name.
	// Synthetic inputs such as a detail digest have no attribute identity.
	Attribute core.CanonicalID `json:"attribute,omitempty"`
	Name      core.LocalName   `json:"name"`
	Label     string           `json:"label"`
	Type      core.CanonicalID `json:"type,omitempty"`
	Control   string           `json:"control"`
	// Required on a create says the value cannot be empty. It comes from the
	// attribute or business-key source of the attribute contract, not from the
	// operation input: the request schema requires every create input to be
	// sent, but an input the operation alone names may be sent empty (an empty
	// date or number of a create is stored as NULL; an empty text stays empty).
	// The API's required array states presence; this flag states the value.
	// On an update's editable scope it is the attribute contract's required flag.
	Required bool `json:"required"`
	ReadOnly bool `json:"readOnly,omitempty"`
	// FixedValue is the server-bound value of a transition input. When set,
	// ReadOnly is true and the caller cannot choose the value.
	FixedValue string   `json:"fixedValue,omitempty"`
	Key        bool     `json:"key,omitempty"`
	Values     []string `json:"values,omitempty"`
	// Typing is the TypingPattern of a create's input.
	Typing string `json:"typing,omitempty"`
	// Role carries the contract's role when it is not a plain attribute. A
	// detail-set field is a set of rows, so a screen must not render it as a
	// scalar control.
	Role string `json:"role,omitempty"`
	// AttributeContract is the same per-attribute facet the operation contract
	// carries, copied unchanged. A screen reads the initial value, selection
	// range, checks and related-row policy from here instead of deriving its own
	// meaning; the field's flat flags stay for renderers that only need them.
	AttributeContract *AttributeOperationContract `json:"attributeContract,omitempty"`
}

// FormAction is one confirmed outcome a screen may show as a result.
type FormAction struct {
	Outcome core.LocalName   `json:"outcome"`
	Payload core.CanonicalID `json:"payload,omitempty"`
	Message string           `json:"message"`
}

// FormMessage is one rule the screen must show alongside the form.
type FormMessage struct {
	Rule    core.CanonicalID `json:"rule"`
	Kind    string           `json:"kind,omitempty"`
	Message string           `json:"message,omitempty"`
}

// BuildOperationForm derives the screen form for one operation of one
// application. The form is a consumer of the contract: it never invents a
// control, a label or an outcome the contract does not carry.
func BuildOperationForm(world ir.World, applicationID, operationID core.CanonicalID) (OperationForm, error) {
	contract, err := BuildOperationContract(world, applicationID, operationID)
	if err != nil {
		return OperationForm{}, err
	}
	return formForContract(world, applicationID, contract), nil
}

// formForContract is the body BuildOperationForm runs once the contract is
// derived. It is shared with the dialogue channel so both projections read the
// same contract value instead of deriving the surface twice.
func formForContract(world ir.World, applicationID core.CanonicalID, contract OperationContract) OperationForm {
	labels, values, types := attributeLabelsAndValues(world)
	// The declared type of each field resolves to the primitive it denotes, so
	// an alias gets the same control as the primitive it names. This is the
	// same resolution the API projection reads, which is what keeps the screen
	// and the API from disagreeing on what one declared type means.
	declared := semanticTypeIndex(world)
	keyNames := namesFor(contract.BusinessKey)
	facets := attributeContractFacets(contract)
	var relatedEffects *RelatedUpdateEffectsFacet
	if contract.AttributeContract != nil {
		effects := contract.AttributeContract.RelatedUpdateEffects
		relatedEffects = &effects
	}

	out := OperationForm{
		SchemaVersion:        OperationFormSchemaVersion,
		Effect:               "read-only",
		Operation:            contract.Operation,
		Title:                titleFor(contract),
		Kind:                 contract.Kind,
		Target:               contract.Target,
		Origin:               contract.Origin,
		OverriddenBy:         contract.OverriddenBy,
		BusinessKey:          keyNames,
		Binding:              contract.Binding,
		UpdateScope:          contract.UpdateScope,
		FixedInputs:          append([]FixedInput(nil), contract.FixedInputs...),
		ReadPreconditions:    readPreconditionsFor(world, applicationID, contract),
		DetailSet:            contract.DetailSet,
		RelatedUpdateEffects: relatedEffects,
		AuthorityLimits: []string{
			"form-is-derived-from-the-operation-contract",
			"form-is-not-execution-authority",
			"form-does-not-offer-an-editable-scope-the-contract-does-not-derive",
		},
	}

	keyed := map[core.CanonicalID]bool{}
	for _, field := range contract.BusinessKey {
		keyed[field.Attribute] = true
	}
	fixedByAttribute := map[core.CanonicalID]FixedInput{}
	for _, fixed := range contract.FixedInputs {
		fixedByAttribute[fixed.Attribute] = fixed
	}
	emit := func(field FormField) {
		for _, existing := range out.Fields {
			if existing.Name == field.Name {
				return
			}
		}
		out.Fields = append(out.Fields, field)
	}
	for _, input := range contract.Inputs {
		name, ok := localNameFor(input.Attribute)
		if !ok {
			continue
		}
		facet, hasFacet := facets[input.Attribute]
		required := input.Required
		if contract.Kind == "create" && hasFacet {
			required = requiredValueSources(facet.Required.Sources)
		}
		field := FormField{
			Attribute: input.Attribute,
			Name:      name,
			Label:     labels[input.Attribute],
			Type:      input.Type,
			Control:   controlFor(input.Type, declared),
			Required:  required,
			Key:       keyed[input.Attribute],
			Values:    values[input.Type],
		}
		if contract.Kind == "create" {
			primitive, _ := primitiveOf(input.Type, declared)
			field.Typing = TypingPattern(primitive, InputColumn(world, input.Attribute, input.Storage, input.Column))
		}
		if hasFacet {
			carried := facet
			field.AttributeContract = &carried
			field.ReadOnly = readOnlyForFacet(facet, contract.Kind)
		}
		if fixed, ok := fixedByAttribute[input.Attribute]; ok {
			field.ReadOnly = true
			field.FixedValue = fixed.Value
		}
		// A detail set is a set of rows, not a scalar. Its control says so, and
		// its label falls back to the reader-facing name of the relation so the
		// form does not show a blank control.
		if input.Role == "detail-set" {
			field.Control = "detail-set"
			field.Role = "detail-set"
			if field.Label == "" {
				field.Label = fallbackLabel(input.Attribute)
			}
		}
		emit(field)
	}
	// A declared digest guard requires one more input. The form asks for it under
	// the same name the contract publishes, so a screen cannot silently omit the
	// guard's input and still look complete.
	if contract.DetailSet != nil && contract.DetailSet.Guard == "digest" && contract.DetailSet.DigestInput != "" {
		emit(FormField{
			Name:     contract.DetailSet.DigestInput,
			Label:    "明細ダイジェスト",
			Control:  "text",
			Required: true,
			ReadOnly: true,
			Role:     "detail-digest",
		})
	}
	// An update that does derive a scope offers exactly those attributes as
	// editable fields. The key is not among them: the contract separates what
	// identifies the row from what may change.
	if contract.Kind == "update" && contract.UpdateScope != nil && contract.UpdateScope.Derived {
		for _, attributeID := range contract.UpdateScope.Attributes {
			name, ok := localNameFor(attributeID)
			if !ok || keyed[attributeID] {
				continue
			}
			facet, hasFacet := facets[attributeID]
			field := FormField{
				Attribute: attributeID,
				Name:      name,
				Label:     labels[attributeID],
				Type:      attributeTypeOf(types, attributeID),
				Control:   controlFor(attributeTypeOf(types, attributeID), declared),
				Values:    values[attributeTypeOf(types, attributeID)],
			}
			if hasFacet {
				carried := facet
				field.Required = facet.Required.Required
				field.AttributeContract = &carried
				field.ReadOnly = readOnlyForFacet(facet, contract.Kind)
			}
			// A transition state is written by the server, not chosen by the
			// caller. It stays visible with the declared target value, but the
			// screen must not offer it as an editable input.
			if fixed, ok := fixedByAttribute[attributeID]; ok {
				field.ReadOnly = true
				field.FixedValue = fixed.Value
			}
			emit(field)
		}
	}

	for _, outcome := range contract.Outcomes {
		out.Actions = append(out.Actions, FormAction{
			Outcome: outcome.Name,
			Payload: outcome.Payload,
			Message: fmt.Sprintf("%s (%s)", outcome.Name, payloadLabel(outcome.Payload, labels)),
		})
	}
	for _, rule := range contract.Rules {
		out.Messages = append(out.Messages, FormMessage{
			Rule:    rule.ID,
			Kind:    rule.Kind,
			Message: fmt.Sprintf("%s [%s]", rule.ID, rule.Kind),
		})
	}
	if routeRunsOnHost(world, applicationID, contract) {
		for _, gap := range rowInputGaps(world, contract) {
			out.Messages = append(out.Messages, FormMessage{
				Rule:    core.CanonicalID(contract.Binding),
				Kind:    gap.Reason,
				Message: gap.Subject + ": " + gap.Detail,
			})
		}
	}
	sort.Slice(out.Fields, func(i, j int) bool { return out.Fields[i].Name < out.Fields[j].Name })
	sort.Slice(out.Actions, func(i, j int) bool { return out.Actions[i].Outcome < out.Actions[j].Outcome })
	sort.Slice(out.Messages, func(i, j int) bool { return out.Messages[i].Rule < out.Messages[j].Rule })
	return out
}

func titleFor(contract OperationContract) string {
	kind := contract.Kind
	if kind == "" {
		kind = "operation"
	}
	return kind + " " + contract.Target
}

func payloadLabel(payload core.CanonicalID, labels map[core.CanonicalID]string) string {
	if payload == "" {
		return "no payload"
	}
	if label, ok := labels[payload]; ok {
		return label
	}
	return string(payload)
}

// namesFor turns attribute IDs into the local names a form posts: the last
// segment of the canonical ID, which is what the CLI's -input pairs use.
func namesFor(fields []ContractField) []core.LocalName {
	out := make([]core.LocalName, 0, len(fields))
	for _, field := range fields {
		if name, ok := localNameFor(field.Attribute); ok {
			out = append(out, name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// localNameFor returns the last dot-separated segment of an attribute ID. A form
// posts a local name; the attributes are still canonical IDs, and the mapping
// from a posted name back to the attribute is the field list.
func localNameFor(attributeID core.CanonicalID) (core.LocalName, bool) {
	raw := string(attributeID)
	index := strings.LastIndex(raw, ".")
	if index < 0 || index == len(raw)-1 {
		return "", false
	}
	return core.LocalName(raw[index+1:]), true
}

// controlFor maps one declared type to the input control a screen renders. The
// declared type is resolved to the primitive it denotes first, so an alias of
// std.integer gets a number input instead of a free-text box. A type that does
// not resolve falls back to the raw reference, which keeps the behaviour a
// Workspace declared for its own vocabulary.
func controlFor(typeRef core.CanonicalID, declared map[core.CanonicalID]semantic.Type) string {
	if primitive, ok := primitiveOf(typeRef, declared); ok {
		typeRef = primitive
	}
	switch typeRef {
	case "std.boolean":
		return "checkbox"
	case "std.date":
		return "date"
	case "std.datetime":
		// A moment is an instant WITH a zone. `datetime-local` cannot state a
		// zone, so the field would send a zone-less wall clock that the canonical
		// moment refuses (the zone would have to be guessed). The text control
		// takes the RFC3339 text with its offset, and a text without an offset is
		// refused by name instead of being read in the server's zone.
		return "text"
	case "std.time":
		return "time"
	case "std.integer", "std.decimal", "std.money":
		return "number"
	default:
		return "text"
	}
}

// attributeLabelsAndValues reads the display labels and the value vocabulary each
// declared type allows. The vocabulary is read through semantic.EffectiveTypeValues,
// so an alias without its own values shows the vocabulary it inherits instead of
// looking like a type with no allowed values.
func attributeLabelsAndValues(world ir.World) (map[core.CanonicalID]string, map[core.CanonicalID][]string, map[core.CanonicalID]core.CanonicalID) {
	labels := map[core.CanonicalID]string{}
	values := map[core.CanonicalID][]string{}
	attributeTypes := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			labels[data.ID] = labelForData(data)
			for _, attribute := range data.Attributes {
				labels[attribute.ID] = labelOf(attribute)
				attributeTypes[attribute.ID] = attribute.TypeRef
			}
		}
	}
	types := semantic.TypeIndex(world.Semantics)
	for id := range types {
		if declared, ok := semantic.EffectiveTypeValues(types, id); ok {
			values[id] = declared
		}
	}
	return labels, values, attributeTypes
}

// attributeType is the declared type of one attribute, or empty when the
// attribute is not declared in this World.
func attributeTypeOf(types map[core.CanonicalID]core.CanonicalID, attributeID core.CanonicalID) core.CanonicalID {
	return types[attributeID]
}

func labelForData(data semantic.Data) string {
	if data.Symbol != "" {
		return data.Symbol
	}
	return string(data.ID)
}

func labelOf(attribute semantic.Attribute) string {
	if attribute.Display != "" {
		return attribute.Display
	}
	if attribute.Symbol != "" {
		return attribute.Symbol
	}
	return string(attribute.ID)
}

// fallbackLabel is the last dot-separated segment of an ID, used when the World
// declares no display name. It is a label of last resort, not a translation.
func fallbackLabel(id core.CanonicalID) string {
	raw := string(id)
	for i := len(raw) - 1; i >= 0; i-- {
		if raw[i] == '.' {
			return raw[i+1:]
		}
	}
	return raw
}
