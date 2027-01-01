package threeelement

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// The generator fills an attribute from its declared type and nothing else. These
// expectations are written from what a model can support — a type and a key —
// not from the function's output.

// A row carries one value per declared attribute, and the value comes from the
// declared type.
func TestGeneratedRowFillsEveryDeclaredAttributeFromItsType(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number"},
			{ID: "shipped", Name: "Shipped", Type: "date"},
		},
	}}

	dataset, err := GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(dataset.Rows))
	}
	for _, row := range dataset.Rows {
		if len(row.Values) != 3 {
			t.Fatalf("row %d has %d values, want one per declared attribute", row.Index, len(row.Values))
		}
		for _, value := range row.Values {
			if value.Type == "" {
				t.Fatalf("value %q has no declared type", value.Attribute)
			}
			if value.Value == "" {
				t.Fatalf("value for %q is empty although the type is declared", value.Attribute)
			}
			// The type is echoed, so a caller can see which declaration the value
			// came from rather than guessing.
			switch value.Attribute {
			case "orderId":
				if value.Type != "text" {
					t.Errorf("orderId type = %q", value.Type)
				}
			case "amount":
				if value.Type != "number" {
					t.Errorf("amount type = %q", value.Type)
				}
			case "shipped":
				if value.Type != "date" {
					t.Errorf("shipped type = %q", value.Type)
				}
			}
		}
	}
}

// Key values differ from row to row, so the declared uniqueness obligation is not
// violated by construction. A generator that repeated a key would produce a set
// that fails the very check it exists to exercise.
func TestGeneratedKeyValuesDifferBetweenRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}

	dataset, err := GenerateTestData(model, 4)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	seen := map[string]bool{}
	for _, row := range dataset.Rows {
		for _, value := range row.Values {
			if value.Attribute != "customerId" {
				continue
			}
			if !value.Distinct {
				t.Fatalf("a key value is not marked distinct: %+v", value)
			}
			if seen[value.Value] {
				t.Fatalf("two rows share the key value %q", value.Value)
			}
			seen[value.Value] = true
		}
	}
}

// A Data element with no declared attribute produces no row, and the reason is
// stated. Inventing a column would be adding a declaration the model does not
// make.
func TestGeneratorSkipsADataElementWithNoAttribute(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "memo", Name: "Memo"},
	}

	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Rows) != 0 {
		t.Fatalf("an element with no attribute produced %d rows", len(dataset.Rows))
	}
	if len(dataset.Skipped) != 1 || dataset.Skipped[0].DataID != "memo" {
		t.Fatalf("skipped = %+v, want memo with a reason", dataset.Skipped)
	}
	if dataset.Skipped[0].Reason == "" {
		t.Fatalf("the skip carries no reason")
	}
}

// The generation is deterministic: the same model and row count produce the same
// document, so a developer can commit a set and compare it later.
func TestGeneratorIsDeterministic(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "b", Name: "B", Attributes: []DataAttribute{{ID: "x", Name: "X", Type: "number"}}},
		{ID: "a", Name: "A", Attributes: []DataAttribute{{ID: "y", Name: "Y", Type: "text"}}},
	}

	first, err := GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	second, err := GenerateTestData(model, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !reflect.DeepEqual(first.Rows, second.Rows) {
		t.Fatalf("two runs disagree:\n%+v\n%+v", first.Rows, second.Rows)
	}
	// The Data element order in the output is the sorted order, not the declared
	// order, so a model is treated as a set of declarations.
	if len(first.Rows) > 0 && first.Rows[0].DataID != "a" {
		t.Fatalf("the first row is for %q, want the sorted-first element", first.Rows[0].DataID)
	}
}

// An attribute the model declares with no type gets no value, and is not marked
// distinct: the model states no type, so any value would be a claim it does not
// make.
func TestGeneratorLeavesAnUndeclaredTypeEmpty(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "note", Name: "Note"}},
	}}

	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, row := range dataset.Rows {
		for _, value := range row.Values {
			if value.Type != "" {
				t.Fatalf("an attribute with no declared type reports type %q", value.Type)
			}
			if value.Value != "" {
				t.Fatalf("an attribute with no declared type got value %q", value.Value)
			}
			if value.Distinct {
				t.Fatalf("an attribute with no declared type is marked distinct")
			}
		}
	}
}

// The answer states what it could not draw from the model, so a consumer that
// reads only the rows still learns the limits.
func TestGeneratorStatesWhatItCannotDerive(t *testing.T) {
	dataset, err := GenerateTestData(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	published := map[string]bool{}
	for _, value := range TestDataNotCoveredValues() {
		published[value] = true
	}
	for _, value := range dataset.NotCovered {
		if !published[value] {
			t.Errorf("notCovered names an unregistered value %q", value)
		}
		// Every published limit must appear: a report that dropped one would let a
		// consumer assume it was judged.
	}
	missing := map[string]bool{}
	for value := range published {
		missing[value] = true
	}
	for _, value := range dataset.NotCovered {
		delete(missing, value)
	}
	for value := range missing {
		t.Errorf("notCovered does not name %q", value)
	}
	// The candidate status is stated as data, not left to prose.
	joined := strings.Join(dataset.AuthorityLimits, " ")
	for _, want := range []string{
		TestDataAuthorityCandidateNotAccepted,
		TestDataAuthorityNotAFixture,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("authorityLimits does not state %q", want)
		}
	}
	if len(dataset.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
}

// The rows are an array on the wire even when empty, so a caller can tell "no
// rows" from "not read".
func TestGeneratorEmptyRowsIsAnEmptyArray(t *testing.T) {
	dataset, err := GenerateTestData(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Rows) != 0 {
		t.Fatalf("an empty model produced %d rows", len(dataset.Rows))
	}
	encoded, err := json.Marshal(dataset)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	list, ok := decoded["rows"].([]any)
	if !ok || len(list) != 0 {
		t.Fatalf("rows is %v, want an empty array", decoded["rows"])
	}
}

// A row count of zero or less is refused: the caller decides how many rows, and a
// silent zero would look like a model with no Data element.
func TestGeneratorRefusesANonPositiveRowCount(t *testing.T) {
	for _, count := range []int{0, -1} {
		if _, err := GenerateTestData(NewThreeElementModel("probe", "Probe"), count); err == nil {
			t.Fatalf("row count %d was accepted", count)
		}
	}
}

// The generator does not modify the model it reads.
func TestGeneratorLeavesTheModelUnchanged(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "order", Name: "Order",
		Attributes: []DataAttribute{{ID: "amount", Name: "Amount", Type: "number"}}}}
	before := ModelFingerprint(model)
	if _, err := GenerateTestData(model, 2); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if after := ModelFingerprint(model); after != before {
		t.Fatalf("the model changed: %s -> %s", before, after)
	}
}

// The summary is derived from the rows, so the two cannot disagree.
func TestGeneratorSummaryIsDerivedFromTheRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "a", Name: "A", Attributes: []DataAttribute{
			{ID: "x", Name: "X", Type: "text", Key: true},
			{ID: "y", Name: "Y", Type: "number"},
		}},
		{ID: "b", Name: "B"},
	}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if dataset.Summary.Rows != len(dataset.Rows) {
		t.Fatalf("summary rows %d, list %d", dataset.Summary.Rows, len(dataset.Rows))
	}
	values := 0
	for _, row := range dataset.Rows {
		values += len(row.Values)
	}
	if dataset.Summary.Values != values {
		t.Fatalf("summary values %d, counted %d", dataset.Summary.Values, values)
	}
	if dataset.Summary.Skipped != len(dataset.Skipped) {
		t.Fatalf("summary skipped %d, list %d", dataset.Summary.Skipped, len(dataset.Skipped))
	}
}

// The projection's own document version is what a stored set names, so it is
// pinned here by its literal; the CLI envelope carries a different version.
func TestTestDataDocumentVersionIsPinned(t *testing.T) {
	dataset, err := GenerateTestData(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if dataset.SchemaVersion != "tei.three-element.test-data/v0" {
		t.Fatalf("schemaVersion = %q, want tei.three-element.test-data/v0", dataset.SchemaVersion)
	}
}

// Every limit and every authority the generator states is named here, so a
// consumer that reads only the list learns the same facts the report claims.
func TestTestDataNamesEveryLimitAndAuthority(t *testing.T) {
	for _, want := range []string{
		TestDataNotCoveredValueRange,
		TestDataNotCoveredEnumeration,
		TestDataNotCoveredFormat,
		TestDataNotCoveredCrossField,
		TestDataNotCoveredRuntime,
	} {
		if want == "" {
			t.Fatalf("an empty limit is declared")
		}
	}
	// The two facts a consumer must not have to infer from prose.
	if TestDataAuthorityUniquenessByConstruction == "" {
		t.Fatalf("the uniqueness authority is empty")
	}
	if TestDataAuthorityUniquenessByConstruction !=
		"key-values-are-distinct-by-construction-which-is-a-property-of-this-generator" {
		t.Fatalf("unexpected uniqueness authority %q", TestDataAuthorityUniquenessByConstruction)
	}
	if TestDataNotCoveredCrossField != "cross-attribute-rules" {
		t.Fatalf("unexpected cross-field limit %q", TestDataNotCoveredCrossField)
	}

	dataset, err := GenerateTestData(NewThreeElementModel("probe", "Probe"), 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	joined := ""
	for _, limit := range dataset.AuthorityLimits {
		joined += limit + " "
	}
	if !contains(joined, TestDataAuthorityUniquenessByConstruction) {
		t.Fatalf("authorityLimits does not state the uniqueness authority: %v", dataset.AuthorityLimits)
	}
}

// A type with a small cardinality cannot keep a key distinct, and the generator
// must say so rather than claim distinctness it cannot deliver. This is not
// hypothetical: TEI's own self-model declared a report's composite key as a
// boolean, and three generated rows necessarily repeated. The dogfooding test
// found it, and this pins the reason.
func TestGeneratorKnowsABooleansCardinality(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "report", Name: "Report",
		Attributes:   []DataAttribute{{ID: "ok", Name: "Ok", Type: "boolean", Key: true}},
		CompositeKey: []string{"ok"},
	}}

	for _, rowCount := range []int{2, 3} {
		dataset, err := GenerateTestData(model, rowCount)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		// Two rows can be told apart by a boolean; three cannot.
		if rowCount == 2 {
			for _, row := range dataset.Rows {
				for _, value := range row.Values {
					if !value.Distinct {
						t.Fatalf("row %d is not distinct although two booleans suffice", row.Index)
					}
				}
			}
			if len(dataset.Summary.ExhaustedKeyTypes) != 0 {
				t.Fatalf("a two-row boolean key is reported as exhausted")
			}
			continue
		}
		// From the third row the type is exhausted, and the answer says why.
		if len(dataset.Summary.ExhaustedKeyTypes) != 1 {
			t.Fatalf("a three-row boolean key is not reported as exhausted: %v",
				dataset.Summary.ExhaustedKeyTypes)
		}
		if !contains(dataset.Summary.ExhaustedKeyTypes[0], "boolean") {
			t.Fatalf("the exhausted reason does not name the type: %q",
				dataset.Summary.ExhaustedKeyTypes[0])
		}
		// The third row's value necessarily repeats, and Distinct says so.
		sawRepeat := false
		for _, row := range dataset.Rows {
			if row.Index < 2 {
				continue
			}
			for _, value := range row.Values {
				if value.Saturated && !value.Distinct {
					sawRepeat = true
				}
			}
		}
		if !sawRepeat {
			t.Fatalf("the third row does not report a saturated, non-distinct value")
		}
	}
}

// A type with an unbounded cardinality reports no exhaustion, so the note is not
// emitted for every model.
func TestGeneratorDoesNotReportExhaustionForAnUnboundedType(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset, err := GenerateTestData(model, 10)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Summary.ExhaustedKeyTypes) != 0 {
		t.Fatalf("a text key is reported as exhausted: %v", dataset.Summary.ExhaustedKeyTypes)
	}
}

// A date renders 28 distinct days; asking for 29 rows forces a repeat and the
// answer says so. The boundary is pinned because an off-by-one here would either
// hide a repeat or invent one.
func TestGeneratorKnowsADatesCardinality(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "day", Name: "Day",
		Attributes:   []DataAttribute{{ID: "date", Name: "Date", Type: "date", Key: true}},
		CompositeKey: []string{"date"},
	}}
	atLimit, err := GenerateTestData(model, 28)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(atLimit.Summary.ExhaustedKeyTypes) != 0 {
		t.Fatalf("28 rows are reported as exhausted for a date")
	}
	beyond, err := GenerateTestData(model, 29)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(beyond.Summary.ExhaustedKeyTypes) != 1 {
		t.Fatalf("29 rows are not reported as exhausted for a date: %v",
			beyond.Summary.ExhaustedKeyTypes)
	}
}

// The generator emits the flat table, and copying it back through the loader gives
// the same rows. Without this a developer who generates a starting point has to
// transform it by hand before -rows-file accepts it, which defeats the point of
// emitting it.
func TestGeneratedFlatTableRoundTripsThroughTheLoader(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes: []DataAttribute{
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
			{ID: "name", Name: "Name", Type: "text"},
		},
		CompositeKey: []string{"customerId"},
	}}

	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if dataset.Flat == nil {
		t.Fatalf("the generator emitted no flat table")
	}
	if len(dataset.Flat["customer"]) != 2 {
		t.Fatalf("the flat table has %d customer row(s), want 2", len(dataset.Flat["customer"]))
	}

	// Encode just the flat table, read it back, and check it judges the same.
	encoded, err := json.Marshal(dataset.Flat)
	if err != nil {
		t.Fatalf("marshal flat: %v", err)
	}
	decoded, err := DecodeRowSetForModel(encoded, "roundtrip", model)
	if err != nil {
		t.Fatalf("decode flat round trip: %v", err)
	}
	if len(decoded.Rows) != len(dataset.Rows) {
		t.Fatalf("round trip has %d row(s), rows have %d", len(decoded.Rows), len(dataset.Rows))
	}
	// The flat table carries no generator schema version, so its verdict is evidence.
	report := CheckRows(model, decoded)
	if report.GeneratorOutput {
		t.Fatalf("a document built from the flat table is marked as generator output")
	}
	if report.Violated != 0 {
		t.Fatalf("the generated rows violate their own key: %+v", report.Findings)
	}
}

// The flat table is derived from the rows, so the two cannot disagree.
func TestFlatTableOfAgreesWithTheRows(t *testing.T) {
	rows := []GeneratedRow{
		{DataID: "a", Index: 0, Values: []GeneratedValue{
			{Attribute: "x", Value: "1"}, {Attribute: "y", Value: "2"}}},
		{DataID: "b", Index: 0, Values: []GeneratedValue{{Attribute: "z", Value: "3"}}},
	}
	table := FlatTableOf(rows)
	if len(table["a"]) != 1 {
		t.Fatalf("a has %d row(s), want 1", len(table["a"]))
	}
	if table["a"][0]["x"] != "1" || table["a"][0]["y"] != "2" {
		t.Fatalf("a row = %+v", table["a"][0])
	}
	if table["b"][0]["z"] != "3" {
		t.Fatalf("b row = %+v", table["b"][0])
	}
	// No rows means no table, not an empty object: an empty object would decode as
	// a flat table with zero rows and settle nothing.
	if FlatTableOf(nil) != nil {
		t.Fatalf("no rows produced a non-nil table")
	}
}

// Every value of the generated rows appears in the flat table, so a developer
// editing the table is editing the same data.
func TestGeneratedFlatTableCarriesEveryValue(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{
		{ID: "a", Name: "A", Attributes: []DataAttribute{
			{ID: "x", Name: "X", Type: "text"},
			{ID: "y", Name: "Y", Type: "number"},
		}},
		{ID: "b", Name: "B", Attributes: []DataAttribute{
			{ID: "z", Name: "Z", Type: "bolean-and-invalid"},
		}},
	}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// Every row's every value must be present in the flat table at the same index
	// and attribute.
	byElement := map[string][]GeneratedRow{}
	for _, row := range dataset.Rows {
		byElement[row.DataID] = append(byElement[row.DataID], row)
	}
	for dataID, rows := range byElement {
		flatRows := dataset.Flat[dataID]
		if len(flatRows) != len(rows) {
			t.Fatalf("%s: flat has %d row(s), rows have %d", dataID, len(flatRows), len(rows))
		}
		for i, row := range rows {
			for _, value := range row.Values {
				if flatRows[i][value.Attribute] != value.Value {
					t.Fatalf("%s row %d attribute %s: flat %q, row %q",
						dataID, i, value.Attribute, flatRows[i][value.Attribute], value.Value)
				}
			}
		}
	}
}

// A saturated key ATTRIBUTE does not by itself make a composite key collide. A
// composite key of (text, boolean) still has unbounded distinct tuples, because the
// text part differs every row. The note must say which part saturates and whether that
// makes the key repeat, because claiming "uniqueness is impossible" for a composite key
// is false and would make a reader distrust a correct verdict.
func TestGeneratorExhaustionNoteDistinguishesSingleFromCompositeKey(t *testing.T) {
	// Composite key: one attribute saturates, the tuple stays unique.
	composite := NewThreeElementModel("probe", "Probe")
	composite.DataElements = []DataElement{{
		ID: "row", Name: "Row", CompositeKey: []string{"a", "b"},
		Attributes: []DataAttribute{
			{ID: "a", Name: "A", Type: "text", Key: true},
			{ID: "b", Name: "B", Type: "boolean", Key: true},
		},
	}}
	dataset, err := GenerateTestData(composite, 4)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// At four rows only the first boolean's digit has repeated: its cycle is 2 rows. The
	// second boolean's digit cycles every 4 rows, completing exactly at row 4. The KEY is
	// still unique, which the note must not deny.
	if len(dataset.Summary.ExhaustedKeyTypes) != 1 {
		t.Fatalf("exhausted notes = %v, want one (only the 2-row digit has repeated)",
			dataset.Summary.ExhaustedKeyTypes)
	}
	for _, note := range dataset.Summary.ExhaustedKeyTypes {
		if containsStr(note, "the key repeats too") {
			t.Fatalf("the composite-key note claims the key repeats, but the tuple is unique: %q", note)
		}
	}
	// And the tuple really is unique, so the note matches the data.
	seen := map[string]bool{}
	for _, row := range dataset.Rows {
		tuple := ""
		for _, value := range row.Values {
			tuple += value.Attribute + "=" + value.Value + "\x00"
		}
		if seen[tuple] {
			t.Fatalf("the composite tuple repeats although the generator said it may not: %q", tuple)
		}
		seen[tuple] = true
	}

	// Single-attribute key: saturation does make the key repeat, and the note says so.
	single := NewThreeElementModel("probe", "Probe")
	single.DataElements = []DataElement{{
		ID: "flag", Name: "Flag", CompositeKey: []string{"ok"},
		Attributes: []DataAttribute{{ID: "ok", Name: "Ok", Type: "boolean", Key: true}},
	}}
	dataset, err = GenerateTestData(single, 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Summary.ExhaustedKeyTypes) != 1 {
		t.Fatalf("exhausted notes = %v, want one", dataset.Summary.ExhaustedKeyTypes)
	}
	note := dataset.Summary.ExhaustedKeyTypes[0]
	if !containsStr(note, "the key repeats too") {
		t.Fatalf("the single-key note does not say the key repeats: %q", note)
	}
	// And the row check agrees with it.
	report := CheckRows(single, dataset)
	if report.Violated == 0 {
		t.Fatalf("the single boolean key did not collide, so the note contradicts the data")
	}
}

// A key whose type has enough cardinality is not reported as exhausted at all.
func TestGeneratorDoesNotReportExhaustionWhenRowsFit(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "flag", Name: "Flag", CompositeKey: []string{"ok"},
		Attributes: []DataAttribute{{ID: "ok", Name: "Ok", Type: "boolean", Key: true}},
	}}
	// Two rows, two boolean values: the type is exactly sufficient.
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Summary.ExhaustedKeyTypes) != 0 {
		t.Fatalf("two rows over a boolean key are reported as exhausted: %v",
			dataset.Summary.ExhaustedKeyTypes)
	}
	report := CheckRows(model, dataset)
	if report.Violated != 0 {
		t.Fatalf("two distinct booleans collided: %+v", report.Findings)
	}
}

// Two key attributes of the same small type must not move in lockstep. Before this was
// fixed, every boolean rendered row%2, so a key of two booleans only ever produced
// (true,true) and (false,false) — two of the four tuples its types allow. A generator
// that cannot reach a key's own declared tuple space produces a set that violates the
// uniqueness obligation it exists to exercise, which is the opposite of useful.
func TestGeneratorReachesTheTupleSpaceOfASameTypedCompositeKey(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "pair", Name: "Pair", CompositeKey: []string{"x", "y"},
		Attributes: []DataAttribute{
			{ID: "x", Name: "X", Type: "boolean", Key: true},
			{ID: "y", Name: "Y", Type: "boolean", Key: true},
		},
	}}

	// Four rows is exactly the number of distinct (boolean, boolean) tuples.
	dataset, err := GenerateTestData(model, 4)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	tuples := map[string]bool{}
	for _, row := range dataset.Rows {
		tuple := ""
		for _, value := range row.Values {
			tuple += value.Attribute + "=" + value.Value + "\x00"
		}
		tuples[tuple] = true
	}
	if len(tuples) != 4 {
		t.Fatalf("%d distinct tuple(s) over four rows, want 4: the two booleans are still "+
			"moving in lockstep, so the key space cannot be reached", len(tuples))
	}

	// And the row check agrees: four rows over a four-tuple key is unique.
	report := CheckRows(model, dataset)
	if report.Violated != 0 {
		t.Fatalf("four rows over a four-tuple key violated uniqueness: %+v", report.Findings)
	}

	// Five rows must collide, because there are only four tuples. This shows the check
	// is not simply passing because it stopped looking.
	five, err := GenerateTestData(model, 5)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if report := CheckRows(model, five); report.Violated == 0 {
		t.Fatalf("five rows over a four-tuple key did not collide")
	}
}

// A single boolean key keeps its original alternation, so the stride fix does not
// change the values a lone boolean produces.
func TestGeneratorSingleBooleanKeepsAlternation(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "flag", Name: "Flag", CompositeKey: []string{"ok"},
		Attributes: []DataAttribute{{ID: "ok", Name: "Ok", Type: "boolean", Key: true}},
	}}
	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Rows) != 2 {
		t.Fatalf("%d row(s), want 2", len(dataset.Rows))
	}
	first := dataset.Rows[0].Values[0].Value
	second := dataset.Rows[1].Values[0].Value
	if first == second {
		t.Fatalf("two rows of a single boolean key carry the same value %q", first)
	}
}

// A composite key of bounded types must be able to reach its whole tuple space. The
// generator renders each bounded attribute from its own digit of the row index
// (mixed radix), so two dates reach all 784 of their tuples instead of walking the
// diagonal — which reached 28 and collided at 30 rows while the types allowed 784.
func TestGeneratorFillsTheTupleSpaceOfTwoBoundedKeys(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "pair", Name: "Pair", CompositeKey: []string{"a", "b"},
		Attributes: []DataAttribute{
			{ID: "a", Name: "A", Type: "date", Key: true},
			{ID: "b", Name: "B", Type: "date", Key: true},
		},
	}}

	// Thirty rows is far below the 784-tuple space, so it must be unique.
	thirty, err := GenerateTestData(model, 30)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if report := CheckRows(model, thirty); report.Violated != 0 {
		t.Fatalf("thirty rows over a 784-tuple key collided: %+v", report.Findings)
	}

	// The full space: every tuple distinct, so no collision.
	all, err := GenerateTestData(model, 784)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	seen := map[string]bool{}
	for _, row := range all.Rows {
		tuple := ""
		for _, value := range row.Values {
			tuple += value.Attribute + "=" + value.Value + "\x00"
		}
		if seen[tuple] {
			t.Fatalf("a tuple repeats inside the declared tuple space: %q", tuple)
		}
		seen[tuple] = true
	}
	if len(seen) != 784 {
		t.Fatalf("%d distinct tuple(s), want 784: the tuple space is not reachable", len(seen))
	}

	// One row past the space must collide, because there is no tuple left.
	over, err := GenerateTestData(model, 785)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if report := CheckRows(model, over); report.Violated == 0 {
		t.Fatalf("785 rows over a 784-tuple key did not collide")
	}
}

// A single date key keeps its 28 distinct days, so the mixed-radix rendering does not
// reduce what one attribute can produce.
func TestGeneratorSingleDateKeepsTwentyEightDays(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "day", Name: "Day", CompositeKey: []string{"d"},
		Attributes: []DataAttribute{{ID: "d", Name: "D", Type: "date", Key: true}},
	}}
	dataset, err := GenerateTestData(model, 28)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	values := map[string]bool{}
	for _, row := range dataset.Rows {
		values[row.Values[0].Value] = true
	}
	if len(values) != 28 {
		t.Fatalf("%d distinct date(s), want 28", len(values))
	}
}

// An attribute repeats only once the rows exceed the span of its own mixed-radix
// digit, not once they exceed the type's cardinality. The least significant digit
// changes every `cardinality` rows; the next one every `cardinality^2`. Comparing the
// row count to the cardinality alone announced a repeat that had not happened — at 30
// rows over two dates, the second date's digit changes only at row 28, so it had not
// repeated at all.
func TestGeneratorExhaustionNoteUsesTheDigitsSpan(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "pair", Name: "Pair", CompositeKey: []string{"a", "b"},
		Attributes: []DataAttribute{
			{ID: "a", Name: "A", Type: "date", Key: true},
			{ID: "b", Name: "B", Type: "date", Key: true},
		},
	}}

	// Thirty rows: the first date's digit repeats (span 28), the second does not
	// (span 784). Exactly one note must be reported, and it must be about `a`.
	dataset, err := GenerateTestData(model, 30)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(dataset.Summary.ExhaustedKeyTypes) != 1 {
		t.Fatalf("exhausted notes = %v, want exactly one (about the least significant digit)",
			dataset.Summary.ExhaustedKeyTypes)
	}
	note := dataset.Summary.ExhaustedKeyTypes[0]
	if !containsStr(note, "pair.a") {
		t.Fatalf("the note is not about the first date: %q", note)
	}
	if containsStr(note, "pair.b") {
		t.Fatalf("the note claims the second date repeated, but its digit had not changed yet: %q", note)
	}
	// The data agrees: `b` really has not repeated its round of values yet.
	bValues := map[string]bool{}
	for _, row := range dataset.Rows {
		for _, value := range row.Values {
			if value.Attribute == "b" {
				bValues[value.Value] = true
			}
		}
	}
	if len(bValues) >= 28 {
		t.Fatalf("`b` already produced %d distinct values, so the digit-span reasoning is wrong",
			len(bValues))
	}

	// Past 784 rows both digits have repeated, so both are reported.
	over, err := GenerateTestData(model, 785)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(over.Summary.ExhaustedKeyTypes) != 2 {
		t.Fatalf("at 785 rows the notes are %v, want two", over.Summary.ExhaustedKeyTypes)
	}
}

// A boolean pair reports both notes only past the second digit's span, which is 4.
func TestGeneratorExhaustionNoteForABooleanPairStartsAtFiveRows(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "pair", Name: "Pair", CompositeKey: []string{"x", "y"},
		Attributes: []DataAttribute{
			{ID: "x", Name: "X", Type: "boolean", Key: true},
			{ID: "y", Name: "Y", Type: "boolean", Key: true},
		},
	}}

	// Four rows fills the tuple space exactly. The first boolean's digit cycles every
	// 2 rows, so it has repeated; the second boolean's digit cycles every 4 rows, so it
	// completes exactly at row 4 and has not repeated yet. One note is therefore the
	// correct answer, and the KEY is still unique.
	four, err := GenerateTestData(model, 4)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(four.Summary.ExhaustedKeyTypes) != 1 {
		t.Fatalf("four rows: notes = %v, want one (only the 2-row digit has repeated)",
			four.Summary.ExhaustedKeyTypes)
	}
	if report := CheckRows(model, four); report.Violated != 0 {
		t.Fatalf("four rows over a four-tuple key collided")
	}
	// Five rows exceeds it: both digits have repeated.
	five, err := GenerateTestData(model, 5)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(five.Summary.ExhaustedKeyTypes) != 2 {
		t.Fatalf("five rows: notes = %v, want two", five.Summary.ExhaustedKeyTypes)
	}
}

// A key must take a faster digit than a non-key of the same type. Declaration order
// alone let a non-key declared first occupy the low digit, so the key sat on a slow
// digit and did not vary at all between rows: two rows collided on `k=false` while the
// generator had a second value available for the key.
func TestGeneratorGivesAKeyTheFasterDigit(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row", CompositeKey: []string{"k"},
		Attributes: []DataAttribute{
			// Two non-keys declared BEFORE the key, so declaration order would put the
			// key on the slowest digit.
			{ID: "a", Name: "A", Type: "boolean"},
			{ID: "b", Name: "B", Type: "boolean"},
			{ID: "k", Name: "K", Type: "boolean", Key: true},
		},
	}}

	dataset, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// The key must vary between the two rows.
	keyValues := map[string]bool{}
	for _, row := range dataset.Rows {
		for _, value := range row.Values {
			if value.Attribute == "k" {
				keyValues[value.Value] = true
			}
		}
	}
	if len(keyValues) != 2 {
		t.Fatalf("the key took %d distinct value(s) over two rows; it is on a digit that "+
			"does not change between rows", len(keyValues))
	}
	// And the row check agrees there is no collision.
	if report := CheckRows(model, dataset); report.Violated != 0 {
		t.Fatalf("two rows collided on the key: %+v", report.Findings)
	}
}

// The digit order is deterministic: two runs of the same model produce the same rows,
// so a generated set can be committed and compared.
func TestGeneratorDigitOrderIsDeterministic(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "row", Name: "Row",
		Attributes: []DataAttribute{
			{ID: "a", Name: "A", Type: "boolean"},
			{ID: "b", Name: "B", Type: "boolean"},
			{ID: "k", Name: "K", Type: "boolean", Key: true},
		},
	}}
	first, err := GenerateTestData(model, 4)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	second, err := GenerateTestData(model, 4)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(first.Rows) != len(second.Rows) {
		t.Fatalf("two runs disagree in length")
	}
	for i := range first.Rows {
		for j := range first.Rows[i].Values {
			a := first.Rows[i].Values[j]
			b := second.Rows[i].Values[j]
			if a.Attribute != b.Attribute || a.Value != b.Value {
				t.Fatalf("row %d attribute %d differs between runs: %+v vs %+v", i, j, a, b)
			}
		}
	}
}

func TestGeneratorWideBoundedDigitsDoNotOverflow(t *testing.T) {
	for _, tc := range []struct {
		typ           string
		count         int
		first, second string
	}{
		{"boolean", 65, "false", "true"},
		{"date", 33, "2026-01-01", "2026-01-02"},
	} {
		for _, allKey := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s-key=%v", tc.typ, allKey), func(t *testing.T) {
				model := NewThreeElementModel("wide", "Wide")
				element := DataElement{ID: "d", Name: "D"}
				if !allKey {
					element.Attributes = append(element.Attributes, DataAttribute{ID: "id", Name: "ID", Type: "text", Key: true})
				}
				for i := 0; i < tc.count; i++ {
					id := fmt.Sprintf("a%d", i)
					element.Attributes = append(element.Attributes, DataAttribute{ID: id, Name: id, Type: tc.typ, Key: allKey})
				}
				model.DataElements = []DataElement{element}
				dataset, err := GenerateTestData(model, 3)
				if err != nil {
					t.Fatal(err)
				}
				if len(dataset.Rows) != 3 {
					t.Fatalf("rows=%d", len(dataset.Rows))
				}
				for row, values := range dataset.Rows {
					offset := 0
					if !allKey {
						offset = 1
					}
					if len(values.Values) != tc.count+offset {
						t.Fatalf("values=%d", len(values.Values))
					}
					want := tc.first
					if row == 1 {
						want = tc.second
					}
					if row < 2 && values.Values[offset].Value != want {
						t.Fatalf("row %d low digit=%q want %q", row, values.Values[offset].Value, want)
					}
					if got := values.Values[len(values.Values)-1].Value; got != tc.first {
						t.Fatalf("row %d high digit=%q want %q", row, got, tc.first)
					}
				}
				for _, note := range dataset.Summary.ExhaustedKeyTypes {
					if strings.Contains(note, "tuple space is") || strings.Contains(note, "every -") || strings.Contains(note, "every 0 ") {
						t.Fatalf("impossible capacity or span: %s", note)
					}
				}
			})
		}
	}
}

func TestGeneratorMixedKeyRadixUsesDeclaredComposite(t *testing.T) {
	for _, order := range [][]string{{"b", "d"}, {"d", "b"}} {
		for _, explicit := range []bool{false, true} {
			for _, count := range []int{28, 29, 56, 57} {
				t.Run(fmt.Sprintf("%v-explicit%t-%d", order, explicit, count), func(t *testing.T) {
					model := NewThreeElementModel("mixed", "Mixed")
					elem := DataElement{ID: "m", Name: "M"}
					// Non-key boolean deliberately leads; the declared key must
					// use its own digit, independent of this non-key attribute.
					elem.Attributes = append(elem.Attributes, DataAttribute{ID: "n", Name: "N", Type: "boolean"})
					for _, id := range order {
						typ := "date"
						if id == "b" {
							typ = "boolean"
						}
						elem.Attributes = append(elem.Attributes, DataAttribute{ID: id, Name: id, Type: typ, Key: !explicit})
					}
					if explicit {
						elem.CompositeKey = order
					}
					model.DataElements = []DataElement{elem}
					got, err := GenerateTestData(model, count)
					if err != nil {
						t.Fatal(err)
					}
					seen := map[[2]string]bool{}
					for _, row := range got.Flat["m"] {
						seen[[2]string{row["b"], row["d"]}] = true
					}
					want := count
					if want > 56 {
						want = 56
					}
					if len(seen) != want {
						t.Fatalf("tuples=%d want=%d", len(seen), want)
					}
					if r := CheckRows(model, got); (r.Violated > 0) != (count > 56) {
						t.Fatalf("row check=%+v", r)
					}
					exhausted := strings.Contains(strings.Join(got.Summary.ExhaustedKeyTypes, ";"), "tuple space is 56")
					if exhausted != (count > 56) {
						t.Fatalf("capacity claim=%v, count=%d", got.Summary.ExhaustedKeyTypes, count)
					}
				})
			}
		}
	}
}
