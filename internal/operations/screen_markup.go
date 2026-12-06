package operations

import (
	"sort"
)

// ScreenMarkupSchemaVersion identifies the generated markup model: one document
// per Application, composed only from the operation forms the screen places.
const ScreenMarkupSchemaVersion = "tei.operations.screen-markup/v0"

// ScreenMarkup is the generation-ready form of ApplicationScreen. It is the step
// between the derived placement and a rendered document: headings, control
// attributes and the navigation links are decided here, and a template only lays
// them out. Nothing here is a new meaning — every field comes from an operation
// form.
type ScreenMarkup struct {
	SchemaVersion string          `json:"schemaVersion"`
	Effect        string          `json:"effect"`
	Application   string          `json:"application"`
	Title         string          `json:"title"`
	Sections      []MarkupSection `json:"sections"`
	Links         []MarkupLink    `json:"links,omitempty"`
	// Unplaced operations are shown, not hidden: a generated screen that silently
	// omitted an operation would look complete.
	Unplaced        []ScreenGap `json:"unplaced,omitempty"`
	AuthorityLimits []string    `json:"authorityLimits"`
}

// MarkupSection is one screen: a heading and the forms it carries.
type MarkupSection struct {
	ID      string       `json:"id"`
	Heading string       `json:"heading"`
	Kind    string       `json:"kind"`
	Forms   []MarkupForm `json:"forms"`
}

// MarkupForm is one operation's form as a generated document needs it.
type MarkupForm struct {
	OperationID string          `json:"operationId"`
	Heading     string          `json:"heading"`
	Kind        string          `json:"kind"`
	Method      string          `json:"method"`
	Action      string          `json:"action"`
	Controls    []MarkupControl `json:"controls"`
	Outcomes    []string        `json:"outcomes,omitempty"`
	Rules       []string        `json:"rules,omitempty"`
}

// MarkupControl is one input control.
type MarkupControl struct {
	Name     string   `json:"name"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"`
	Required bool     `json:"required"`
	ReadOnly bool     `json:"readOnly,omitempty"`
	Values   []string `json:"values,omitempty"`
}

// MarkupLink is one generated navigation link.
type MarkupLink struct {
	Href  string `json:"href"`
	Label string `json:"label"`
}

// BuildScreenMarkup turns the derived placement into the markup model. The method
// and action of a form are decided by the operation kind: a read is a GET, a write
// is a POST to the operation's own path. Nothing else is assumed.
func BuildScreenMarkup(screen ApplicationScreen) ScreenMarkup {
	out := ScreenMarkup{
		SchemaVersion: ScreenMarkupSchemaVersion,
		Effect:        "read-only",
		Application:   screen.Application,
		Title:         "Application " + screen.Application,
		Sections:      []MarkupSection{},
		Unplaced:      screen.Unplaced,
		AuthorityLimits: []string{
			"the-markup-is-generated-from-operation-forms-only",
			"the-markup-is-not-execution-authority",
			"a-form-target-does-not-imply-a-running-endpoint",
		},
	}
	for _, dataScreen := range screen.Screens {
		section := MarkupSection{
			ID:      string(dataScreen.Target),
			Heading: dataScreen.Title,
			Kind:    dataScreen.Kind,
			Forms:   []MarkupForm{},
		}
		for _, operation := range dataScreen.Operations {
			section.Forms = append(section.Forms, markupFormFor(operation))
		}
		out.Sections = append(out.Sections, section)
	}
	// Links come from the derived transitions, not from a second guess.
	for _, transition := range screen.Navigation {
		out.Links = append(out.Links, MarkupLink{
			Href:  "#" + transition.To,
			Label: transition.Label,
		})
	}
	sort.Slice(out.Links, func(i, j int) bool { return out.Links[i].Href < out.Links[j].Href })
	return out
}

// markupFormFor decides the method, action and controls of one operation form.
//
// A form that would write is marked as a write, and its action names the
// operation. The method is POST for every write kind, including a collection save,
// because none of them is a safe idempotent read.
func markupFormFor(operation ScreenOperation) MarkupForm {
	form := operation.Form
	out := MarkupForm{
		OperationID: form.Operation,
		Heading:     form.Title,
		Kind:        form.Kind,
		Method:      "get",
		Action:      "#" + form.Operation,
		Controls:    []MarkupControl{},
	}
	switch form.Kind {
	case "create", "update", "save_collection":
		out.Method = "post"
	}
	for _, field := range form.Fields {
		control := MarkupControl{
			Name:     string(field.Name),
			Label:    field.Label,
			Kind:     field.Control,
			Required: field.Required,
			ReadOnly: field.ReadOnly,
			Values:   append([]string(nil), field.Values...),
		}
		if control.Label == "" {
			control.Label = control.Name
		}
		out.Controls = append(out.Controls, control)
	}
	for _, action := range form.Actions {
		out.Outcomes = append(out.Outcomes, string(action.Outcome))
	}
	for _, message := range form.Messages {
		out.Rules = append(out.Rules, string(message.Rule))
	}
	return out
}
