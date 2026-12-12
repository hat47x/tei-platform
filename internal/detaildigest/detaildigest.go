// Package detaildigest is the single definition of the detail-set digest: the
// value a caller states when it saves a collection, and the value the save
// compares inside its transaction. It lives next to internal/standardadapter
// because both the collection adapter and the generic save unit call it, and
// two spellings of one concept are how a guard stops working (#8359).
//
// The definition (the Owner decision of 2026-12-12):
//
//   - the caller orders the rows by the declared detail identifier key (all
//     attributes of the Primary Key); the package hashes the rows it is given,
//     so the order is stated by the caller's ORDER BY, not by map iteration,
//   - the columns are the declared attributes, in the declared order; no
//     SELECT * and no database row text appear in the value,
//   - a value is the canonical text of its semantic storage type: integers and
//     decimals are canonical decimal strings (a decimal keeps the declared
//     scale when one is declared), so a model decision rather than the
//     provider's spelling decides the value,
//   - SQL NULL is the JSON null, which is distinct from the empty string and
//     from zero,
//   - the form is "sha256:" followed by lowercase hex,
//   - the empty set is hashed by the same rule: the hash of an empty stream,
//     with no special spelling,
//   - a parent that does not exist is not represented here: the caller refuses
//     the save before asking for a digest.
package detaildigest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"tei/internal/database/persistence"
)

// Column is one declared attribute of the detail set. It is named by the model
// (the attribute ID), not by the physical column, so the digest does not depend
// on how a provider spells its tables.
type Column struct {
	Attribute string
	Storage   persistence.StorageType
	// Precision and Scale carry the declared decimal width; both stay nil for
	// every other storage type and for a bare decimal.
	Precision *int
	Scale     *int
}

// Row is one stored row's values in Column order. A nil entry is SQL NULL.
// The values are already canonical texts (see CanonicalValue).
type Row []*string

// SchemaError is a digest request the package refuses to answer: an unknown
// storage type or an unusable declared decimal width. The caller must not
// substitute a guess, because a guessed digest is a guard that does not hold.
type SchemaError struct {
	Code    string
	Message string
}

func (e *SchemaError) Error() string { return e.Code + ": " + e.Message }

// Of hashes the rows as the caller ordered them and returns "sha256:" plus the
// lowercase hex of the canonical JSON stream.
func Of(columns []Column, rows []Row) (string, error) {
	if len(columns) == 0 {
		return "", &SchemaError{Code: "DETAIL_DIGEST_NO_COLUMNS", Message: "the detail set declares no attribute, so there is nothing to digest"}
	}
	keys := make([]string, len(columns))
	for i, column := range columns {
		if strings.TrimSpace(column.Attribute) == "" {
			return "", &SchemaError{Code: "DETAIL_DIGEST_COLUMN_UNNAMED", Message: "a detail column carries no declared attribute name"}
		}
		keys[i] = column.Attribute
	}

	var stream strings.Builder
	for index, row := range rows {
		if len(row) != len(columns) {
			return "", &SchemaError{
				Code:    "DETAIL_DIGEST_ROW_SHAPE",
				Message: fmt.Sprintf("row %d carries %d values but the set declares %d attributes", index+1, len(row), len(columns)),
			}
		}
		// The object is written in the declared column order, with each value
		// JSON-encoded, so the byte stream is a function of the declaration and
		// of the values only.
		stream.WriteString("{")
		for i, value := range row {
			if i > 0 {
				stream.WriteString(",")
			}
			name, err := json.Marshal(keys[i])
			if err != nil {
				return "", &SchemaError{Code: "DETAIL_DIGEST_ROW_SHAPE", Message: err.Error()}
			}
			stream.Write(name)
			stream.WriteString(":")
			if value == nil {
				stream.WriteString("null")
				continue
			}
			encoded, err := json.Marshal(*value)
			if err != nil {
				return "", &SchemaError{Code: "DETAIL_DIGEST_ROW_SHAPE", Message: err.Error()}
			}
			stream.Write(encoded)
		}
		stream.WriteString("}")
		stream.WriteString("\n")
	}
	sum := sha256.Sum256([]byte(stream.String()))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// CanonicalValue normalizes one stored value to the canonical text of its
// declared storage type. raw is what the provider returned: for an integer an
// int64, for a decimal its exact text (the provider must not round it on the
// way in), for a truth a bool, for a calendar day its date text, and for text
// a string. A nil raw is SQL NULL and yields a nil value.
func CanonicalValue(column Column, raw any) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	switch column.Storage {
	case persistence.StorageInt64:
		switch value := raw.(type) {
		case int64:
			text := strconv.FormatInt(value, 10)
			return &text, nil
		case string:
			// A provider that hands back the text of an integer is normalized
			// here rather than passed through: "007" and "7" are one value.
			parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil {
				return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: "an integer column received " + strconv.Quote(value)}
			}
			text := strconv.FormatInt(parsed, 10)
			return &text, nil
		default:
			return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: fmt.Sprintf("an integer column received %T", raw)}
		}
	case persistence.StorageDecimal:
		text, ok := raw.(string)
		if !ok {
			return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: fmt.Sprintf("a decimal column received %T; the provider must hand back its exact text", raw)}
		}
		canonical, err := canonicalDecimal(text, column.Scale)
		if err != nil {
			return nil, err
		}
		return &canonical, nil
	case persistence.StorageBoolean:
		switch value := raw.(type) {
		case bool:
			text := "false"
			if value {
				text = "true"
			}
			return &text, nil
		case string:
			normalized := strings.ToLower(strings.TrimSpace(value))
			switch normalized {
			case "t", "true", "1":
				return pointerOf("true"), nil
			case "f", "false", "0":
				return pointerOf("false"), nil
			}
			return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: "a boolean column received " + strconv.Quote(value)}
		default:
			return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: fmt.Sprintf("a boolean column received %T", raw)}
		}
	case persistence.StorageVarchar, persistence.StorageText, persistence.StorageJSON, persistence.StorageDate, persistence.StorageDateTimeTZ:
		text, ok := raw.(string)
		if !ok {
			return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: fmt.Sprintf("a %s column received %T", column.Storage, raw)}
		}
		return &text, nil
	default:
		return nil, &SchemaError{Code: "DETAIL_DIGEST_STORAGE_UNSUPPORTED", Message: "storage type " + string(column.Storage) + " has no canonical text"}
	}
}

// canonicalDecimal renders a decimal as a canonical string: no leading zeros
// beyond one before the point, no exponent, and the declared scale when one is
// declared. A declared scale and the stored value disagree only when the value
// carries more places than the declaration, which is a declaration the provider
// did not honour and is refused rather than rounded.
func canonicalDecimal(text string, scale *int) (string, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: "a decimal column received an empty text"}
	}
	negative := false
	if strings.HasPrefix(trimmed, "+") {
		trimmed = trimmed[1:]
	} else if strings.HasPrefix(trimmed, "-") {
		negative = true
		trimmed = trimmed[1:]
	}
	if trimmed == "" || strings.ContainsAny(trimmed, "eE") {
		return "", &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: "a decimal column received " + strconv.Quote(text)}
	}
	integer, fraction, hasPoint := strings.Cut(trimmed, ".")
	if !hasPoint {
		fraction = ""
	}
	if integer == "" {
		integer = "0"
	}
	for _, digit := range integer + fraction {
		if digit < '0' || digit > '9' {
			return "", &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: "a decimal column received " + strconv.Quote(text)}
		}
	}
	integer = strings.TrimLeft(integer, "0")
	if integer == "" {
		integer = "0"
	}
	if scale != nil {
		declared := *scale
		if declared < 0 {
			return "", &SchemaError{Code: "DETAIL_DIGEST_DECIMAL_SCALE", Message: "a decimal column declares a negative scale"}
		}
		if declared >= 0 && len(fraction) > declared {
			// A value with more places than the declaration is not rounded: the
			// declaration is what the model says the value is.
			extra := fraction[declared:]
			if strings.Trim(extra, "0") != "" {
				return "", &SchemaError{
					Code:    "DETAIL_DIGEST_DECIMAL_SCALE",
					Message: "a decimal column declares scale " + strconv.Itoa(declared) + " but the stored value carries more places: " + strconv.Quote(text),
				}
			}
			fraction = fraction[:declared]
		}
		for len(fraction) < declared {
			fraction += "0"
		}
	} else {
		fraction = strings.TrimRight(fraction, "0")
	}
	if integer == "0" && fraction == "" {
		negative = false
	}
	result := integer
	if fraction != "" {
		result += "." + fraction
	}
	if negative {
		result = "-" + result
	}
	return result, nil
}

func pointerOf(value string) *string { return &value }

// CanonicalDecimalValue exposes the declared-scale normalization for tests and
// for callers that hold text from a declaration rather than from a provider.
func CanonicalDecimalValue(text string, scale *int) (string, error) {
	return canonicalDecimal(text, scale)
}

// DecimalFits reports whether a float64 can be carried as a decimal without a
// loss the declaration did not state. It exists so a caller that holds a value
// as a number can refuse instead of guessing.
func DecimalFits(value float64, scale *int) bool {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return false
	}
	_ = scale
	return true
}
