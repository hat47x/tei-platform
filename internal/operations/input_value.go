package operations

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
)

// CheckInputValue decides what one value typed at a create's entrance stores,
// before anything is written: the text to bind, SQL NULL (nil), or the reason it
// is refused. Every entrance asks it, so none rounds or empties a value alone.
//
// primitive is the declared type with its aliases resolved; it is needed beside
// the column because a time has no storage of its own and is kept in a varchar.
// A nil column means there is no mapping, as in a run against the memory store:
// only the declared type is checked.
func CheckInputValue(primitive core.CanonicalID, column *persistence.ColumnMapping, valueRequired bool, raw string) (*string, string) {
	storage := persistence.StorageType("")
	if column != nil {
		storage = column.Storage
	}
	if isTextValue(primitive, storage) {
		if raw == "" && valueRequired {
			return nil, "a value is required"
		}
		if column != nil && storage == persistence.StorageVarchar && column.MaxLength != nil {
			// PostgreSQL drops spaces past the width instead of refusing them;
			// counting after removing a trailing space matches what it stores
			// (C05 8068755203). Refusing a trailing-space excess waits for the
			// screen to report it at the field.
			if utf8.RuneCountInString(strings.TrimRight(raw, " ")) > *column.MaxLength {
				return nil, fmt.Sprintf("the column holds at most %d characters", *column.MaxLength)
			}
		}
		return &raw, ""
	}
	if raw == "" {
		switch {
		case valueRequired:
			return nil, "a value is required"
		case column != nil && column.Nullability != persistence.Optional:
			return nil, "the value is empty, and its column is not nullable"
		}
		return nil, ""
	}
	// The declared type first, then the storage: an identifier may be a bigint.
	for _, kind := range []persistence.StorageType{storageOfPrimitive(primitive), storage} {
		if refusal := spellingRefusal(kind, raw); refusal != "" {
			return nil, refusal
		}
	}
	if primitive == "std.time" {
		clock, err := time.Parse("15:04", raw)
		if err != nil {
			return nil, "a time is HH:MM"
		}
		// The column is a varchar, where 9:05 and 09:05 are two values.
		raw = clock.Format("15:04")
	}
	if storage == persistence.StorageDateTimeTZ {
		canonical, err := detaildigest.CanonicalValue(detaildigest.Column{Storage: storage}, raw)
		if err != nil {
			return nil, err.Error()
		}
		return canonical, ""
	}
	if column != nil {
		if precision, scale, declared := column.DecimalWidth(); declared {
			// The canonical text has no zeros that carry no value.
			canonical, err := detaildigest.CanonicalDecimalValue(raw, nil)
			if err != nil {
				return nil, err.Error()
			}
			whole, fraction, _ := strings.Cut(strings.TrimPrefix(canonical, "-"), ".")
			if len(fraction) > scale || whole != "0" && len(whole) > precision-scale {
				return nil, fmt.Sprintf("the column holds %d digits, %d of them after the point", precision, scale)
			}
		}
	}
	return &raw, ""
}

// isTextValue reports whether an empty value is a value. The storage decides
// for an identifier kept as a number, the type for a time kept as a varchar.
func isTextValue(primitive core.CanonicalID, storage persistence.StorageType) bool {
	if storageOfPrimitive(primitive) != "" || primitive == "std.time" {
		return false
	}
	return storage == "" || storage == persistence.StorageVarchar || storage == persistence.StorageText || storage == persistence.StorageJSON
}

func storageOfPrimitive(primitive core.CanonicalID) persistence.StorageType {
	switch primitive {
	case "std.integer":
		return persistence.StorageInt64
	case "std.decimal", "std.money":
		return persistence.StorageDecimal
	case "std.boolean":
		return persistence.StorageBoolean
	case "std.date":
		return persistence.StorageDate
	case "std.datetime":
		return persistence.StorageDateTimeTZ
	}
	return ""
}

func spellingRefusal(kind persistence.StorageType, raw string) string {
	switch kind {
	case persistence.StorageInt64:
		if _, err := strconv.ParseInt(raw, 10, 64); err != nil {
			return "an integer is expected"
		}
	case persistence.StorageDecimal:
		// The canonical form alone would read "." and "+" as zero.
		if _, err := detaildigest.CanonicalDecimalValue(raw, nil); err != nil || !strings.ContainsAny(raw, "0123456789") || strings.TrimSpace(raw) != raw {
			return "a number is expected, without an exponent"
		}
	case persistence.StorageBoolean:
		if raw != "true" && raw != "false" {
			return "true or false is expected"
		}
	case persistence.StorageDate:
		// Go has a year 0; PostgreSQL does not.
		if day, err := time.Parse(detaildigest.DayCanonicalLayout, raw); err != nil || day.Year() < 1 {
			return "a date is YYYY-MM-DD"
		}
	case persistence.StorageDateTimeTZ:
		if _, err := detaildigest.CanonicalValue(detaildigest.Column{Storage: kind}, raw); err != nil {
			return "a moment is RFC3339 with an offset, to the microsecond"
		}
	}
	return ""
}
