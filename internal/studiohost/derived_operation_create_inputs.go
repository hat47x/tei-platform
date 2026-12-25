package studiohost

import (
	"reflect"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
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
// whose only source is operation-input may be sent empty: a nullable non-text
// stored value becomes SQL NULL, an empty text stays empty, and "false" and
// "0" are values rather than empty. A non-nullable column cannot take an empty
// value, so that contradiction is refused before the DML starts.
//
// The storage type (not only the declared semantic type) decides what an empty
// value means: a std.identifier may be stored as a nullable bigint. The value
// check reuses the dialogue channel's declared-primitive check plus the same
// date grammar as the application view's command plan, so Studio does not
// invent a second type table for this entrance.
//
// The check runs only when the operation form derives. The reference fixture
// used by the older entrance tests reaches the surface but has no contract
// (two mappings compete), and the Studio screen never offered its form; this
// entrance does not claim to validate what the screen could not show. It also
// runs for create only: the update entrance's existing inputs (the key and
// expected state) are not changed here.
func validateDerivedCreateInputs(world ir.World, applicationID, operationID core.CanonicalID, inputs map[string]any) (map[string]any, *Failure) {
	form, err := operations.BuildOperationForm(world, applicationID, operationID)
	if err != nil || form.Kind != "create" {
		return inputs, nil
	}
	for _, field := range form.Fields {
		// A detail set or an input without an attribute identity has a shape
		// this scalar check cannot read. Leave such an operation to its
		// existing entrance rather than half-checking it.
		if field.Role == "detail-set" || (field.Attribute == "" && field.Role != "detail-digest") {
			return inputs, nil
		}
	}
	contract, contractErr := operations.BuildOperationContract(world, applicationID, operationID)
	if contractErr != nil {
		return nil, businessRejection("OPERATION_NOT_DERIVED",
			"the create operation contract cannot be derived, so its inputs cannot be checked: "+contractErr.Error())
	}
	storageOf := map[string]string{}
	columnOf := map[string]string{}
	for _, input := range contract.Inputs {
		storageOf[string(input.Attribute)] = input.Storage
		columnOf[string(input.Attribute)] = input.Column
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
			return nil, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is not an input of "+form.Operation)
		}
	}
	out := make(map[string]any, len(inputs))
	for key, value := range inputs {
		out[key] = value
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
			return out, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is missing; the create requires every input of the operation")
		}
		text, ok := value.(string)
		if !ok {
			return out, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is not a string value")
		}
		storage := storageOf[key]
		// This entrance has taken TRUE and a number between spaces; the shared
		// check reads one spelling, so they are brought to it here.
		switch persistence.StorageType(storage) {
		case persistence.StorageInt64, persistence.StorageDecimal:
			text = strings.TrimSpace(text)
		case persistence.StorageDate, persistence.StorageDateTimeTZ:
			if strings.TrimSpace(text) == "" {
				text = ""
			}
		case persistence.StorageBoolean:
			text = strings.ToLower(strings.TrimSpace(text))
		}
		var primitive core.CanonicalID
		for _, slot := range channel.Slots {
			if slot.Name == string(field.Name) {
				primitive = core.CanonicalID(slot.Primitive)
			}
		}
		if field.Required && text == "" {
			return out, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is required and its value is empty")
		}
		column := createColumn(world, key, storage, columnOf[key])
		if column == nil && text == "" {
			return out, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is empty, and the nullability of its persisted column cannot be established")
		}
		stored, refusal := operations.CheckInputValue(primitive, column, field.Required, text)
		// shortcut: a moment finer than a microsecond, or outside the UTC years
		// 1-9999, is stored as before, until the screen reports it at the field.
		if oldStudioMomentCompat(storage, refusal, text) {
			stored, refusal = &text, nil
		}
		if refusal != nil {
			return out, businessRejection("INVALID_COMMAND_INPUT", "input "+key+" is not a valid value: "+refusal.Detail)
		}
		if stored == nil {
			out[key] = nil
			continue
		}
		out[key] = *stored
		if text == "" {
			continue
		}
		if channelErr != nil {
			continue
		}
		binding, err := operations.BuildDialogueBinding(channel, string(field.Name), text)
		if err != nil {
			return out, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" cannot be checked: "+err.Error())
		}
		if !binding.Accepted {
			return out, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is not a valid value: "+binding.Reason)
		}
	}
	return out, nil
}

// oldStudioMomentCompat is the one Studio-only exception: the shared check's
// "not-a-moment" refusal for a value Go can parse and whose local year is at
// least 1 keeps the old Studio behaviour. Any other refusal kind is never
// overridden (C09 8069449992), so a later rule cannot be bypassed by accident.
func oldStudioMomentCompat(storage string, refusal *operations.InputValueRefusal, text string) bool {
	if refusal == nil || refusal.Code != operations.InputValueNotAMoment || persistence.StorageType(storage) != persistence.StorageDateTimeTZ {
		return false
	}
	moment, err := time.Parse(time.RFC3339, text)
	return err == nil && moment.Year() >= 1
}

// createColumn finds the persisted column the contract named for this
// attribute. Matching columns that disagree name none.
func createColumn(world ir.World, attribute, storage, column string) *persistence.ColumnMapping {
	var found *persistence.ColumnMapping
	for i := range world.Persistence {
		for j := range world.Persistence[i].Columns {
			candidate := &world.Persistence[i].Columns[j]
			if string(candidate.Attribute) != attribute || string(candidate.Storage) != storage || column != "" && candidate.Column != column {
				continue
			}
			if found != nil && !reflect.DeepEqual(*found, *candidate) {
				return nil
			}
			found = candidate
		}
	}
	return found
}
