package referenceread

import (
	"encoding/json"
	"fmt"
	"math/big"
	"reflect"
	"strconv"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// InputValue does not use the appearance of a literal to
// select its Go type. A physical int64 column gives an explicit conversion
// rule; text-like and unknown storage retain the original string. Conversion
// failure is reported rather than silently changing or truncating the input.
func InputValue(world ir.World, databaseID, dataID, attributeID core.CanonicalID, raw string) (any, error) {
	found := false
	var storage persistence.StorageType
	for _, mapping := range world.Persistence {
		if mapping.Database != databaseID || mapping.SemanticData != dataID {
			continue
		}
		for _, column := range mapping.Columns {
			if column.Attribute != attributeID {
				continue
			}
			if found {
				return nil, fmt.Errorf("source attribute %s has multiple persistence column mappings", attributeID)
			}
			found = true
			storage = column.Storage
		}
	}
	if !found {
		// An external source need not declare physical storage. Keep the
		// input as written; a SQL/provider boundary may reject its type.
		return raw, nil
	}
	switch storage {
	case persistence.StorageInt64:
		number, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("source attribute %s needs an int64 value", attributeID)
		}
		return number, nil
	case persistence.StorageDate:
		// A date input is a calendar day, not an arbitrary string. Section 7
		// fixes its spelling as YYYY-MM-DD; the provider binds the written text
		// to the date column, so validation belongs here rather than in a
		// provider-specific error after the command has started.
		if _, err := semantic.ParseCalendarDate(raw); err != nil {
			return nil, fmt.Errorf("source attribute %s needs a calendar date: %w", attributeID, err)
		}
		return raw, nil
	case persistence.StorageBoolean:
		// A truth input is written the way the reader accepts it: the text
		// `true` or `false`. Refusing anything else here keeps the provider
		// from receiving a value the rule could not decide (section 8.4).
		switch raw {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, fmt.Errorf("source attribute %s needs the truth true or false, not %q", attributeID, raw)
	case persistence.StorageVarchar, persistence.StorageText, persistence.StorageDateTimeTZ,
		persistence.StorageDecimal, persistence.StorageJSON:
		return raw, nil
	default:
		return nil, fmt.Errorf("source attribute %s has unsupported storage type %s", attributeID, storage)
	}
}

// EqualValue compares represented scalar values, not rounded
// approximations. JSON decimals retain their spelling; binary floats have
// their exact represented value, not an inferred decimal meaning. Numeric
// text is still text. No tolerance or semantic type is inferred here.
func EqualValue(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	// Keep the ordinary integer path allocation-free.
	if integerA, ok := a.(int64); ok {
		if integerB, ok := b.(int64); ok {
			return integerA == integerB
		}
	}
	numberA, numericA := NumericValue(a)
	numberB, numericB := NumericValue(b)
	if numericA || numericB {
		return numericA && numericB && numberA != nil && numberB != nil && numberA.Cmp(numberB) == 0
	}
	if textA, ok := TextValue(a); ok {
		textB, okB := TextValue(b)
		return okB && textA == textB
	}
	if booleanA, ok := a.(bool); ok {
		booleanB, okB := b.(bool)
		return okB && booleanA == booleanB
	}
	return reflect.DeepEqual(a, b)
}

// NumericValue distinguishes a non-numeric value from a numeric
// representation that cannot be compared (nil rational). In particular,
// non-finite floats and unparseable numbers must not fall through to text or
// reflect equality.
func NumericValue(value any) (*big.Rat, bool) {
	switch number := value.(type) {
	case int:
		return new(big.Rat).SetInt64(int64(number)), true
	case int32:
		return new(big.Rat).SetInt64(int64(number)), true
	case int64:
		return new(big.Rat).SetInt64(number), true
	case float32:
		return new(big.Rat).SetFloat64(float64(number)), true
	case float64:
		return new(big.Rat).SetFloat64(number), true
	case json.Number:
		if !json.Valid([]byte(number)) {
			return nil, true
		}
		parsed, ok := new(big.Rat).SetString(string(number))
		if !ok {
			return nil, true
		}
		return parsed, true
	default:
		return nil, false
	}
}

func TextValue(value any) (string, bool) {
	switch text := value.(type) {
	case string:
		return text, true
	case []byte:
		return string(text), true
	default:
		return "", false
	}
}
