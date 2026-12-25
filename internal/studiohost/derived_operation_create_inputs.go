package studiohost

import (
	"time"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/operations"
)

// validateDerivedCreateInputs refuses a create request before the execution
// service runs when the request does not name every input the operation takes,
// leaves a value the attribute contract requires empty, or carries a value the
// declared type does not accept.
//
// A create has two required answers the form already separates: every input of
// the operation must be sent (the operation-input source), while only an
// attribute or business-key source says the value may not be empty. An input
// whose only source is operation-input may be sent empty (an empty date or
// number is NULL, an empty text stays empty), and "false" is a valid boolean
// value. The value check reuses the dialogue channel's declared-primitive
// check, so Studio does not invent a second type table for this entrance.
//
// The check runs only when the operation form derives. The reference fixture
// used by the older entrance tests reaches the surface but has no contract
// (two mappings compete), and the Studio screen never offered its form; this
// entrance does not claim to validate what the screen could not show. It also
// runs for create only: the update entrance's existing inputs (the key and
// expected state) are not changed here.
func validateDerivedCreateInputs(world ir.World, applicationID, operationID core.CanonicalID, inputs map[string]any) *Failure {
	form, err := operations.BuildOperationForm(world, applicationID, operationID)
	if err != nil || form.Kind != "create" {
		return nil
	}
	for _, field := range form.Fields {
		// A detail set or an input without an attribute identity has a shape
		// this scalar check cannot read. Leave such an operation to its
		// existing entrance rather than half-checking it.
		if field.Role == "detail-set" || (field.Attribute == "" && field.Role != "detail-digest") {
			return nil
		}
	}
	channel, channelErr := operations.BuildDialogueChannel(world, applicationID, operationID)
	byKey := map[string]operations.FormField{}
	for _, field := range form.Fields {
		key := string(field.Attribute)
		if key == "" {
			key = string(field.Name)
		}
		byKey[key] = field
	}
	for key := range inputs {
		if _, ok := byKey[key]; !ok {
			return businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is not an input of "+form.Operation)
		}
	}
	for _, field := range form.Fields {
		key := string(field.Attribute)
		if key == "" {
			// detail_digest is a synthetic request input supplied by the
			// caller; its own presence is checked by the receiving handler.
			continue
		}
		value, present := inputs[key]
		if !present {
			return businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is missing; the create requires every input of the operation")
		}
		text, ok := value.(string)
		if !ok {
			return businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is not a string value")
		}
		// The form's Required on a create is the attribute contract's value
		// requirement (attribute or business-key source), not mere presence.
		if field.Required && text == "" {
			return businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is required and its value is empty")
		}
		if text == "" {
			// A boolean has no empty spelling: "false" is a value, while an
			// empty string is a wrong type rather than "no value".
			if field.Control == "checkbox" {
				return businessRejection("INVALID_COMMAND_INPUT",
					"input "+key+" must be true or false")
			}
			continue
		}
		if channelErr != nil {
			continue
		}
		binding, err := operations.BuildDialogueBinding(channel, string(field.Name), text)
		if err != nil {
			return businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" cannot be checked: "+err.Error())
		}
		if !binding.Accepted {
			return businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is not a valid value: "+binding.Reason)
		}
		if refusal := createDateValueRefusal(channel, string(field.Name), text); refusal != "" {
			return businessRejection("INVALID_COMMAND_INPUT", "input "+key+" is not a valid value: "+refusal)
		}
	}
	return nil
}

// createDateValueRefusal reads the date/time grammar from the same primitive
// the dialogue channel resolved. The dialogue binding checks numbers and
// booleans; date, datetime and time need the grammar the application view's
// command plan uses (a datetime is RFC3339, so it carries an offset).
func createDateValueRefusal(channel operations.DialogueChannel, name, text string) string {
	var primitive string
	for _, slot := range channel.Slots {
		if slot.Name == name {
			primitive = slot.Primitive
			break
		}
	}
	switch primitive {
	case "std.date":
		if _, err := time.Parse("2006-01-02", text); err != nil {
			return "the date must be YYYY-MM-DD"
		}
	case "std.datetime":
		if _, err := time.Parse(time.RFC3339, text); err != nil {
			return "the datetime must be RFC3339 with an offset"
		}
	case "std.time":
		if _, err := time.Parse("15:04", text); err != nil {
			return "the time must be HH:MM"
		}
	}
	return ""
}
