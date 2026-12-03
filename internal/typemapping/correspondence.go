// Package typemapping describes, read-only, how TEI's standard semantic types
// correspond to the storage types a persistence mapping may declare, and what
// storage this program would propose for an attribute.
//
// It is a description, not a second validator. internal/validation owns the
// verdicts: the three checks that refuse a (semantic type, storage type) pair
// (PERSISTENCE_CALENDAR_DATE_STORED_AS_MOMENT, PERSISTENCE_MOMENT_STORED_AS_DATE,
// PERSISTENCE_CALENDAR_DATE_STORED_AS_NUMBER) live there. This package states
// the same refusals in one table so a reader does not have to reconstruct them
// from three separate branches, and correspondence_test.go pins the table
// against validation's own output for the whole std-type x storage matrix, so
// the two cannot drift apart silently.
//
// Two questions are kept apart on purpose:
//
//   - Validation is what `tei validate` does with the pair: refuse it, or say
//     nothing. "Say nothing" is not "carries the meaning"; it is only the
//     absence of a check.
//   - Meaning is this package's judgement of whether the storage can carry the
//     declared meaning: exactly, only under a stated spelling, not at all.
//
// A pair can be lossy and still be silent at validation time. That gap is the
// reason this table exists, and it is reported rather than hidden.
//
// Nothing here changes a mapping, creates a column, or claims that a proposed
// storage was applied. A proposal is an answer to a database owner.
package typemapping

import (
	"sort"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// CorrespondenceSchemaVersion identifies the read-only table. A caller branches
// on it; a test names it.
const CorrespondenceSchemaVersion = "tei.typemapping.correspondence/v0"

// StdType is one primitive meaning of TEI's standard semantic type library. The
// values are the canonical IDs internal/stdlib declares, so a caller can compare
// them with an attribute's TypeRef after resolving aliases.
type StdType string

const (
	StdBinary     StdType = "std.binary"
	StdBoolean    StdType = "std.boolean"
	StdCode       StdType = "std.code"
	StdDate       StdType = "std.date"
	StdDatetime   StdType = "std.datetime"
	StdDecimal    StdType = "std.decimal"
	StdIdentifier StdType = "std.identifier"
	StdInteger    StdType = "std.integer"
	StdJSON       StdType = "std.json"
	StdMoney      StdType = "std.money"
	StdText       StdType = "std.text"
	StdTime       StdType = "std.time"
)

// StdTypes lists every standard primitive once, in report order.
var StdTypes = []StdType{
	StdBinary, StdBoolean, StdCode, StdDate, StdDatetime, StdDecimal,
	StdIdentifier, StdInteger, StdJSON, StdMoney, StdText, StdTime,
}

// Known reports whether the value is one of the standard primitives.
func (t StdType) Known() bool {
	for _, known := range StdTypes {
		if t == known {
			return true
		}
	}
	return false
}

// Meaning is how well a storage type carries a semantic type.
type Meaning string

const (
	// MeaningExact means the storage carries the value and the meaning, and a
	// reader takes it back without a convention the declaration has to state.
	MeaningExact Meaning = "exact"
	// MeaningDeclaredConvention means the value survives only under a spelling
	// or limit the declaration must state (a day as text in YYYY-MM-DD, a truth
	// spelled true/false, a text within the provider's varchar length).
	MeaningDeclaredConvention Meaning = "declared-convention"
	// MeaningLossy means the storage can hold a value but not the declared
	// meaning, so a read-back cannot recover what the declaration claimed.
	MeaningLossy Meaning = "lossy"
	// MeaningUnrepresented means no storage type in the closed vocabulary
	// carries the meaning at all.
	MeaningUnrepresented Meaning = "unrepresented"
)

// Meanings lists every meaning classification once, in report order.
var Meanings = []Meaning{
	MeaningExact, MeaningDeclaredConvention, MeaningLossy, MeaningUnrepresented,
}

// Known reports whether the value is one this table may return.
func (m Meaning) Known() bool {
	for _, known := range Meanings {
		if m == known {
			return true
		}
	}
	return false
}

// ValidationVerdict is what `tei validate` does with one pair.
type ValidationVerdict string

const (
	// VerdictRefused means validation reports an error for the pair.
	VerdictRefused ValidationVerdict = "refused"
	// VerdictSilent means validation says nothing about the pair. Silent is not
	// a permission and not a claim that the meaning survives.
	VerdictSilent ValidationVerdict = "silent"
)

// Verdicts lists every validation verdict once, in report order.
var Verdicts = []ValidationVerdict{VerdictRefused, VerdictSilent}

// Pair is one (semantic type, storage type) answer.
type Pair struct {
	StdType StdType                 `json:"stdType"`
	Storage persistence.StorageType `json:"storage"`
	Meaning Meaning                 `json:"meaning"`
	Verdict ValidationVerdict       `json:"validation"`
	// RefusalCode names the diagnostic internal/validation reports for a
	// refused pair, so a reader can find the check that produced the verdict.
	RefusalCode string `json:"refusalCode,omitempty"`
	// Note states the convention or the loss in one sentence. An exact pair has
	// no note: there is nothing the declaration has to add.
	Note string `json:"note,omitempty"`
}

// Classification is one pair before it is stamped with a layout-independent
// storage name; it keeps the table readable.
type classification struct {
	meaning Meaning
	verdict ValidationVerdict
	code    string
	note    string
}

func exact() classification { return classification{meaning: MeaningExact, verdict: VerdictSilent} }

func convention(note string) classification {
	return classification{meaning: MeaningDeclaredConvention, verdict: VerdictSilent, note: note}
}

func lossy(note string) classification {
	return classification{meaning: MeaningLossy, verdict: VerdictSilent, note: note}
}

func absent(note string) classification {
	return classification{meaning: MeaningUnrepresented, verdict: VerdictSilent, note: note}
}

func refused(code, note string) classification {
	return classification{meaning: MeaningLossy, verdict: VerdictRefused, code: code, note: note}
}

// CalendarDateStoredAsMoment is the code validation reports for a calendar date
// kept as a moment in time. The name is repeated here because the table states
// the refusal; correspondence_test.go holds the two to each other.
const (
	CalendarDateStoredAsMoment = "PERSISTENCE_CALENDAR_DATE_STORED_AS_MOMENT"
	MomentStoredAsDate         = "PERSISTENCE_MOMENT_STORED_AS_DATE"
	CalendarDateStoredAsNumber = "PERSISTENCE_CALENDAR_DATE_STORED_AS_NUMBER"
)

// classify is the whole correspondence, written as the rule that decides it.
// Every branch states why; an unlisted storage type is not classified here and
// the caller must not treat a zero value as an answer.
func classify(std StdType, storage persistence.StorageType) (classification, bool) {
	switch std {
	case StdDate:
		switch storage {
		case persistence.StorageDate:
			return exact(), true
		case persistence.StorageVarchar, persistence.StorageText:
			return convention("a day is kept only in the form YYYY-MM-DD; the reader refuses any other spelling instead of converting it"), true
		case persistence.StorageDateTimeTZ:
			return refused(CalendarDateStoredAsMoment, "a moment's day depends on a zone the record does not hold"), true
		case persistence.StorageInt64, persistence.StorageDecimal, persistence.StorageJSON:
			return refused(CalendarDateStoredAsNumber, "20260401 and 2026-04-01 are the same day only in a convention the column does not state"), true
		case persistence.StorageBoolean:
			// The refusal is the same one (`a day is not a number`), but the
			// reason is not: a truth column holds yes or no, and there is no
			// convention in which a day is a truth. Naming 20260401 here would
			// describe a number column the record does not have.
			return refused(CalendarDateStoredAsNumber, "a truth column holds yes or no; there is no convention in which a calendar day is a truth, and the reader refuses a bool for a date input"), true
		}
	case StdDatetime:
		switch storage {
		case persistence.StorageDateTimeTZ:
			return exact(), true
		case persistence.StorageDate:
			return refused(MomentStoredAsDate, "a day column keeps no time of day and no zone, so which day a moment falls on depends on the zone the write ran in"), true
		case persistence.StorageVarchar, persistence.StorageText:
			return convention("a moment is kept only as text that states its zone (ISO-8601 with an offset); no reader in this program takes it back yet"), true
		case persistence.StorageInt64, persistence.StorageDecimal, persistence.StorageJSON:
			return lossy("a number keeps neither the zone nor the instant's own scale"), true
		case persistence.StorageBoolean:
			return lossy("a truth column keeps yes or no, not an instant"), true
		}
	case StdInteger:
		switch storage {
		case persistence.StorageInt64:
			return exact(), true
		case persistence.StorageDecimal:
			return convention("a decimal column keeps an integer exactly, but it also admits a fraction the integer meaning forbids; nothing at the column rejects 1.5"), true
		case persistence.StorageVarchar, persistence.StorageText:
			return convention("an integer is kept as its exact decimal spelling, which the number reader accepts"), true
		case persistence.StorageJSON:
			return lossy("a JSON value does not say whether it is an integer"), true
		case persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageBoolean:
			return lossy("a date is not an integer"), true
		}
	case StdDecimal:
		switch storage {
		case persistence.StorageDecimal:
			return exact(), true
		case persistence.StorageVarchar, persistence.StorageText:
			return convention("a decimal is kept only as its exact spelling; the reader refuses a binary float and an exponent"), true
		case persistence.StorageInt64:
			return lossy("an integer column drops the fraction"), true
		case persistence.StorageJSON:
			return lossy("a JSON number does not state its scale"), true
		case persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageBoolean:
			return lossy("a date is not a decimal"), true
		}
	case StdMoney:
		switch storage {
		case persistence.StorageDecimal:
			return convention("the amount is kept exactly, but the currency unit is not in the column; a second column or a declared unit is required to read the value back"), true
		case persistence.StorageInt64:
			return lossy("an integer column drops the fraction and still carries no unit"), true
		case persistence.StorageVarchar, persistence.StorageText:
			return lossy("a text column carries no declared unit and is not read as a number"), true
		case persistence.StorageJSON:
			return lossy("a JSON value carries no declared unit"), true
		case persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageBoolean:
			return lossy("a date is not an amount"), true
		}
	case StdText:
		switch storage {
		case persistence.StorageText:
			return exact(), true
		case persistence.StorageVarchar:
			return convention("varchar carries the text only up to the provider's length (Oracle's VARCHAR2 is 255 bytes); a longer text is refused, not truncated"), true
		case persistence.StorageJSON:
			return convention("a text is kept as one JSON string value; getting the text back requires unwrapping the JSON, which no reader in this program does yet"), true
		case persistence.StorageInt64, persistence.StorageDecimal, persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageBoolean:
			return lossy("the reader refuses a non-text value for a text input instead of printing it"), true
		}
	case StdIdentifier:
		switch storage {
		case persistence.StorageVarchar, persistence.StorageText:
			return exact(), true
		case persistence.StorageInt64:
			// An integer-shaped identifier keeps its value exactly; what the
			// column narrows is the domain. The reference Workspace stores its
			// identifiers this way, so the note states the admitted form rather
			// than calling the declaration wrong.
			return convention("an identifier is kept only when its written form is a decimal integer within the int64 range; a leading zero, a letter or a separator is not representable"), true
		case persistence.StorageDecimal:
			return convention("an identifier is kept only when its written form is a decimal within the column's width; the written form is not recoverable when the column drops leading zeros"), true
		case persistence.StorageJSON:
			return lossy("a JSON value does not state that the value is an identifier, and the reader takes a JSON string back only as a text"), true
		case persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageBoolean:
			return lossy("a date is not an identifier"), true
		}
	case StdCode:
		switch storage {
		case persistence.StorageVarchar:
			return exact(), true
		case persistence.StorageText:
			return exact(), true
		case persistence.StorageInt64:
			return convention("a code is kept only when its written form is a decimal integer within the int64 range; the form a code is recognised by (a prefix, a dash, a check letter) is not representable"), true
		case persistence.StorageDecimal:
			return convention("a code is kept only when its written form is a decimal within the column's width"), true
		case persistence.StorageJSON:
			return lossy("a JSON value does not state that the value is a code, and the reader takes a JSON string back only as a text"), true
		case persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageBoolean:
			return lossy("a date is not a code"), true
		}
	case StdBoolean:
		switch storage {
		case persistence.StorageBoolean:
			// Main added the native boolean column with a real PostgreSQL test:
			// a truth read from it decides a truth rule without being spelled.
			return exact(), true
		case persistence.StorageVarchar, persistence.StorageText:
			return convention("a truth is kept only as the words true or false; the reader refuses any other spelling instead of reading it as false"), true
		case persistence.StorageJSON:
			return convention("a JSON true/false keeps the truth, but the reader takes JSON back only as a value of an `any` input"), true
		case persistence.StorageInt64, persistence.StorageDecimal, persistence.StorageDateTimeTZ, persistence.StorageDate:
			return lossy("a number or a date is not a truth; the reader refuses it rather than reading a zero or a non-zero as false or true"), true
		}
	case StdJSON:
		switch storage {
		case persistence.StorageJSON:
			return exact(), true
		case persistence.StorageText:
			return convention("JSON is kept as its text and is read back only as text"), true
		case persistence.StorageVarchar:
			return convention("JSON is kept as text within the provider's varchar length"), true
		case persistence.StorageBoolean:
			return lossy("a boolean column is not a JSON document"), true
		case persistence.StorageInt64, persistence.StorageDecimal, persistence.StorageDateTimeTZ, persistence.StorageDate:
			return lossy("a scalar column is not a JSON document"), true
		}
	case StdTime:
		return absent("the closed storage vocabulary has no time-of-day type; a time can only be written into text as a spelling no reader takes back"), true
	case StdBinary:
		return absent("the closed storage vocabulary has no binary type; there is no spelling this program reads bytes back from"), true
	}
	return classification{}, false
}

// Preferred returns the storage type this program would propose for a semantic
// type, and whether it proposes one at all. A type with no storage that carries
// its meaning gets no proposal: guessing one would put a loss into a suggestion,
// where a reader would take it for advice rather than for a warning.
func Preferred(std StdType) (persistence.StorageType, bool) {
	switch std {
	case StdDate:
		return persistence.StorageDate, true
	case StdDatetime:
		return persistence.StorageDateTimeTZ, true
	case StdInteger:
		return persistence.StorageInt64, true
	case StdDecimal:
		return persistence.StorageDecimal, true
	case StdMoney:
		return persistence.StorageDecimal, true
	case StdText:
		return persistence.StorageText, true
	case StdIdentifier, StdCode:
		return persistence.StorageVarchar, true
	case StdJSON:
		return persistence.StorageJSON, true
	case StdBoolean:
		return persistence.StorageBoolean, true
	}
	return "", false
}

// Table is the whole correspondence for the standard types and the storage types
// this program accepts.
type Table struct {
	SchemaVersion string                    `json:"schemaVersion"`
	Effect        string                    `json:"effect"`
	StdTypes      []StdType                 `json:"stdTypes"`
	StorageTypes  []persistence.StorageType `json:"storageTypes"`
	Pairs         []Pair                    `json:"pairs"`
	// Hazards names the meaning losses a reader must know before trusting a
	// column: the table states them once, in sentences, because they are the
	// part a per-pair classification cannot say.
	Hazards         []string `json:"hazards"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// Correspondence returns the whole table. It is deterministic: the same
// version returns the same rows in the same order.
func Correspondence() Table {
	storageTypes := append([]persistence.StorageType(nil), persistence.StorageTypes...)
	sort.Slice(storageTypes, func(i, j int) bool { return storageTypes[i] < storageTypes[j] })
	stdTypes := append([]StdType(nil), StdTypes...)
	pairs := make([]Pair, 0, len(stdTypes)*len(storageTypes))
	for _, std := range stdTypes {
		for _, storage := range storageTypes {
			answer, ok := classify(std, storage)
			if !ok {
				continue
			}
			pairs = append(pairs, Pair{
				StdType:     std,
				Storage:     storage,
				Meaning:     answer.meaning,
				Verdict:     answer.verdict,
				RefusalCode: answer.code,
				Note:        answer.note,
			})
		}
	}
	return Table{
		SchemaVersion: CorrespondenceSchemaVersion,
		Effect:        "read-only",
		StdTypes:      stdTypes,
		StorageTypes:  storageTypes,
		Pairs:         pairs,
		Hazards: []string{
			"std.money has no storage that carries the currency unit: decimal keeps the amount exactly and still cannot say 1000 JPY or 1000 USD, so a reader must find the unit in the declaration or in a second column",
			"std.datetime has a storage (datetime-tz), but the rule evaluator reads no moment kind: a rule cannot be decided from a datetime column today",
			"std.time and std.binary have no storage type of their own: time can only be spelled in text, and binary cannot be stored in this vocabulary at all; std.boolean does have one (boolean), while spelling a truth in text is a convention that is kept",
			"a calendar day in varchar or text is read only in the form YYYY-MM-DD; another convention is refused rather than converted",
			"varchar is bounded by the provider (Oracle's VARCHAR2(255)); a longer text is refused, not truncated, so text-to-varchar is a convention with a limit",
		},
		AuthorityLimits: []string{
			"the-table-describes-meaning-and-validation-it-does-not-change-a-mapping",
			"a-silent-pair-is-not-a-permission-and-not-evidence-that-the-meaning-survives",
			"a-proposal-is-an-answer-to-a-database-owner-not-a-changed-column",
			"this-table-is-pinned-against-internal-validation-for-the-whole-matrix-and-the-pin-does-not-replace-the-validator",
		},
	}
}

// PairFor returns the one pair for (std, storage).
func PairFor(std StdType, storage persistence.StorageType) (Pair, bool) {
	answer, ok := classify(std, storage)
	if !ok {
		return Pair{}, false
	}
	return Pair{
		StdType:     std,
		Storage:     storage,
		Meaning:     answer.meaning,
		Verdict:     answer.verdict,
		RefusalCode: answer.code,
		Note:        answer.note,
	}, true
}

// ResolveStdType follows an attribute's TypeRef through the alias chain to the
// standard primitive it means. It reports false for a type this program does not
// know and for a foreign primitive (one that is not std.*), because a foreign
// primitive named like a standard one is a different meaning.
func ResolveStdType(types map[core.CanonicalID]semantic.Type, id core.CanonicalID) (StdType, bool) {
	current := id
	for depth := 0; depth < 16; depth++ {
		typ, ok := types[current]
		if !ok {
			return "", false
		}
		switch typ.Kind {
		case semantic.TypePrimitive:
			std := StdType(current)
			if !std.Known() {
				return "", false
			}
			return std, true
		case semantic.TypeAlias:
			if typ.Underlying == "" {
				return "", false
			}
			current = typ.Underlying
		default:
			return "", false
		}
	}
	return "", false
}

// TypesOf indexes every type of every namespace by ID, the way the validator
// reads a Workspace. A duplicate ID keeps the first, which is the order the
// namespaces are declared in.
func TypesOf(namespaces []semantic.Namespace) map[core.CanonicalID]semantic.Type {
	out := map[core.CanonicalID]semantic.Type{}
	for _, namespace := range namespaces {
		for _, typ := range namespace.Types {
			if _, exists := out[typ.ID]; exists {
				continue
			}
			out[typ.ID] = typ
		}
	}
	return out
}
