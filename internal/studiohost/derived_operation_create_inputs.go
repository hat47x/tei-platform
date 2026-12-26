package studiohost

import (
	"strconv"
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
		textStorage := storage == string(persistence.StorageVarchar) || storage == string(persistence.StorageText)
		// A number or date may be spelled with surrounding space; its empty
		// spelling is no value. Text keeps its spaces exactly as sent.
		empty := text == "" || (!textStorage && strings.TrimSpace(text) == "")
		if empty {
			if field.Required {
				return out, businessRejection("INVALID_COMMAND_INPUT",
					"input "+key+" is required and its value is empty")
			}
			if textStorage {
				// An empty text is not NULL: it stays empty in a NOT NULL
				// column too (Owner decision), just like one space does.
				continue
			}
			if storage == "" {
				return out, businessRejection("INVALID_COMMAND_INPUT",
					"input "+key+" is empty, and its persisted storage is not declared so it cannot be given NULL")
			}
			nullability, known := createColumnNullability(world, key, storage, columnOf[key])
			if !known {
				return out, businessRejection("INVALID_COMMAND_INPUT",
					"input "+key+" is empty, and the nullability of its persisted column cannot be established")
			}
			if nullability != persistence.Optional {
				return out, businessRejection("INVALID_COMMAND_INPUT",
					"input "+key+" is empty, but its persisted column is not nullable")
			}
			// Empty is "no value": the nullable non-text column receives NULL.
			out[key] = nil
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
		if refusal := createDateValueRefusal(channel, string(field.Name), text); refusal != "" {
			return out, businessRejection("INVALID_COMMAND_INPUT", "input "+key+" is not a valid value: "+refusal)
		}
		if refusal := createStorageValueRefusal(storage, text); refusal != "" {
			return out, businessRejection("INVALID_COMMAND_INPUT",
				"input "+key+" is not a valid value for its persisted storage: "+refusal)
		}
	}
	return out, nil
}

// createStorageValueRefusal checks the shape the persisted column accepts. A
// declared semantic identifier may be stored as a bigint (#1127), so the
// declared type alone is not enough. The check only rejects values that have
// a value: an empty value was already turned into NULL or kept text.
func createStorageValueRefusal(storage, text string) string {
	switch persistence.StorageType(storage) {
	case persistence.StorageInt64:
		if _, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err != nil {
			return "the column stores an int64 and expects an integer"
		}
	case persistence.StorageDecimal:
		if !isDigitSpelling(text, true) {
			return "the column stores a decimal and expects a number"
		}
	case persistence.StorageBoolean:
		if strings.ToLower(strings.TrimSpace(text)) != "true" && strings.ToLower(strings.TrimSpace(text)) != "false" {
			return "the column stores a boolean and expects true or false"
		}
	case persistence.StorageDate:
		if _, err := time.Parse("2006-01-02", text); err != nil {
			return "the column stores a date and expects YYYY-MM-DD"
		}
		if date, _ := time.Parse("2006-01-02", text); date.Year() < 1 {
			return "the column stores a date and year 0 does not exist in the database"
		}
	case persistence.StorageDateTimeTZ:
		if _, err := time.Parse(time.RFC3339, text); err != nil {
			return "the column stores a timestamp with time zone and expects RFC3339"
		}
		if instant, _ := time.Parse(time.RFC3339, text); instant.Year() < 1 {
			return "the column stores a timestamp and year 0 does not exist in the database"
		}
	}
	return ""
}

// isDigitSpelling is the same numeric grammar the dialogue channel uses for a
// number: digits with an optional leading sign and, for decimal, one dot.
func isDigitSpelling(raw string, decimal bool) bool {
	text := strings.TrimSpace(raw)
	if text == "" {
		return false
	}
	dotSeen, digitSeen := false, false
	for index, r := range text {
		switch {
		case r >= '0' && r <= '9':
			digitSeen = true
		case (r == '-' || r == '+') && index == 0:
		case r == '.' && !dotSeen && decimal:
			dotSeen = true
		default:
			return false
		}
	}
	return digitSeen
}

// createColumnNullability reads the nullability of the persisted column the
// contract named for this attribute. The contract carries Storage and Column
// but not Nullability; every matching persistence column must agree, otherwise
// an empty value may not be turned into NULL by guessing.
func createColumnNullability(world ir.World, attribute, storage, column string) (persistence.Nullability, bool) {
	var found persistence.Nullability
	seen := false
	for _, mapping := range world.Persistence {
		for _, candidate := range mapping.Columns {
			if string(candidate.Attribute) != attribute || string(candidate.Storage) != storage {
				continue
			}
			if column != "" && candidate.Column != column {
				continue
			}
			if seen && candidate.Nullability != found {
				return "", false
			}
			found = candidate.Nullability
			seen = true
		}
	}
	return found, seen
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
		if date, _ := time.Parse("2006-01-02", text); date.Year() < 1 {
			return "the date must have a year the database has"
		}
	case "std.datetime":
		if _, err := time.Parse(time.RFC3339, text); err != nil {
			return "the datetime must be RFC3339 with an offset"
		}
		if instant, _ := time.Parse(time.RFC3339, text); instant.Year() < 1 {
			return "the datetime must have a year the database has"
		}
	case "std.time":
		if _, err := time.Parse("15:04", text); err != nil {
			return "the time must be HH:MM"
		}
	}
	return ""
}
