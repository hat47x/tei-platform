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
	"strings"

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
			// Measured on PostgreSQL 17.12 with a varchar column: an ISO-8601
			// moment with an offset is kept as written, and so is one WITHOUT a
			// zone — the column refuses neither. So the zone is a requirement of
			// the meaning, not something the column enforces; saying "kept only
			// as text that states its zone" implied the column rejects the
			// zoneless form, which it does not. No reader takes a moment back
			// either way: the reader set has no moment reader, ReadDate refuses
			// a std.datetime attribute, and ReadText/ReadAny hand back the text.
			return convention("a moment is kept as the text written, with or without a zone (measured on PostgreSQL 17.12: a zoneless \"2026-03-31T12:34:56\" is kept too), so the meaning requires an offset but the column does not enforce one; no reader in this program takes a moment back — ReadText and ReadAny hand the text back and ReadDate refuses the attribute"), true
		case persistence.StorageInt64, persistence.StorageDecimal, persistence.StorageJSON:
			return lossy("a number keeps neither the zone nor the instant's own scale"), true
		case persistence.StorageBoolean:
			return lossy("a truth column keeps yes or no, not an instant"), true
		}
	case StdInteger:
		switch storage {
		case persistence.StorageInt64:
			// Measured on PostgreSQL 17.12: inserting 1.5 into an int8 column is
			// accepted and silently stored as 2. So the column keeps an integer
			// only when its caller writes one; when the caller writes a
			// fraction the value changes with no error. Calling that `exact`
			// was an over-claim, and this label is the correction.
			return convention("an integer column refuses no fraction: a caller that writes 1.5 gets back 2 with no error (measured on PostgreSQL 17.12), so only a caller that writes a whole number keeps its value"), true
		case persistence.StorageDecimal:
			return convention("a decimal column keeps an integer exactly, but it also admits a fraction the integer meaning forbids; nothing at the column rejects 1.5 (measured on PostgreSQL 17.12: 1.5 is stored as 1.500)"), true
		case persistence.StorageVarchar, persistence.StorageText:
			// Measured on PostgreSQL 17.12 with a varchar column: the column
			// keeps the spelling as written (`007` stays `007`, `1.5` stays
			// `1.5`), but the number reader refuses `007` (a leading zero is not
			// its decimal form) and ACCEPTS `1.5` as 3/2. So the column does not
			// keep an integer as such: it keeps a spelling the number reader may
			// refuse or read as a fraction. The earlier note said the exact
			// spelling "is accepted by the number reader", which is false for a
			// leading zero and, in the other direction, does not constrain the
			// value to a whole number.
			return convention("an integer is kept as the spelling written, but the number reader refuses a leading zero (007) and accepts a fraction (1.5 as 3/2), so the column keeps an integer only when the written spelling is the plain digits the reader takes as a whole number (measured on PostgreSQL 17.12)"), true
		case persistence.StorageJSON:
			return lossy("a JSON value does not say whether it is an integer"), true
		case persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageBoolean:
			return lossy("a date is not an integer"), true
		}
	case StdDecimal:
		switch storage {
		case persistence.StorageDecimal:
			// Measured on PostgreSQL 17.12: numeric(6,2) stores 1.2345 as 1.23
			// with no error, while a value above the declared precision is
			// refused with an overflow error. So a decimal column keeps the
			// value the declaration admits, not every value the type can
			// name: calling it `exact` was an over-claim, and this label is the
			// correction.
			return convention("a decimal column keeps only what its declared precision and scale admit: numeric(6,2) stores 1.2345 as 1.23 with no error, and a value above the declared precision is refused as an overflow (measured on PostgreSQL 17.12); a bare numeric keeps 1.2345 as written"), true
		case persistence.StorageVarchar, persistence.StorageText:
			return convention("a decimal is kept only as its exact spelling; the reader refuses a binary float and an exponent"), true
		case persistence.StorageInt64:
			// Measured on PostgreSQL 17.12: a NUMERIC value cast to int8 is
			// rounded with no error (1234.5678 -> 1235, 0.5 -> 1), while a TEXT
			// spelling holding a fraction is refused ("1234.5" -> 22P02). The
			// scale and the fraction are lost in one path and rejected in the
			// other; neither keeps the decimal.
			return lossy("a numeric value's fraction is rounded away with no error (measured on PostgreSQL 17.12: 1234.5678 -> 1235) while a text spelling holding a fraction is refused, and the scale is not kept either way"), true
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
			// Measured on PostgreSQL 17.12: the two ways in behave differently.
			// A NUMERIC value cast to int8 is rounded with no error
			// (1234.5678 -> 1235, 0.5 -> 1, 10.49 -> 10, -10.49 -> -10), while a
			// TEXT spelling holding a fraction is refused ("1.5" -> 22P02). So
			// the fraction is not "dropped" in one single way, and neither path
			// keeps the unit.
			return lossy("an integer column rounds a numeric value's fraction with no error (measured on PostgreSQL 17.12: 1234.5678 -> 1235, 0.5 -> 1, -10.49 -> -10) and refuses a text spelling that holds one; it carries no unit either way"), true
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
			// Measured on PostgreSQL 17.12: a jsonb `true` reaches a Go caller as
			// bytes holding the bare word `true`, the truth reader accepts it (so
			// a truth rule IS decided from a JSON boolean), and an `any` input
			// REFUSES it because the bare word reads as both a text and a truth.
			// The earlier note had this backwards: it said JSON was readable only
			// as `any`, when in fact `any` is the one reader that refuses it.
			return convention("a JSON true/false arrives as the bare word without quotes, so the truth reader accepts it and a truth rule is decided from it; an `any` input refuses the same word because it reads as both a text and a truth"), true
		case persistence.StorageInt64, persistence.StorageDecimal, persistence.StorageDateTimeTZ, persistence.StorageDate:
			return lossy("a number or a date is not a truth; the reader refuses it rather than reading a zero or a non-zero as false or true"), true
		}
	case StdJSON:
		switch storage {
		case persistence.StorageJSON:
			// Measured on PostgreSQL 17.12: the `json` type keeps the document
			// as written ({"b":1,"a":2} stays in that order and duplicate keys
			// stay), but `jsonb` normalizes it ({"a": 2, "b": 1}, duplicate keys
			// dropped). Both project to `std.json` and both are stored as the
			// `json` storage type, so the table cannot call the pair `exact`:
			// which physical type the provider chose decides whether the
			// document comes back as written. This label is the correction.
			return convention("a json column keeps the document only if the provider chose the text-preserving type: PostgreSQL's `json` returns {\"b\":1,\"a\":2} as written, but `jsonb` returns {\"a\": 2, \"b\": 1} and drops duplicate keys (measured on PostgreSQL 17.12), and the declaration does not say which one the provider will pick"), true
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
// this program accepts. It answers both directions:
//
//   - Pairs and Projections are the semantic -> storage direction (what storage
//     carries a meaning, and what this program proposes);
//   - PhysicalTypes is the storage -> semantic direction (what a column
//     describes, and whether a reader takes it back).
//
// The two are stated in one table on purpose. A proposal is only worth making if
// the projection can read it back, and the cycle law that ties them
// (TestTheProjectionIsARetraction) is the reason this table exists at all.
type Table struct {
	SchemaVersion string                    `json:"schemaVersion"`
	Effect        string                    `json:"effect"`
	StdTypes      []StdType                 `json:"stdTypes"`
	StorageTypes  []persistence.StorageType `json:"storageTypes"`
	Pairs         []Pair                    `json:"pairs"`
	// Projections is the reverse direction, one row per physical type.
	Projections []Projection `json:"projections"`
	// Hazards names the meaning losses a reader must know before trusting a
	// column: the table states them once, in sentences, because they are the
	// part a per-pair classification cannot say.
	Hazards         []string `json:"hazards"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// Projection is one physical type: what meaning it describes, the storage type
// it realises when one exists, and how a reader takes a value back.
type Projection struct {
	PhysicalType string                  `json:"physicalType"`
	StdType      StdType                 `json:"stdType"`
	Storage      persistence.StorageType `json:"storage,omitempty"`
	// ReadBack is empty when the column has no storage type (`bytea`): there is
	// no storage to read a value back as.
	ReadBack ReadBack `json:"readBack,omitempty"`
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
		Projections:   projectionsOf(),
		Hazards: []string{
			"std.money has no storage that carries the currency unit: decimal keeps the amount exactly and still cannot say 1000 JPY or 1000 USD, so a reader must find the unit in the declaration or in a second column",
			"std.datetime has a storage (datetime-tz), but the rule evaluator reads no moment kind: a rule cannot be decided from a datetime column today",
			"std.time and std.binary have no storage type of their own: time can only be spelled in text, and binary cannot be stored in this vocabulary at all; std.boolean does have one (boolean), while spelling a truth in text is a convention that is kept",
			"a decimal column keeps only what its declared precision and scale admit: numeric(6,2) stores 1.2345 as 1.23 with no error, and a value above the declared precision is refused as an overflow (measured on PostgreSQL 17.12); std.decimal is therefore a convention on the declared width, not an exact type",
			"a calendar day in varchar or text is read only in the form YYYY-MM-DD; another convention is refused rather than converted",
			"varchar is bounded by the provider (Oracle's VARCHAR2(255)); a longer text is refused, not truncated, so text-to-varchar is a convention with a limit",
			"an integer column refuses no fraction: a caller that writes 1.5 into int8 gets 2 back with no error (measured on PostgreSQL 17.12), and a decimal column stores it as 1.500; std.integer is therefore a convention on the written form, not an exact type",
			"a json column does not return the document as written when the provider chose the normalizing type: PostgreSQL's `jsonb` reorders keys and drops duplicate keys (measured on PostgreSQL 17.12), while `json` keeps the text; since both realize the same storage type, a declaration cannot say which one it will get",
			"a blank-padded character column is not a text storage: char(10) reads 'ab  ' back as 'ab' with length 2 because a blank-padded column strips the trailing blanks (measured on PostgreSQL 17.12), while text and varchar keep them; that is SQL's own answer, and the driver hands a client the text padded to the width, so TEI's PostgreSQL reads remove the trailing U+0020 of a bpchar result column; so char and bpchar describe std.text without naming a storage",
			"a case-insensitive text column is not the text storage: citext keeps 'AbC' as written and compares it case-insensitively, so 'AbC'::citext = 'abc'::citext is true while 'AbC'::text = 'abc'::text is false (measured on PostgreSQL 17.12); a rule that compares text is decided differently, so citext describes std.text without naming a storage",
		},
		AuthorityLimits: []string{
			"the-table-describes-meaning-and-validation-it-does-not-change-a-mapping",
			"a-silent-pair-is-not-a-permission-and-not-evidence-that-the-meaning-survives",
			"a-proposal-is-an-answer-to-a-database-owner-not-a-changed-column",
			"this-table-is-pinned-against-internal-validation-for-the-whole-matrix-and-the-pin-does-not-replace-the-validator",
		},
	}
}

// projectionsOf builds the reverse direction from the physical table, in table
// order, so the JSON a caller reads has one row per physical type.
func projectionsOf() []Projection {
	out := make([]Projection, 0, len(PhysicalTypes))
	for _, entry := range PhysicalTypes {
		std, ok := SemanticTypeForPhysicalType(entry.Name)
		if !ok {
			continue
		}
		projection := Projection{PhysicalType: entry.Name, StdType: std, Storage: entry.Storage}
		if entry.Storage != "" {
			readBack, known := ReadBackFor(std, entry.Storage)
			if known {
				projection.ReadBack = readBack
			}
		}
		out = append(out, projection)
	}
	return out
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

// ReadBack records whether a reader in this program takes a stored value back
// as the declared type. It is separate from Meaning on purpose: a column can
// carry the meaning exactly (a `datetime-tz` column keeps the instant) while no
// rule evaluator reads a moment yet, and a column can be lossy and still be
// read.
type ReadBack string

const (
	// ReadBackExact means a reader takes the value back with no conversion the
	// declaration has to state.
	ReadBackExact ReadBack = "exact"
	// ReadBackConversion means a reader takes the value back only after a stated
	// conversion (a `date` column arrives as a `time.Time` and is turned into
	// YYYY-MM-DD text; a truth spelled in text is parsed).
	ReadBackConversion ReadBack = "conversion"
	// ReadBackUnsupported means no reader in this program takes the value back
	// as the declared type.
	ReadBackUnsupported ReadBack = "unsupported"
)

// ReadBacks lists every read-back value once, in report order.
var ReadBacks = []ReadBack{ReadBackExact, ReadBackConversion, ReadBackUnsupported}

// Known reports whether the value is one this table may return.
func (r ReadBack) Known() bool {
	for _, known := range ReadBacks {
		if r == known {
			return true
		}
	}
	return false
}

// ReadBackFor reports how a reader takes a value back for the pair. The pair
// itself must exist; an unknown pair is not a read-back answer.
func ReadBackFor(std StdType, storage persistence.StorageType) (ReadBack, bool) {
	pair, ok := PairFor(std, storage)
	if !ok {
		return "", false
	}
	switch {
	case pair.Meaning == MeaningUnrepresented:
		return ReadBackUnsupported, true
	case pair.Verdict == VerdictRefused:
		return ReadBackUnsupported, true
	case storage == persistence.StorageDate && (std == StdDate || std == StdDatetime):
		// The PostgreSQL runner turns a `date` column into YYYY-MM-DD text
		// before the reader sees it (queryruntime/postgres/calendar_day_column.go).
		return ReadBackConversion, true
	case std == StdDatetime:
		// No OperatorInput names a moment, so a rule cannot read one. Storage
		// and read-back for a person or a generated page are separate questions.
		return ReadBackUnsupported, true
	case storage == persistence.StorageText || storage == persistence.StorageVarchar:
		// Text spellings are parsed back by the readers that accept them.
		return ReadBackConversion, true
	case storage == persistence.StorageJSON:
		return ReadBackConversion, true
	default:
		return ReadBackExact, true
	}
}

// PhysicalType is one physical type a provider states for a column, what it
// realises as a storage type, and — separately — what meaning it describes.
type PhysicalType struct {
	// Provider names the provider that states the type, or "" for a spelling
	// every provider may report.
	Provider string
	// Name is the type as the catalog states it, lowercased and without a
	// schema qualifier or a length. A caller normalises before looking up.
	Name string
	// Storage is the storage type the name realises, or empty when the column
	// has no storage type in TEI's vocabulary. A name with no storage still
	// describes a meaning when Describes is set.
	Storage persistence.StorageType
	// Describes is the standard type the column holds, when the description is
	// known but no storage type re-declares it. `bytea` is the case: the column
	// is binary, and TEI has no binary storage type, so a projection can say
	// what the column is without proposing a way to write it back.
	//
	// Describes and Storage answer different questions. Conflating them would
	// either hide that a `bytea` column is binary (Storage empty, so
	// `db.unknown`) or claim a storage type that does not exist (Describes
	// empty, so `std.binary` with a `text` storage that would corrupt bytes).
	Describes StdType
}

// PhysicalTypes is the reverse table: every physical type this program knows,
// what storage it realises, and what meaning it describes. It is the one place
// a column's physical type is read, so the projection cannot state a storage the
// forward table does not have.
//
// A floating-point type appears in neither column on purpose. A
// `real`/`float4`/`float8` column holds a binary float, and the number reader
// refuses one (`a binary floating point value is not an exact decimal`). Naming
// it `std.decimal` made the projection produce an attribute a rule could not
// read. The entry is absent, so the projection says `db.unknown` and a reader
// sees "seen, not describable" instead of a false exactness.
var PhysicalTypes = []PhysicalType{
	{Name: "integer", Storage: persistence.StorageInt64},
	{Name: "int", Storage: persistence.StorageInt64},
	{Name: "int2", Storage: persistence.StorageInt64},
	{Name: "int4", Storage: persistence.StorageInt64},
	{Name: "int8", Storage: persistence.StorageInt64},
	{Name: "smallint", Storage: persistence.StorageInt64},
	{Name: "bigint", Storage: persistence.StorageInt64},
	{Name: "numeric", Storage: persistence.StorageDecimal},
	{Name: "decimal", Storage: persistence.StorageDecimal},
	// PostgreSQL's `money` type is NOT `decimal`. Measured on 17.12: a money
	// column stores 1234.5678 as 1,235 and 0.005 as 0, so it drops the fraction
	// entirely, and its printed form includes the server's currency symbol and
	// grouping (lc_monetary decides both). Mapping it to `decimal` made the
	// projection call a column `std.decimal` whose decimals are gone. The column
	// still describes an amount, and TEI has no storage type that carries a
	// money column's own behaviour, so it describes the meaning without naming a
	// storage.
	{Name: "money", Describes: StdMoney},
	// varchar and text are different storage types in the vocabulary, so they
	// are different rows here. Conflating them made the `std.code` proposal
	// (`varchar`) unreadable: the projection answered `std.text`.
	{Name: "varchar", Storage: persistence.StorageVarchar},
	{Name: "character varying", Storage: persistence.StorageVarchar},
	{Name: "nvarchar", Storage: persistence.StorageVarchar},
	{Name: "nvarchar2", Storage: persistence.StorageVarchar},
	{Name: "varchar2", Storage: persistence.StorageVarchar},
	{Name: "text", Storage: persistence.StorageText},
	// `char` is NOT `text`. Measured on PostgreSQL 17.12: char(10) stores
	// 'ab  ' and reads it back as 'ab' with length 2, because a blank-padded
	// character column strips the trailing blanks, while text and varchar keep
	// them (length 4). Mapping it to `text` made the projection call a column
	// exact whose value has already lost its trailing spaces. The column still
	// describes text, and TEI has no storage type that carries a char column's
	// blank padding, so it describes the meaning without naming a storage.
	{Name: "char", Describes: StdText},
	{Name: "bpchar", Describes: StdText},
	{Name: "string", Storage: persistence.StorageText},
	{Name: "name", Storage: persistence.StorageText},
	// `citext` is NOT `text`. Measured on PostgreSQL 17.12: a citext column
	// keeps the value as written ('AbC' stays 'AbC' with length 3, exactly like
	// text), but it compares case-insensitively: 'AbC'::citext = 'abc'::citext
	// is true while 'AbC'::text = 'abc'::text is false. So a rule that compares
	// text would be decided differently on the same stored value, and mapping
	// citext to the `text` storage type claimed the comparison was the text
	// one. The column still describes text, and TEI has no storage type that
	// carries a case-insensitive comparison, so it describes the meaning
	// without naming a storage.
	{Name: "citext", Describes: StdText},
	{Name: "clob", Storage: persistence.StorageText},
	{Name: "boolean", Storage: persistence.StorageBoolean},
	{Name: "bool", Storage: persistence.StorageBoolean},
	{Name: "date", Storage: persistence.StorageDate},
	// A moment is an instant, so only the types that CARRY a zone describe one.
	// `timestamp`, `timestamp without time zone` and `datetime` hold a wall clock
	// whose zone the column does not keep: adopting them as a moment would have
	// the product guess the zone, which the moment canonical form refuses
	// (#8981).
	{Name: "timestamptz", Storage: persistence.StorageDateTimeTZ},
	{Name: "timestamp with time zone", Storage: persistence.StorageDateTimeTZ},
	{Name: "json", Storage: persistence.StorageJSON},
	{Name: "jsonb", Storage: persistence.StorageJSON},
	// Binary: the column is binary, and no storage type carries it. A
	// projection says so; a proposal has nothing to offer.
	{Name: "bytea", Describes: StdBinary},
	{Name: "blob", Describes: StdBinary},
	{Name: "binary", Describes: StdBinary},
}

// StorageForPhysicalType returns the storage type a physical type realises.
// The name is normalised the way the introspector states it: lowercased,
// without a schema qualifier and without a parenthesised length. A name the
// table does not hold, or one with no storage type, is reported as unknown, and
// the caller must not read that as "an exact decimal" or any other type.
func StorageForPhysicalType(physicalType string) (persistence.StorageType, bool) {
	entry, ok := physicalTypeEntry(physicalType)
	if !ok || entry.Storage == "" {
		return "", false
	}
	return entry.Storage, true
}

func physicalTypeEntry(physicalType string) (PhysicalType, bool) {
	normalized := normalizePhysicalTypeName(physicalType)
	for _, entry := range PhysicalTypes {
		if entry.Name == normalized {
			return entry, true
		}
	}
	return PhysicalType{}, false
}

// PhysicalTypeNamesForStorage lists the physical spellings that realise one
// storage type, in table order. It is the inverse of StorageForPhysicalType and
// lets a caller check that a proposal can be read back: a storage type with no
// spelling here is one the projection could never name.
func PhysicalTypeNamesForStorage(storage persistence.StorageType) []string {
	var out []string
	for _, entry := range PhysicalTypes {
		if entry.Storage == storage {
			out = append(out, entry.Name)
		}
	}
	return out
}

// SemanticTypeForPhysicalType answers the projection's question: what meaning
// does this column describe? A column whose description is known but whose
// storage type does not exist (`bytea`) still answers: the projection says what
// the column is, and a reader learns that no storage type writes it back.
//
// For a column with a storage type, the answer is the standard type whose
// proposal is that storage (Preferred's inverse), with two rules:
//
//   - the chosen standard type must carry the storage at least as a declared
//     convention, never as `lossy` or `unrepresented` — a column that loses the
//     meaning is not a declaration of it;
//   - a storage type that several standard types claim is resolved by
//     Preferred, so the projection and the proposal agree. `decimal` is
//     `std.decimal` (not `std.money`: the unit is not in the column).
//
// A physical type the table does not hold, or a storage type no standard type
// proposes, is reported as unknown.
func SemanticTypeForPhysicalType(physicalType string) (StdType, bool) {
	entry, ok := physicalTypeEntry(physicalType)
	if !ok {
		return "", false
	}
	if entry.Describes != "" {
		return entry.Describes, true
	}
	if entry.Storage == "" {
		return "", false
	}
	return SemanticTypeForStorage(entry.Storage)
}

// SemanticTypeForStorage answers the projection's question for one storage type:
// which meaning does a column of this storage describe? The answer is the most
// general meaning the storage carries, stated once per storage type, because the
// forward direction is not injective.
//
// The cycle is deliberately not injective: `varchar` is a proposal for both
// `std.code` and `std.identifier`, and `decimal` for both `std.decimal` and
// `std.money`. A column does not say which of them it holds, so the projection
// answers the general one (`std.text`, `std.decimal`) and a reader who needs the
// narrower meaning declares it. Picking the first type in report order instead
// would answer `std.code` for every varchar column, which is a meaning the
// column never stated.
func SemanticTypeForStorage(storage persistence.StorageType) (StdType, bool) {
	general, ok := canonicalMeaningOfStorage[storage]
	if !ok {
		return "", false
	}
	return general, true
}

// canonicalMeaningOfStorage is the projection's one answer per storage type. A
// storage type absent here has no meaning this program states (there is none:
// every storage type carries one).
var canonicalMeaningOfStorage = map[persistence.StorageType]StdType{
	persistence.StorageInt64:      StdInteger,
	persistence.StorageVarchar:    StdText,
	persistence.StorageText:       StdText,
	persistence.StorageDateTimeTZ: StdDatetime,
	persistence.StorageDate:       StdDate,
	persistence.StorageDecimal:    StdDecimal,
	persistence.StorageJSON:       StdJSON,
	persistence.StorageBoolean:    StdBoolean,
}

func normalizePhysicalTypeName(physicalType string) string {
	normalized := strings.ToLower(strings.TrimSpace(physicalType))
	if dot := strings.LastIndex(normalized, "."); dot >= 0 {
		normalized = normalized[dot+1:]
	}
	if open := strings.Index(normalized, "("); open >= 0 {
		normalized = normalized[:open]
	}
	return strings.TrimSpace(normalized)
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
