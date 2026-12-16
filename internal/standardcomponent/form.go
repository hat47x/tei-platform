package standardcomponent

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// ComponentFormSchemaVersion identifies the read-only form projection of one
// application's injected standard functions.
const ComponentFormSchemaVersion = "tei.standard-component-forms/v0"

// ComponentForm is the typed input one injected standard function asks a caller
// for. It is a projection of the resolved binding, kept apart from the CRUD
// operation form: a standard function consumes the application's own semantic
// attributes, so the form names those attributes and the control each declared
// type needs. It is not a runtime form, a rendered screen, or an execution
// grant.
type ComponentForm struct {
	SchemaVersion   string               `json:"schemaVersion"`
	Effect          string               `json:"effect"`
	Application     core.CanonicalID     `json:"application"`
	Component       core.CanonicalID     `json:"component"`
	Function        core.CanonicalID     `json:"function"`
	Intent          string               `json:"intent"`
	Injection       string               `json:"injection"`
	Fields          []ComponentFormField `json:"fields"`
	Context         []FormContextValue   `json:"context"`
	AuthorityLimits []string             `json:"authorityLimits"`
}

// ComponentFormField is one bound item of the function's input group. Attribute
// is the application's own semantic attribute; Type is the type that attribute
// declares, so a renderer never re-derives the meaning of a declared type.
type ComponentFormField struct {
	Group     string           `json:"group"`
	Item      string           `json:"item"`
	Attribute core.CanonicalID `json:"attribute,omitempty"`
	// Bound reports whether a binding resolved this item to an attribute. An
	// unbound field still names its type and candidates, so a renderer shows
	// what to add instead of omitting the row.
	Bound    bool             `json:"bound"`
	Label    string           `json:"label"`
	Type     core.CanonicalID `json:"type"`
	Control  string           `json:"control"`
	Required bool             `json:"required"`
	Values   []string         `json:"values,omitempty"`
	// Role is the standard role the item declares, when it names one. A
	// credential-style role is a value the renderer must treat as secret, not a
	// displayable default.
	Role string `json:"role,omitempty"`
	// Proposals are the completion candidates this package read for the item
	// when it is unbound. A bound field has none; choosing a candidate is a
	// separate, explicit edit to the binding.
	Proposals []ItemProposal `json:"proposals,omitempty"`
}

// FormContextValue is one Context value the function needs, with where the
// resolved report said it came from. A value that is a resource or provider
// handle is shown as the declared reference, never resolved here.
type FormContextValue struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Source string `json:"source"`
	Kind   string `json:"kind,omitempty"`
}

// ComponentFormAuthorityLimits states what the form projection does not claim.
var ComponentFormAuthorityLimits = []string{
	"the form reads the resolved binding; it does not call a plugin or a capability",
	"a field is the application's declared attribute, not a column or a storage detail",
	"control and values are rendering hints read from the declared type, not validation",
	"a required field is a declaration, not a runtime check the form enforces",
	"proposals are unbound candidates; the form does not choose one",
}

// ResolveForms projects the typed input of every injected standard function of
// one application. The same World, components and bindings that Resolve reads
// produce the same forms, so a form and the operation surface cannot disagree
// about which attributes an item consumes.
//
// A function that is not injected still gets a form: its unbound items carry
// their proposals and Injection says so, so a reader sees what to add rather
// than an empty form that reads like "nothing needed".
func ResolveForms(
	world ir.World,
	components []Component,
	bindings []Binding,
	applicationFilter string,
) ([]ComponentForm, error) {
	report, err := Resolve(world, components, bindings)
	if err != nil {
		return nil, err
	}
	types := semantic.TypeIndex(world.Semantics)
	labels := attributeLabels(world)
	values := typeValues(world, types)

	out := []ComponentForm{}
	for _, app := range report.Applications {
		if applicationFilter != "" && string(app.Application) != applicationFilter {
			continue
		}
		forms, err := formsForBinding(app, components, labels, types, values)
		if err != nil {
			return nil, err
		}
		out = append(out, forms...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Application != out[j].Application {
			return out[i].Application < out[j].Application
		}
		if out[i].Function != out[j].Function {
			return out[i].Function < out[j].Function
		}
		return out[i].Component < out[j].Component
	})
	return out, nil
}

func formsForBinding(app ApplicationBinding, components []Component, labels map[core.CanonicalID]string, types map[core.CanonicalID]semantic.Type, values map[core.CanonicalID][]string) ([]ComponentForm, error) {
	component, ok := componentByID(components, app.Component)
	if !ok {
		return nil, fmt.Errorf("application %s binds standard component %s which the resolved report carries",
			app.Application, app.Component)
	}
	kinds := map[string]string{}
	for _, item := range component.Context {
		kinds[item.Name] = item.EffectiveKind()
	}
	var out []ComponentForm
	for _, function := range app.Functions {
		form := ComponentForm{
			SchemaVersion:   ComponentFormSchemaVersion,
			Effect:          "read-only",
			Application:     app.Application,
			Component:       app.Component,
			Function:        function.ID,
			Intent:          function.Intent,
			Injection:       function.Injection,
			Fields:          []ComponentFormField{},
			Context:         []FormContextValue{},
			AuthorityLimits: append([]string(nil), ComponentFormAuthorityLimits...),
		}
		// The fields are the input group's items, in the component's declared
		// order. Each item carries its role and required flags; the binding says
		// which of the application's attributes fills it. Driving from the item
		// declaration — not from the bound attribute — is what keeps the form
		// from losing an unbound item's requirement.
		input := componentFunctionInput(component, function.ID)
		boundAttributes := map[string]core.CanonicalID{}
		for _, bound := range function.Inputs {
			boundAttributes[bound.Item] = bound.Attribute
		}
		for _, report := range itemReportsFor(app, input) {
			field := ComponentFormField{
				Group:     input,
				Item:      report.Name,
				Label:     labelForItem(report),
				Type:      report.Type,
				Control:   controlForType(report.Type, types),
				Required:  report.Required,
				Values:    values[report.Type],
				Role:      report.Role,
				Proposals: report.Proposals,
			}
			if attribute, bound := boundAttributes[report.Name]; bound {
				field.Attribute = attribute
				field.Bound = true
				field.Label = labels[attribute]
			}
			form.Fields = append(form.Fields, field)
		}
		for _, bound := range function.Context {
			form.Context = append(form.Context, FormContextValue{
				Name: bound.Name, Value: bound.Value, Source: bound.Source, Kind: kinds[bound.Name],
			})
		}
		out = append(out, form)
	}
	return out, nil
}

func componentByID(components []Component, id core.CanonicalID) (Component, bool) {
	for _, component := range components {
		if component.ID == id {
			return component, true
		}
	}
	return Component{}, false
}

func componentFunctionInput(component Component, id core.CanonicalID) string {
	for _, function := range component.Functions {
		if function.ID == id {
			return function.Input
		}
	}
	return ""
}

func itemReportsFor(app ApplicationBinding, group string) []ItemReport {
	for _, report := range app.ItemGroups {
		if report.Name != group {
			continue
		}
		return report.Items
	}
	return nil
}

func labelForItem(report ItemReport) string {
	if report.Attribute != "" {
		return fallback(string(report.Attribute))
	}
	return report.Name
}

func fallback(id string) string {
	for i := len(id) - 1; i >= 0; i-- {
		if id[i] == '.' {
			return id[i+1:]
		}
	}
	return id
}

func attributeLabels(world ir.World) map[core.CanonicalID]string {
	out := map[core.CanonicalID]string{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				out[attribute.ID] = labelOf(attribute)
			}
		}
	}
	return out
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

func typeValues(world ir.World, types map[core.CanonicalID]semantic.Type) map[core.CanonicalID][]string {
	out := map[core.CanonicalID][]string{}
	for id := range types {
		if declared, ok := semantic.EffectiveTypeValues(types, id); ok {
			out[id] = declared
		}
	}
	return out
}

// controlForType maps one declared type to the control a renderer needs,
// resolving an alias to the primitive it denotes so an alias gets the same
// control as the primitive it names. It is the same rule the CRUD operation
// form reads, restated here because the two projections are in different
// packages and a shared helper would couple the CRUD derivation to the
// binding projection.
func controlForType(typeRef core.CanonicalID, types map[core.CanonicalID]semantic.Type) string {
	if primitive, ok := primitiveOf(typeRef, types); ok {
		typeRef = primitive
	}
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

func primitiveOf(typeRef core.CanonicalID, types map[core.CanonicalID]semantic.Type) (core.CanonicalID, bool) {
	seen := map[core.CanonicalID]bool{}
	for current := typeRef; current != "" && !seen[current]; {
		seen[current] = true
		typ, ok := types[current]
		if !ok || typ.Underlying == "" {
			return current, ok
		}
		current = typ.Underlying
	}
	return "", false
}
