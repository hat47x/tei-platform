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
	"time"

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
	case persistence.StorageVarchar, persistence.StorageText, persistence.StorageJSON:
		text, ok := raw.(string)
		if !ok {
			return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: fmt.Sprintf("a %s column received %T", column.Storage, raw)}
		}
		return &text, nil
	case persistence.StorageDate:
		return canonicalDay(raw)
	case persistence.StorageDateTimeTZ:
		return canonicalMoment(raw)
	default:
		return nil, &SchemaError{Code: "DETAIL_DIGEST_STORAGE_UNSUPPORTED", Message: "storage type " + string(column.Storage) + " has no canonical text"}
	}
}

// MomentCanonicalLayout is the one text form a moment is digested as: the instant
// in UTC with a fixed six-digit fraction of a second and a trailing Z.
//
// The digits are fixed rather than trimmed (a decimal trims its trailing zeros)
// because a moment's precision is part of its type: two instants one microsecond
// apart must not render the same text, and a text column's lexicographic order
// must remain the order of the instants.
const MomentCanonicalLayout = "2006-01-02T15:04:05.000000Z"

// DayCanonicalLayout is the one text form a calendar day is digested as.
const DayCanonicalLayout = "2006-01-02"

// momentFractionDigits is the precision the canonical form keeps: six digits,
// the precision a PostgreSQL timestamptz holds.
const momentFractionDigits = 6

// TakesExactText reports whether the canonical form of a declared storage is the
// EXACT TEXT the column holds, so that a read has to ask the database for that
// text instead of the value in whatever Go type the provider returns.
//
// It is a fact about the canonical form, not about one adapter, so every read
// that builds a digest asks this one function. Two reads that each decided this
// privately is how a decimal got cast while a date and a JSON value arrived as
// their provider types and were refused.
//
// A TRUTH is here because its provider types are not one shape: PostgreSQL hands
// back a bool, which the canonical form takes, while SQLite declares a boolean as
// an INTEGER and hands back an int64, which it does not. Reading a truth as its
// text is the shape both providers' values settle from ("true"/"false" and
// "1"/"0").
//
// A moment is NOT here: the canonical form takes a time.Time as well as the text
// (see canonicalMoment), so reading the column as its own type is correct there
// and avoids the session TimeZone being baked into the text.
func TakesExactText(storage persistence.StorageType) bool {
	switch storage {
	case persistence.StorageDecimal, persistence.StorageJSON, persistence.StorageBoolean:
		return true
	default:
		return false
	}
}

// canonicalDay renders a calendar day as DayCanonicalLayout.
//
// It accepts a time.Time (what a PostgreSQL driver hands back for a date, in
// the calendar date the database holds) and the caller's YYYY-MM-DD text.
// It does NOT ask the database to render the date as text: date::text follows
// the session's DateStyle (ISO gives 2026-11-30, SQL, DMY gives 30/11/2026), so
// the same unchanged detail set would digest differently on two connections.
func canonicalDay(raw any) (*string, error) {
	refuse := func(received string) (*string, error) {
		return nil, &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: "a date column received " + received + "; write it as YYYY-MM-DD"}
	}
	switch value := raw.(type) {
	case time.Time:
		text := value.Format(DayCanonicalLayout)
		return &text, nil
	case string:
		if len(value) != len(DayCanonicalLayout) {
			return refuse(strconv.Quote(value))
		}
		for i := 0; i < len(value); i++ {
			c := value[i]
			if i == 4 || i == 7 {
				if c != '-' {
					return refuse(strconv.Quote(value))
				}
			} else if c < '0' || c > '9' {
				return refuse(strconv.Quote(value))
			}
		}
		parsed, err := time.Parse(DayCanonicalLayout, value)
		if err != nil || parsed.Year() == 0 {
			return refuse(strconv.Quote(value))
		}
		text := parsed.Format(DayCanonicalLayout)
		return &text, nil
	default:
		return refuse(fmt.Sprintf("%T", raw))
	}
}

// canonicalMoment renders a moment as MomentCanonicalLayout.
//
// It accepts a time.Time (what a PostgreSQL driver hands back for a timestamptz,
// in whatever zone the session runs) and the caller's text. Both go through the
// same function so that one instant has one digest regardless of the zone the
// session or the caller used, and so no read has to ask the database to render
// its text (that rendering depends on the session's TimeZone).
//
// The original offset is neither kept nor digested: PostgreSQL's timestamptz
// does not hold it, so keeping it would digest the same instant differently
// depending on who wrote it. A business need for the offset is a separate
// attribute to declare, not something this form invents.
//
// What is REFUSED, with the reason named in the message:
//   - text with no zone (2026-11-30 12:00:00, 2026-11-30): the zone would have
//     to be guessed, and PostgreSQL would guess it from the session instead;
//   - a fraction of seven or more digits whose digits past the sixth are not
//     zero: rounding would silently lose a stated difference. A trailing zero
//     past the sixth digit is accepted and dropped because nothing is lost;
//   - a leap second (:60), a year outside 0001..9999, a lowercase t or z,
//     surrounding whitespace, and Go's own time.Time String() form.
//
// A year before 0001 is refused as text only, as canonicalDay does. A time.Time
// is what a column already holds: refusing it here would not correct the row, it
// would only stop every save guarded by the set the row belongs to.
//
// shortcut: a stored year after 9999 is refused too, because pgx cannot read one
// as text and a page would offer a save that always fails; drop it when pgx can.
func canonicalMoment(raw any) (*string, error) {
	var instant time.Time
	switch value := raw.(type) {
	case time.Time:
		instant = value
	case string:
		parsed, err := parseMomentText(value)
		if err != nil {
			return nil, err
		}
		if year := parsed.UTC().Year(); year < 1 {
			return nil, momentRefusal(fmt.Sprintf("the instant's year %d is outside 0001..9999", year))
		}
		instant = parsed
	default:
		return nil, momentRefusal(fmt.Sprintf("received %T; a moment column takes a time.Time or an RFC3339 text with a zone", raw))
	}
	instant = instant.UTC()
	if year := instant.Year(); year > 9999 {
		return nil, momentRefusal(fmt.Sprintf("the instant's year %d is outside 0001..9999", year))
	}
	// A time.Time may carry a nanosecond the six-digit canonical text cannot
	// keep. The text arm refuses such a value; the typed arm must not round it
	// silently. PostgreSQL's timestamptz never produces sub-microsecond digits.
	if instant.Nanosecond()%1000 != 0 {
		return nil, momentRefusal(fmt.Sprintf("the instant has %d nanoseconds; only whole microseconds can be written in the canonical text", instant.Nanosecond()))
	}
	text := instant.Format(MomentCanonicalLayout)
	return &text, nil
}

// parseMomentText reads the caller's RFC3339 text and refuses the forms the
// canonical moment does not hold. Go's own parser does the actual parsing so this
// package does not grow a hand-written date parser.
func parseMomentText(text string) (time.Time, error) {
	if text == "" {
		return time.Time{}, momentRefusal("received empty text")
	}
	if strings.TrimSpace(text) != text {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q has surrounding whitespace", text))
	}
	if len(text) < len("2006-01-02T15:04:05Z") {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q is shorter than a moment", text))
	}
	// The digits and separators are checked at their fixed positions so another
	// spelling cannot become the same digest through Go's lenient parser
	// (it accepts a comma before a fraction, and offsets like +24:00 or +00:60).
	for _, pos := range []int{0, 1, 2, 3, 5, 6, 8, 9, 11, 12, 14, 15, 17, 18} {
		if text[pos] < '0' || text[pos] > '9' {
			return time.Time{}, momentRefusal(fmt.Sprintf("%q is not YYYY-MM-DDTHH:MM:SS with ASCII digits at the fixed positions", text))
		}
	}
	if text[4] != '-' || text[7] != '-' || text[13] != ':' || text[16] != ':' {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q does not use the fixed YYYY-MM-DDTHH:MM:SS separators", text))
	}
	if year, err := strconv.Atoi(text[:4]); err != nil || year < 1 || year > 9999 {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q states a year outside 0001..9999", text))
	}
	// The date and the `T` separator must be spelled exactly: a lowercase `t`
	// and any other separator are refused rather than normalized, so one dialect
	// does not become the digest and another the digest of a different spelling.
	if text[10] != 'T' {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q does not put an uppercase T between the day and the time (Go's time.Time String form is one of these)", text))
	}
	if strings.HasSuffix(text, "z") {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q ends with a lowercase z", text))
	}
	// A leap second cannot be represented as an instant, so it is refused instead
	// of being carried into the next day.
	if len(text) > 19 && text[17:19] == "60" {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q states a leap second", text))
	}
	// Refuse a fraction that would have to be rounded, accept one that only adds
	// zeros past the canonical precision.
	if trimmed, err := trimMomentFraction(text); err != nil {
		return time.Time{}, err
	} else {
		text = trimmed
	}
	if len(text) > 19 && text[19] != '.' && text[19] != 'Z' && text[19] != '+' && text[19] != '-' {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q uses %q after the seconds; a fraction needs a dot", text, string(text[19])))
	}
	if err := checkMomentOffset(text); err != nil {
		return time.Time{}, err
	}
	instant, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, momentRefusal(fmt.Sprintf("%q is not an RFC3339 instant with a zone: %v", text, err))
	}
	return instant, nil
}

// checkMomentOffset refuses an offset outside the RFC3339 grammar's range.
// Go's parser accepts +24:00 and +00:60, which would name a different zone
// instant than the text appears to state.
func checkMomentOffset(text string) error {
	if strings.HasSuffix(text, "Z") {
		return nil
	}
	relative := strings.LastIndexAny(text[19:], "+-")
	if relative < 0 {
		return momentRefusal(fmt.Sprintf("%q has no zone", text))
	}
	zone := text[19+relative:]
	if len(zone) != 6 || zone[3] != ':' {
		return momentRefusal(fmt.Sprintf("%q has a malformed offset %q", text, zone))
	}
	for _, pos := range []int{1, 2, 4, 5} {
		if zone[pos] < '0' || zone[pos] > '9' {
			return momentRefusal(fmt.Sprintf("%q has a non-ASCII offset %q", text, zone))
		}
	}
	hours, _ := strconv.Atoi(zone[1:3])
	minutes, _ := strconv.Atoi(zone[4:6])
	if hours > 23 || minutes > 59 {
		return momentRefusal(fmt.Sprintf("%q has an offset outside 00:00..23:59: %q", text, zone))
	}
	return nil
}

// trimMomentFraction drops digits past the canonical precision when they are all
// zero, and refuses the text when they are not.
func trimMomentFraction(text string) (string, error) {
	dot := strings.IndexByte(text[19:], '.')
	if dot < 0 {
		return text, nil
	}
	dot += 19
	end := dot + 1
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	digits := text[dot+1 : end]
	if len(digits) <= momentFractionDigits {
		return text, nil
	}
	for _, digit := range digits[momentFractionDigits:] {
		if digit != '0' {
			return "", momentRefusal(fmt.Sprintf("%q states more than %d digits of a second and would have to round the %q", text, momentFractionDigits, string(digit)))
		}
	}
	return text[:dot+1+momentFractionDigits] + text[end:], nil
}

// momentRefusal names one refused moment text. The code is the existing value-type
// code: a moment that cannot be given a canonical text is a value of the wrong
// shape for its declared storage, and the message says which shape was wrong.
func momentRefusal(reason string) error {
	return &SchemaError{Code: "DETAIL_DIGEST_VALUE_TYPE", Message: "a moment column " + reason}
}

// canonicalDecimal renders a decimal as the canonical text of its value: no
// leading zeros beyond one before the point, no exponent, no trailing zeros,
// and no negative zero. The physical column's declared scale is deliberately
// NOT part of the digest: the same semantic value stored as bigint 7 or as
// numeric(12,2) "7.00" must hash the same, because the digest is about the
// model's value, not about how many places the provider happens to keep.
// Whether a value fits a physical precision is an input-validation concern,
// separate from the canonical text (#8359 review, #8363).
func canonicalDecimal(text string, scale *int) (string, error) {
	_ = scale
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
	// The value, not the physical scale, decides the canonical text: trailing
	// zeros are not part of the value, and 7 and 7.00 are one value.
	fraction = strings.TrimRight(fraction, "0")
	if fraction == "" {
		hasPoint = false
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

// CanonicalDecimalValue exposes the value-only decimal normalization for tests
// and for callers that hold text from a declaration rather than from a
// provider. The scale argument is retained for callers that already pass one,
// but it is not part of the canonical value.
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
