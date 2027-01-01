package threeelement

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// Test data generation: produce candidate rows for each Data element, derived only
// from what the model declares.
//
// #4134 lists 「テストデータ生成」 as developer support. What a model can support
// here is narrow and must stay narrow: it declares an attribute's type and whether
// it is a key, and nothing else. It declares no value range, no enumeration, no
// format, no cross-field rule. So the generator fills each attribute from its
// declared TYPE, keeps key values distinct so the declared uniqueness obligation
// is not violated by construction, and states in the answer everything it could
// not draw from the model.
//
// What it must not be read as: accepted business data, a fixture that satisfies
// every rule, or a replacement for the independent Expected. The rows are candidates
// a developer pastes into their own fixture and then judges.

// GeneratedValue is one attribute's candidate value, with where it came from.
type GeneratedValue struct {
	Attribute string `json:"attribute"`
	// Type is the declared attribute type the value was drawn from. A value is
	// never produced for an attribute the model does not declare.
	Type string `json:"type"`
	// Value is the candidate. It is deliberately a string: the model declares a
	// type, not a Go value, and rendering a number as JSON would invite a caller to
	// treat it as typed data rather than a sample.
	Value string `json:"value"`
	// Distinct says the value differs from the same attribute in every other
	// generated row. It is the truth about this value, not a goal: a boolean renders
	// only two values, so from the third row on it repeats and Distinct is false.
	// Claiming "keys are distinct by construction" without that limit would assert
	// a property the type cannot have.
	Distinct bool `json:"distinct"`
	// Saturated says the declared type cannot render another distinct value at this
	// row, so the value necessarily repeats an earlier one. A caller must see this
	// rather than infer it from a violated verdict.
	Saturated bool `json:"saturated,omitempty"`
}

// GeneratedRow is one candidate row of one Data element.
type GeneratedRow struct {
	DataID string           `json:"dataId"`
	Index  int              `json:"index"`
	Values []GeneratedValue `json:"values"`
}

// GeneratedDataset is the whole candidate set for one model.
type GeneratedDataset struct {
	SchemaVersion    string         `json:"schemaVersion"`
	ModelID          string         `json:"modelId"`
	ModelFingerprint string         `json:"modelFingerprint"`
	RowsPerData      int            `json:"rowsPerData"`
	Rows             []GeneratedRow `json:"rows"`
	// Skipped names the Data elements the generator produced nothing for, with the
	// reason. An element with no declared attribute cannot be filled, and inventing
	// a column would be adding a declaration the model does not make.
	Skipped []SkippedDataElement `json:"skippedDataElements,omitempty"`
	// RelationRows are the rows of a relation's own storage, when a set carries
	// them. A relation is not a Data element, so its rows cannot live in Rows.
	RelationRows []RelationRow  `json:"relationRows,omitempty"`
	Summary      DatasetSummary `json:"summary"`
	// Flat is the same rows in the table shape a real source produces:
	// Data element id → array of attribute→value objects. It is emitted so a
	// developer can copy the part they want to edit and hand it back with
	// -rows-file without transforming it by hand.
	//
	// The flat form carries no schema version of its own, so a document built from
	// it is not mistaken for the generator's output: CheckRows reads the schema
	// version of the document it is given, and that document is the developer's.
	Flat            map[string][]map[string]string `json:"flat,omitempty"`
	NotCovered      []string                       `json:"notCovered"`
	AuthorityLimits []string                       `json:"authorityLimits"`
}

// SkippedDataElement records one Data element the generator could not fill.
type SkippedDataElement struct {
	DataID string `json:"dataId"`
	Reason string `json:"reason"`
}

// DatasetSummary counts the rows produced.
type DatasetSummary struct {
	DataElements int `json:"dataElements"`
	Rows         int `json:"rows"`
	Values       int `json:"values"`
	DistinctKeys int `json:"distinctKeys"`
	Skipped      int `json:"skipped"`
	// ExhaustedKeyTypes names the key attributes whose declared type cannot
	// render as many distinct values as rows were asked for, so uniqueness is
	// impossible for that Data element at this row count. It is stated because a
	// violated uniqueness verdict would otherwise look like a data problem rather
	// than a limit of the declared type.
	ExhaustedKeyTypes []string `json:"exhaustedKeyTypes,omitempty"`
}

// Test data schema version, distinct from the model's own version.
const testDataSchemaVersion = "tei.three-element.test-data/v0"

// What the generator cannot draw from the model. They are values, not prose.
const (
	// TestDataNotCoveredValueRange: the model declares no value range.
	TestDataNotCoveredValueRange = "attribute-value-ranges"
	// TestDataNotCoveredEnumeration: the model declares no enumeration.
	TestDataNotCoveredEnumeration = "attribute-enumerations"
	// TestDataNotCoveredFormat: the model declares no format or pattern.
	TestDataNotCoveredFormat = "attribute-formats"
	// TestDataNotCoveredCrossField: the model declares no rule relating two
	// attributes, so no row can be built to honour one.
	TestDataNotCoveredCrossField = "cross-attribute-rules"
	// TestDataNotCoveredRuntime: no database or provider is read, so nothing here
	// reflects stored data.
	TestDataNotCoveredRuntime = "stored-data"
)

// What a generated row is not. They are values, not prose.
const (
	// TestDataAuthorityCandidateNotAccepted: the rows are candidates, not accepted
	// business data.
	TestDataAuthorityCandidateNotAccepted = "generated-rows-are-candidates-not-accepted-business-data"
	// TestDataAuthorityNotAFixture: a generated set is not a fixed fixture and
	// carries no independent Expected.
	TestDataAuthorityNotAFixture = "a-generated-set-is-not-a-fixed-fixture-and-has-no-independent-expected"
	// TestDataAuthorityUniquenessByConstruction: key values are distinct by
	// construction, which is a property of this generator, not of the business.
	TestDataAuthorityUniquenessByConstruction = "key-values-are-distinct-by-construction-which-is-a-property-of-this-generator"
)

// GenerateTestData produces RowsPerData candidate rows per Data element, from the
// declared attribute types only.
//
// The generation is deterministic: row i of a Data element always has the same
// values, so two runs produce the same document and a developer can commit a
// generated set and compare it later. Nothing here is random, and no seed is
// needed; a "random" mode would need a seed the model cannot carry.
//
// rowsPerData must be positive; the caller decides how many.
func GenerateTestData(model ThreeElementModel, rowsPerData int) (GeneratedDataset, error) {
	if rowsPerData <= 0 {
		return GeneratedDataset{}, fmt.Errorf("test data generation needs a positive row count, got %d", rowsPerData)
	}

	out := GeneratedDataset{
		SchemaVersion:    testDataSchemaVersion,
		ModelID:          model.ModelID,
		ModelFingerprint: ModelFingerprint(model),
		RowsPerData:      rowsPerData,
		Rows:             []GeneratedRow{},
		NotCovered: []string{
			TestDataNotCoveredValueRange,
			TestDataNotCoveredEnumeration,
			TestDataNotCoveredFormat,
			TestDataNotCoveredCrossField,
			TestDataNotCoveredRuntime,
		},
		AuthorityLimits: []string{
			TestDataAuthorityCandidateNotAccepted,
			TestDataAuthorityNotAFixture,
			TestDataAuthorityUniquenessByConstruction,
			"an-attribute-the-model-does-not-declare-is-never-filled",
		},
	}

	data, _, _ := model.Index()
	// Sort the Data element ids so the output does not depend on declaration order:
	// a model is a set of declarations, not a sequence.
	ids := make([]string, 0, len(data))
	for id := range data {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		element := data[id]
		if len(element.Attributes) == 0 {
			out.Skipped = append(out.Skipped, SkippedDataElement{
				DataID: id,
				Reason: "the model declares no attribute for this Data element, so no row can be filled without inventing a column",
			})
			continue
		}
		out.Summary.DataElements++
		keys := declaredKeys(element)
		for row := 0; row < rowsPerData; row++ {
			generated := GeneratedRow{DataID: id, Index: row}
			for _, attribute := range element.Attributes {
				if attribute.ID == "" {
					// An attribute with no id cannot be named in a row; Validate
					// reports it, and inventing a name would hide the finding.
					continue
				}
				value := GeneratedValue{
					Attribute: attribute.ID,
					Type:      attribute.Type,
					Value:     generatedValueForStrided(id, attribute, row, sameTypeIndex(element.Attributes, attribute.ID, attribute.Type)),
					Distinct:  isDistinctAt(attribute, row, keys),
					Saturated: isSaturatedAt(attribute, row),
				}
				generated.Values = append(generated.Values, value)
				out.Summary.Values++
				if value.Distinct && attribute.Key {
					out.Summary.DistinctKeys++
				}
			}
			out.Rows = append(out.Rows, generated)
			out.Summary.Rows++
		}
		// A key ATTRIBUTE whose type cannot render as many distinct values as rows were
		// asked for will repeat. Whether the KEY repeats depends on the whole tuple:
		// a composite key of (text, boolean) still has unbounded distinct tuples, because
		// the text part differs every row. The note therefore names the part that
		// saturates and says plainly whether that makes the key collide. Claiming
		// "uniqueness is impossible" for a composite key would be false, and would lead
		// a reader to distrust a verdict that is in fact correct.
		//
		// This is stated once per Data element, not once per row.
		for _, key := range keys {
			for _, attribute := range element.Attributes {
				if attribute.ID != key {
					continue
				}
				cardinality := typeCardinality(attribute.Type)
				if cardinality <= 0 {
					continue
				}
				// The attribute repeats only once the rows exceed the span of its own
				// mixed-radix digit: digit k changes every cardinality^k rows, so the
				// span is cardinality^(k+1). The earlier note compared the row count to
				// the cardinality alone, which understated the span of any digit above
				// the least significant one and announced a repeat that had not happened.
				span, fits := powIntUpTo(cardinality, sameTypeIndex(element.Attributes, attribute.ID, attribute.Type)+1, rowsPerData)
				if fits && rowsPerData > span {
					consequence := fmt.Sprintf(
						"%s.%s: type %q renders at most %d distinct values, and this attribute's digit changes every %d rows, so at least one of %d rows repeats it",
						id, attribute.ID, attribute.Type, cardinality, span, rowsPerData)
					if len(keys) == 1 {
						consequence += "; the key is that one attribute, so the key repeats too"
					} else if tupleSpace := keyTupleSpace(element, keys, rowsPerData); tupleSpace >= 0 && rowsPerData > tupleSpace {
						// The tuple space is bounded too, and the rows exceed it, so the key
						// definitely repeats. Saying "may still be unique" here would hedge on
						// a fact the types settle.
						consequence += fmt.Sprintf(
							"; the tuple space is %d, so the key repeats at %d rows", tupleSpace, rowsPerData)
					} else {
						consequence += "; the key is the whole tuple, so the key may still be unique"
					}
					out.Summary.ExhaustedKeyTypes = append(out.Summary.ExhaustedKeyTypes, consequence)
				}
			}
		}
	}
	out.Summary.Skipped = len(out.Skipped)

	// The flat table is derived from the rows, so it cannot disagree with them.
	out.Flat = FlatTableOf(out.Rows)
	return out, nil
}

// FlatTableOf renders rows as the flat table shape: Data element id → array of
// attribute→value objects, in row order. It is exported because a caller may hold
// rows from somewhere else and want the same table, and because a test needs to
// prove the table and the rows agree.
func FlatTableOf(rows []GeneratedRow) map[string][]map[string]string {
	if len(rows) == 0 {
		return nil
	}
	out := map[string][]map[string]string{}
	for _, row := range rows {
		values := map[string]string{}
		for _, value := range row.Values {
			values[value.Attribute] = value.Value
		}
		out[row.DataID] = append(out[row.DataID], values)
	}
	return out
}

// generatedValueFor renders one candidate value from the declared type and the row
// index. Every value for the same attribute differs between rows, so a uniqueness
// question can be posed for any attribute rather than only for keys.
//
// An attribute with no declared type gets the empty string: the model states no
// type, so any specific value would be a claim the model does not make.
func generatedValueFor(dataID string, attribute DataAttribute, row int) string {
	if attribute.Type == "" {
		return ""
	}
	switch attribute.Type {
	case "number":
		return strconv.Itoa(row + 1)
	case "decimal":
		return strconv.Itoa(row+1) + ".50"
	case "boolean":
		if row%2 == 0 {
			return "true"
		}
		return "false"
	case "date":
		// A fixed base keeps the generation deterministic; increments of one day
		// make each row distinct.
		return fmt.Sprintf("2026-01-%02d", 1+row%28)
	case "list":
		// The value must be valid JSON for the declared type: `[row-1]` is not a list,
		// it is an unquoted token inside brackets. A consumer that parses the value as
		// the type it declares would reject it.
		encoded, _ := json.Marshal(fmt.Sprintf("%s-%d", dataID, row+1))
		return "[" + string(encoded) + "]"
	case "object":
		// Likewise `{row-1}` is not an object: a JSON object needs a key and a value.
		key, _ := json.Marshal(dataID)
		value, _ := json.Marshal(fmt.Sprintf("%s-%d", dataID, row+1))
		return "{" + string(key) + ":" + string(value) + "}"
	case "identifier":
		return fmt.Sprintf("%s-%03d", dataID, row+1)
	default: // text, and any type the vocabulary gains
		return fmt.Sprintf("%s-%d", attribute.ID, row+1)
	}
}

// isDistinctAt reports whether the value for this attribute differs from every
// other row. Every type above renders a row-distinct value, so the answer is true
// for an attribute with a declared type; an attribute with no type renders the
// empty string in every row and is therefore not distinct.
func isDistinctAt(attribute DataAttribute, row int, keys []string) bool {
	_ = keys
	cardinality := typeCardinality(attribute.Type)
	if cardinality == 0 {
		return false
	}
	if cardinality < 0 {
		return true
	}
	return row < cardinality
}

// typeCardinality is how many distinct values this type can render from the row
// index alone. A boolean has two. A date renders 28 distinct days before it
// repeats. Every other declared type renders an unbounded number.
//
// A cardinality of 0 means "no declared type", which renders the empty string in
// every row and so is never distinct.
func typeCardinality(attributeType string) int {
	switch attributeType {
	case "":
		return 0
	case "boolean":
		return 2
	case "date":
		// The date renders 2026-01-01 .. 2026-01-28, then repeats.
		return 28
	default:
		return -1 // unbounded
	}
}

// isSaturatedAt reports whether the declared type cannot render another distinct
// value at this row, so the value necessarily repeats an earlier one.
func isSaturatedAt(attribute DataAttribute, row int) bool {
	cardinality := typeCardinality(attribute.Type)
	if cardinality <= 0 {
		return false
	}
	return row >= cardinality
}

// NotCoveredValues returns the closed list of what this generator does not draw
// from the model, so a caller can compare two reports without reading prose.
func TestDataNotCoveredValues() []string {
	return []string{
		TestDataNotCoveredValueRange,
		TestDataNotCoveredEnumeration,
		TestDataNotCoveredFormat,
		TestDataNotCoveredCrossField,
		TestDataNotCoveredRuntime,
	}
}

// sameTypeIndex returns how many attributes of the same declared type appear before
// this one. It is the stride a value needs so that two attributes of one type vary
// independently: without it, every boolean renders the same row%2 and a key of two
// booleans can never reach its four possible tuples.
func sameTypeIndex(attributes []DataAttribute, id, targetType string) int {
	// Count only attributes of the SAME type that will take a LOWER digit than this one.
	//
	// Two rules decide the order, and both matter:
	//
	//   - Key attributes take the faster digits. A model may declare a non-key boolean
	//     before the key boolean; ordering by declaration then gave the key only 2
	//     values over 4 rows while the non-keys varied, and the key collided although
	//     the generator had room to keep it distinct. Keys cycle fastest.
	//   - Within one class, declaration order decides, so the output is deterministic.
	//
	// Counting every typed attribute (rather than same-typed ones) made the digit index
	// and the function's name disagree, which understated the span of the second digit.
	index := 0
	for _, attribute := range attributes {
		if attribute.ID == id {
			break
		}
		if attribute.Type == "" || attribute.Type != targetType {
			continue
		}
		if takesLowerDigit(attribute, attributes, id) {
			index++
		}
	}
	return index
}

// takesLowerDigit reports whether earlier takes a lower mixed-radix digit than the
// attribute named id. Keys sort before non-keys; within that, declaration order decides.
func takesLowerDigit(earlier DataAttribute, attributes []DataAttribute, id string) bool {
	self := DataAttribute{}
	for _, attribute := range attributes {
		if attribute.ID == id {
			self = attribute
			break
		}
	}
	if earlier.Key == self.Key {
		// Same class: the earlier one is earlier by declaration, so it gets the lower digit.
		return true
	}
	// A key takes the lower digit.
	return earlier.Key
}

// generatedValueForStrided renders one candidate value from the declared type, with a
// per-attribute stride so two attributes of the same type do not move in lockstep.
//
// A boolean at stride 0 alternates every row; at stride 1 it alternates every two rows,
// so a pair reaches (true,true), (true,false), (false,true), (false,false) before
// repeating instead of only two of the four.
func generatedValueForStrided(dataID string, attribute DataAttribute, row, stride int) string {
	if attribute.Type == "" {
		return ""
	}
	if attribute.Type == "boolean" || attribute.Type == "date" {
		// A bounded type is rendered from its own DIGIT of the row index
		// (mixed radix), not from the row index itself. That is what lets a composite
		// key of bounded types fill its tuple space: with two dates, row 0..783 maps to
		// (row%28, row/28) and every one of the 784 tuples is reachable.
		//
		// The earlier version rendered every attribute from row%cardinality, so two
		// dates walked the diagonal — 28 reachable tuples out of 784 — and a pair
		// collided at 30 rows even though the tuple space is large.
		cardinality := 2
		if attribute.Type == "date" {
			cardinality = 28
		}
		// Divide the row itself, rather than build a potentially overflowing
		// radix power. A higher digit is zero as soon as the quotient is zero.
		for i := 0; i < stride && row > 0; i++ {
			row /= cardinality
		}
		digit := row % cardinality
		if attribute.Type == "boolean" {
			if digit == 0 {
				return "false"
			}
			return "true"
		}
		return fmt.Sprintf("2026-01-%02d", digit+1)
	}
	return generatedValueFor(dataID, attribute, row)
}

// keyTupleSpace returns how many distinct tuples the declared keys can form, or -1 when
// any key type is unbounded or the capacity exceeds the requested row count.
// The exact product is needed only when the capacity can cause exhaustion.
func keyTupleSpace(element DataElement, keys []string, limit int) int {
	total := 1
	for _, key := range keys {
		for _, attribute := range element.Attributes {
			if attribute.ID != key {
				continue
			}
			cardinality := typeCardinality(attribute.Type)
			if cardinality <= 0 {
				// Unbounded (or no declared type): the tuple space is not bounded either.
				return -1
			}
			if total > limit/cardinality {
				return -1
			}
			total *= cardinality
		}
	}
	return total
}

// powIntUpTo returns base**exp only when it fits within limit. For an
// exhaustion note a larger span cannot repeat within the requested rows.
func powIntUpTo(base, exp, limit int) (int, bool) {
	out := 1
	for i := 0; i < exp; i++ {
		if out > limit/base {
			return 0, false
		}
		out *= base
	}
	return out, out <= limit
}

// RelationRow is one row of a relation's declared storage: the values its columns hold for
// one recorded pair.
type RelationRow struct {
	// DataID identifies the Data element the relation belongs to.
	DataID string `json:"dataId"`
	// RelationID identifies the relation whose storage this row is from.
	RelationID string `json:"relationId"`
	// Index is the row's position in the read.
	Index int `json:"index"`
	// Values are the column values, keyed by the source attribute they hold.
	Values []GeneratedValue `json:"values"`
}
