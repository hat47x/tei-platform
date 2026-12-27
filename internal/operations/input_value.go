package operations

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
	"tei/internal/ir"
)

// InputValueRefusalCode is the closed kind of reason an input value is
// refused. An entrance writes its own sentence from the code (in Japanese, for
// example); Detail is an English explanation for diagnosis, not the sentence
// the person reads.
type InputValueRefusalCode string

const (
	InputValueRequired     InputValueRefusalCode = "value-required"
	InputValueNotNullable  InputValueRefusalCode = "not-nullable"
	InputValueTooLong      InputValueRefusalCode = "too-long"
	InputValueNotAnInteger InputValueRefusalCode = "not-an-integer"
	InputValueNotANumber   InputValueRefusalCode = "not-a-number"
	InputValueNotABoolean  InputValueRefusalCode = "not-a-boolean"
	InputValueNotADate     InputValueRefusalCode = "not-a-date"
	InputValueNotAMoment   InputValueRefusalCode = "not-a-moment"
	InputValueNotATime     InputValueRefusalCode = "not-a-time"
	InputValueDoesNotFit   InputValueRefusalCode = "does-not-fit"
)

// InputValueRefusal is a value the entrance must refuse before any write.
// Code is the stable kind; Detail is the explanatory message.
type InputValueRefusal struct {
	Code   InputValueRefusalCode
	Detail string
}

func (r *InputValueRefusal) Error() string { return r.Detail }

func refuseInputValue(code InputValueRefusalCode, detail string) *InputValueRefusal {
	return &InputValueRefusal{Code: code, Detail: detail}
}

// CheckInputValue decides what one value typed at a create's entrance stores,
// before anything is written: the text to bind, SQL NULL (nil), or the reason it
// is refused. Every entrance asks it, so none rounds or empties a value alone.
//
// primitive is the declared type with its aliases resolved; it is needed beside
// the column because a time has no storage of its own and is kept in a varchar.
// A nil column means there is no mapping, as in a run against the memory store:
// only the declared type is checked.
func CheckInputValue(primitive core.CanonicalID, column *persistence.ColumnMapping, valueRequired bool, raw string) (*string, *InputValueRefusal) {
	storage := persistence.StorageType("")
	if column != nil {
		storage = column.Storage
	}
	if isTextValue(primitive, storage) {
		if raw == "" && valueRequired {
			return nil, refuseInputValue(InputValueRequired, "a value is required")
		}
		if column != nil && column.MaxLength != nil {
			// PostgreSQL drops spaces past the width without a word, so they are counted.
			if utf8.RuneCountInString(raw) > *column.MaxLength {
				return nil, refuseInputValue(InputValueTooLong,
					fmt.Sprintf("the declared length is at most %d characters", *column.MaxLength))
			}
		}
		return &raw, nil
	}
	if raw == "" {
		switch {
		case valueRequired:
			return nil, refuseInputValue(InputValueRequired, "a value is required")
		case column != nil && column.Nullability != persistence.Optional:
			return nil, refuseInputValue(InputValueNotNullable, "the value is empty, and its column is not nullable")
		}
		return nil, nil
	}
	if storage == persistence.StorageDecimal && raw == "0" {
		return nil, nil
	}
	// The declared type first, then the storage: an identifier may be a bigint.
	for _, kind := range []persistence.StorageType{storageOfPrimitive(primitive), storage} {
		if refusal := spellingRefusal(kind, raw); refusal != nil {
			return nil, refusal
		}
	}
	if primitive == "std.time" {
		clock, err := time.Parse("15:04", raw)
		if err != nil {
			return nil, refuseInputValue(InputValueNotATime, "a time is HH:MM")
		}
		// The column is a varchar, where 9:05 and 09:05 are two values.
		raw = clock.Format("15:04")
	}
	if storage == persistence.StorageDateTimeTZ {
		canonical, err := detaildigest.CanonicalValue(detaildigest.Column{Storage: storage}, raw)
		if err != nil {
			return nil, refuseInputValue(InputValueNotAMoment, err.Error())
		}
		return canonical, nil
	}
	if column != nil {
		if precision, scale, declared := column.DecimalWidth(); declared {
			// The canonical text has no zeros that carry no value.
			canonical, err := detaildigest.CanonicalDecimalValue(raw, nil)
			if err != nil {
				return nil, refuseInputValue(InputValueNotANumber, err.Error())
			}
			whole, fraction, _ := strings.Cut(strings.TrimPrefix(canonical, "-"), ".")
			if len(fraction) > scale || whole != "0" && len(whole) > precision-scale {
				return nil, refuseInputValue(InputValueDoesNotFit,
					fmt.Sprintf("the column holds %d digits, %d of them after the point", precision, scale))
			}
		}
	}
	return &raw, nil
}

// TypingPattern is what may stand in the field while a value is typed: a regular
// expression, or "" without a limit. It comes from the declarations
// CheckInputValue reads and admits every value that check accepts, so a screen
// that holds a field to it stops only what could not be stored.
func TypingPattern(primitive core.CanonicalID, column *persistence.ColumnMapping) string {
	kind := storageOfPrimitive(primitive)
	if column != nil && (kind == "" || column.Storage == persistence.StorageInt64) {
		kind = column.Storage
	}
	switch {
	case primitive == "std.time":
		return `^[0-9]{0,2}(:[0-9]{0,2})?$`
	case (kind == persistence.StorageVarchar || kind == persistence.StorageText) && column != nil && column.MaxLength != nil:
		return fmt.Sprintf(`^[\s\S]{0,%d}$`, *column.MaxLength)
	case kind == persistence.StorageInt64:
		return `^ *[+-]?[0-9]* *$`
	case kind == persistence.StorageDecimal:
		if column != nil {
			if precision, scale, declared := column.DecimalWidth(); declared {
				// Zeros at either end carry no value.
				return fmt.Sprintf(`^ *[+-]?0*[0-9]{0,%d}(\.[0-9]{0,%d}0*)? *$`, precision-scale, scale)
			}
		}
		return `^ *[+-]?[0-9]*(\.[0-9]*)? *$`
	case kind == persistence.StorageDate:
		return `^[0-9]{0,4}(-[0-9]{0,2}){0,2}$`
	case kind == persistence.StorageDateTimeTZ:
		// Microseconds. A UTC year outside 1-9999 depends on the offset, so only the check can tell.
		return `^[0-9]{0,4}(-[0-9]{0,2}){0,2}(T[0-9:]{0,8}([.,][0-9]{0,6}0*)?(Z|[+-][0-9:]{0,5})?)?$`
	}
	return ""
}

// InputColumn finds the persisted column the contract named for this
// attribute, held to the declared length. Matching columns that disagree name
// none.
func InputColumn(world ir.World, attribute core.CanonicalID, storage, column string) *persistence.ColumnMapping {
	var found *persistence.ColumnMapping
	for i := range world.Persistence {
		for j := range world.Persistence[i].Columns {
			candidate := &world.Persistence[i].Columns[j]
			if candidate.Attribute != attribute || string(candidate.Storage) != storage || column != "" && candidate.Column != column {
				continue
			}
			if found != nil && !reflect.DeepEqual(*found, *candidate) {
				return nil
			}
			found = candidate
		}
	}
	return HoldToDeclaredLength(world, found)
}

// HoldToDeclaredLength is the column with the shorter of its own width and its
// attribute's max-length, for an entrance that has already chosen the column.
// The database gets its width from the attribute when the mapping states none,
// and a text column carries none at all.
func HoldToDeclaredLength(world ir.World, column *persistence.ColumnMapping) *persistence.ColumnMapping {
	if column == nil || column.Storage != persistence.StorageVarchar && column.Storage != persistence.StorageText {
		return column
	}
	declared := semanticAttributeIndex(world)[column.Attribute].MaxLength
	if declared == nil || column.MaxLength != nil && *column.MaxLength <= *declared {
		return column
	}
	held := *column
	held.MaxLength = declared
	return &held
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

func spellingRefusal(kind persistence.StorageType, raw string) *InputValueRefusal {
	switch kind {
	case persistence.StorageInt64:
		if _, err := strconv.ParseInt(raw, 10, 64); err != nil {
			return refuseInputValue(InputValueNotAnInteger, "an integer is expected")
		}
	case persistence.StorageDecimal:
		// The canonical form alone would read "." and "+" as zero.
		if _, err := detaildigest.CanonicalDecimalValue(raw, nil); err != nil || !strings.ContainsAny(raw, "0123456789") || strings.TrimSpace(raw) != raw {
			return refuseInputValue(InputValueNotANumber, "a number is expected, without an exponent")
		}
	case persistence.StorageBoolean:
		if raw != "true" && raw != "false" {
			return refuseInputValue(InputValueNotABoolean, "true or false is expected")
		}
	case persistence.StorageDate:
		// Go has a year 0; PostgreSQL does not.
		if day, err := time.Parse(detaildigest.DayCanonicalLayout, raw); err != nil || day.Year() < 1 {
			return refuseInputValue(InputValueNotADate, "a date is YYYY-MM-DD")
		}
	case persistence.StorageDateTimeTZ:
		if _, err := detaildigest.CanonicalValue(detaildigest.Column{Storage: kind}, raw); err != nil {
			return refuseInputValue(InputValueNotAMoment, "a moment is RFC3339 with an offset, to the microsecond")
		}
	}
	return nil
}
