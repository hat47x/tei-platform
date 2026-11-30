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
	SchemaVersion string           `json:"schemaVersion"`
	Effect        string           `json:"effect"`
	Operation     string           `json:"operation"`
	Title         string           `json:"title"`
	Kind          string           `json:"kind"`
	Target        string           `json:"target"`
	Fields        []FormField      `json:"fields,omitempty"`
	Actions       []FormAction     `json:"actions,omitempty"`
	Messages      []FormMessage    `json:"messages,omitempty"`
	BusinessKey   []core.LocalName `json:"businessKey,omitempty"`
	// UpdateScope is carried unchanged from the contract so a screen cannot
	// present an editable form for an update whose scope was never derived.
	UpdateScope     *UpdateScope `json:"updateScope,omitempty"`
	AuthorityLimits []string     `json:"authorityLimits"`
}

// FormField is one input control a screen renders.
type FormField struct {
	Name     core.LocalName   `json:"name"`
	Label    string           `json:"label"`
	Type     core.CanonicalID `json:"type,omitempty"`
	Control  string           `json:"control"`
	Required bool             `json:"required"`
	ReadOnly bool             `json:"readOnly,omitempty"`
	Key      bool             `json:"key,omitempty"`
	Values   []string         `json:"values,omitempty"`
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
	labels, values := attributeLabelsAndValues(world)
	keyNames := namesFor(contract.BusinessKey)

	out := OperationForm{
		SchemaVersion: OperationFormSchemaVersion,
		Effect:        "read-only",
		Operation:     contract.Operation,
		Title:         titleFor(contract),
		Kind:          contract.Kind,
		Target:        contract.Target,
		BusinessKey:   keyNames,
		UpdateScope:   contract.UpdateScope,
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
	for _, input := range contract.Inputs {
		name, ok := localNameFor(input.Attribute)
		if !ok {
			continue
		}
		field := FormField{
			Name:     name,
			Label:    labels[input.Attribute],
			Type:     input.Type,
			Control:  controlFor(input.Type),
			Required: input.Required,
			Key:      keyed[input.Attribute],
			Values:   values[input.Type],
		}
		// An update shows its business key read-only and offers no other
		// editable control, because the contract derives no scope.
		if contract.Kind == "update" && contract.UpdateScope != nil && !contract.UpdateScope.Derived {
			field.ReadOnly = true
		}
		if input.Immutable {
			field.ReadOnly = true
		}
		out.Fields = append(out.Fields, field)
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
	sort.Slice(out.Fields, func(i, j int) bool { return out.Fields[i].Name < out.Fields[j].Name })
	sort.Slice(out.Actions, func(i, j int) bool { return out.Actions[i].Outcome < out.Actions[j].Outcome })
	sort.Slice(out.Messages, func(i, j int) bool { return out.Messages[i].Rule < out.Messages[j].Rule })
	return out, nil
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

func controlFor(typeRef core.CanonicalID) string {
	switch typeRef {
	case "std.boolean":
		return "checkbox"
	case "std.date":
		return "date"
	case "std.datetime":
		return "datetime-local"
	case "std.time":
		return "time"
	case "std.integer", "std.decimal", "std.money":
		return "number"
	default:
		return "text"
	}
}

// attributeLabelsAndValues reads the display labels and the declared value
// vocabulary once per World.
func attributeLabelsAndValues(world ir.World) (map[core.CanonicalID]string, map[core.CanonicalID][]string) {
	labels := map[core.CanonicalID]string{}
	values := map[core.CanonicalID][]string{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			labels[data.ID] = labelForData(data)
			for _, attribute := range data.Attributes {
				labels[attribute.ID] = labelOf(attribute)
			}
		}
		for _, typeDef := range namespace.Types {
			if len(typeDef.Values) == 0 {
				continue
			}
			values[typeDef.ID] = append([]string(nil), typeDef.Values...)
		}
	}
	return labels, values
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
