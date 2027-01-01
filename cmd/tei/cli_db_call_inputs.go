package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"tei/internal/core"
	"tei/internal/database"
)

// dbCallDecimalPattern accepts the decimal spelling the product rule passes as
// text: an optional sign, digits, and an optional fraction. Exponents, spaces,
// digit separators and a leading plus sign are refused so a binary float or a
// locale form never becomes a decimal silently.
var dbCallDecimalPattern = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// convertDBCallInputs converts the caller's JSON values to the Go values the
// declared input types need before they reach the input→parameter mapping.
//
// Only standard (`std.*`) types are converted here. A custom Semantic type's
// storage representation is not derivable from the Contract, so its value is
// passed through unchanged rather than guessed. An unknown standard type is
// refused by name: the command does not bind it as text and hope.
func convertDBCallInputs(contract database.QueryContract, inputs map[string]any) (map[string]any, error) {
	converted := make(map[string]any, len(inputs))
	for name, value := range inputs {
		converted[name] = value
	}
	for _, input := range contract.Inputs {
		value, exists := inputs[string(input.Name)]
		if !exists {
			// A missing input is reported by the declaration validation, not
			// completed here.
			continue
		}
		if value == nil {
			// An explicit null has no value to convert. It is refused here for a
			// required input, because the command replaces the executor's reason
			// with a general one.
			if !input.Nullable {
				return nil, fmt.Errorf("input %s is required; null is accepted only for an optional input", input.Name)
			}
			continue
		}
		convertedValue, err := convertDBCallInputValue(input.Type, value)
		if err != nil {
			return nil, fmt.Errorf("input %s (type %s): %w", input.Name, input.Type, err)
		}
		converted[string(input.Name)] = convertedValue
	}
	return converted, nil
}

func convertDBCallInputValue(typeID core.CanonicalID, value any) (any, error) {
	switch typeID {
	case "std.integer":
		switch typed := value.(type) {
		case int64:
			return typed, nil
		case int:
			return int64(typed), nil
		case json.Number:
			integer, err := typed.Int64()
			if err != nil {
				return nil, fmt.Errorf("std.integer needs a whole number, not %q", typed.String())
			}
			return integer, nil
		default:
			return nil, fmt.Errorf("std.integer needs a whole number")
		}
	case "std.decimal":
		switch typed := value.(type) {
		case string:
			if !dbCallDecimalPattern.MatchString(typed) {
				return nil, fmt.Errorf("std.decimal needs an exact decimal spelling, not %q", typed)
			}
			return typed, nil
		case int64:
			return strconv.FormatInt(typed, 10), nil
		case json.Number:
			if !dbCallDecimalPattern.MatchString(typed.String()) {
				return nil, fmt.Errorf("std.decimal needs an exact decimal spelling, not %q", typed.String())
			}
			return typed.String(), nil
		default:
			return nil, fmt.Errorf("std.decimal needs its decimal spelling as text; a binary float is not accepted")
		}
	case "std.boolean":
		if typed, ok := value.(bool); ok {
			return typed, nil
		}
		return nil, fmt.Errorf("std.boolean needs true or false")
	case "std.date":
		switch typed := value.(type) {
		case string:
			day, err := time.Parse("2006-01-02", typed)
			if err != nil {
				return nil, fmt.Errorf("std.date needs YYYY-MM-DD, not %q", typed)
			}
			return day, nil
		case time.Time:
			return typed, nil
		default:
			return nil, fmt.Errorf("std.date needs YYYY-MM-DD as text")
		}
	case "std.datetime":
		switch typed := value.(type) {
		case string:
			moment, err := time.Parse(time.RFC3339, typed)
			if err != nil {
				return nil, fmt.Errorf("std.datetime needs an RFC3339 instant, not %q", typed)
			}
			return moment, nil
		case time.Time:
			return typed, nil
		default:
			return nil, fmt.Errorf("std.datetime needs an RFC3339 instant as text")
		}
	case "std.text", "std.identifier":
		typed, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("%s needs text", typeID)
		}
		return typed, nil
	case "std.money", "std.binary", "std.json":
		return nil, fmt.Errorf("%s has no binding rule in this command yet; refuse it instead of binding it as text", typeID)
	}
	if isStandardType(typeID) {
		return nil, fmt.Errorf("standard type %s has no binding rule in this command yet", typeID)
	}
	// A custom Semantic type keeps its value unchanged: its storage
	// representation is not stated by the Contract, so no conversion is
	// inferred from the type name.
	return value, nil
}

// isStandardType reports whether the type id belongs to the standard namespace.
func isStandardType(typeID core.CanonicalID) bool {
	return len(typeID) >= len("std.") && typeID[:len("std.")] == "std."
}
