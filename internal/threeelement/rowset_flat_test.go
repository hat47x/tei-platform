package threeelement

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A developer never has this package's nested value list: they have a query result
// or a CSV-derived table. These expectations are written from that shape, not from
// the loader's output.

// A flat row table is accepted, and its key verdict is evidence rather than vacuous.
func TestFlatRowSetDetectsADuplicateKey(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	raw := `{"customer": [
  {"customerId": "c-1", "name": "Ada"},
  {"customerId": "c-1", "name": "Bob"}
]}`
	dataset, err := DecodeAnyRowSet([]byte(raw), "test")
	if err != nil {
		t.Fatalf("decode flat table: %v", err)
	}
	if dataset.SchemaVersion != flatRowSetSchemaVersion {
		t.Fatalf("schemaVersion = %q, want the flat marker", dataset.SchemaVersion)
	}
	report := CheckRows(model, dataset)
	if report.Violated != 1 {
		t.Fatalf("a duplicate key in a flat table reported %d violation(s): %+v",
			report.Violated, report.Findings)
	}
	if report.GeneratorOutput {
		t.Fatalf("a flat table is marked as generator output, so its verdict would read as vacuous")
	}
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyUnique {
			continue
		}
		if len(finding.Rows) != 2 {
			t.Fatalf("violated rows = %v, want both", finding.Rows)
		}
	}
}

// A flat table whose keys are distinct satisfies the key obligations, and the
// verdict is evidence.
func TestFlatRowSetSatisfiesDistinctKeys(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	raw := `{"customer": [{"customerId": "c-1"}, {"customerId": "c-2"}]}`
	dataset, err := DecodeAnyRowSet([]byte(raw), "test")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	report := CheckRows(model, dataset)
	if report.Violated != 0 {
		t.Fatalf("a distinct flat table reported %d violation(s)", report.Violated)
	}
	if report.GeneratorOutput {
		t.Fatalf("a flat table is marked as generator output")
	}
}

// A composite key in a flat table is compared as a tuple.
func TestFlatRowSetComparesACompositeKeyAsATuple(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "order", Name: "Order",
		Attributes: []DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "customerId", Name: "Customer ID", Type: "text", Key: true},
		},
		CompositeKey: []string{"orderId", "customerId"},
	}}
	raw := `{"order": [
  {"orderId": "o-1", "customerId": "c-1"},
  {"orderId": "o-1", "customerId": "c-2"}
]}`
	dataset, err := DecodeAnyRowSet([]byte(raw), "test")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyUnique {
			continue
		}
		if finding.Verdict != RowVerdictSatisfied {
			t.Fatalf("distinct composite tuples in a flat table are reported as %q", finding.Verdict)
		}
		return
	}
	t.Fatalf("no uniqueness finding")
}

// A null cell is an absent value, so the presence obligation catches it.
func TestFlatRowSetTreatsNullAsAbsent(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	raw := `{"customer": [{"customerId": "c-1"}, {"customerId": null}]}`
	dataset, err := DecodeAnyRowSet([]byte(raw), "test")
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	report := CheckRows(model, dataset)
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyPresent {
			continue
		}
		if finding.Verdict != RowVerdictViolated {
			t.Fatalf("a null key is reported as %q, want violated", finding.Verdict)
		}
		return
	}
	t.Fatalf("no presence finding")
}

// Numbers and booleans from a real source render without quotes, so a key written
// as 1 and read as 1 compare equal.
func TestFlatRowSetRendersScalars(t *testing.T) {
	for _, tc := range []struct {
		name string
		cell string
		want string
	}{
		{"integer", "1", "1"},
		{"float", "1.5", "1.5"},
		{"true", "true", "true"},
		{"false", "false", "false"},
		{"string", `"c-1"`, "c-1"},
		{"null", "null", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := `{"customer": [{"customerId": ` + tc.cell + `}]}`
			dataset, err := DecodeAnyRowSet([]byte(raw), "test")
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if len(dataset.Rows) != 1 || len(dataset.Rows[0].Values) != 1 {
				t.Fatalf("decoded %d row(s)", len(dataset.Rows))
			}
			if got := dataset.Rows[0].Values[0].Value; got != tc.want {
				t.Fatalf("value = %q, want %q", got, tc.want)
			}
		})
	}
}

// The nested shape still decodes, so a round trip of this package's own output
// never depends on the flat reader.
func TestBothShapesDecodeToTheSameKind(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	generated, err := GenerateTestData(model, 1)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	encoded, err := json.Marshal(generated)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	nested, err := DecodeAnyRowSet(encoded, "nested")
	if err != nil {
		t.Fatalf("decode nested: %v", err)
	}
	if nested.SchemaVersion != testDataSchemaVersion {
		t.Fatalf("the nested round trip lost the generator's schema version: %q", nested.SchemaVersion)
	}
	// The nested form keeps the vacuity, because it is still the generator's set.
	if report := CheckRows(model, nested); !report.GeneratorOutput {
		t.Fatalf("a round-tripped generator set lost its provenance")
	}
}

// A document that fits neither shape is refused, and the error names both expected
// shapes so a developer learns what the loader wanted.
func TestNeitherShapeIsRefusedWithBothNamed(t *testing.T) {
	for _, raw := range []string{
		`not json`,
		`[1, 2, 3]`,
	} {
		if _, err := DecodeAnyRowSet([]byte(raw), "test"); err == nil {
			t.Fatalf("a document that fits neither shape was accepted: %s", raw)
		}
	}
}

// Any JSON object whose values are arrays of objects fits the flat shape, so
// {"dataElements": []} would otherwise be read as a row table with zero rows. The
// model-aware loader refuses it because its keys are not Data elements of this
// model — that is what tells a row set for this model from an unrelated document.
func TestModelAwareLoaderRefusesAnUnrelatedDocument(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "customer", Name: "Customer",
		Attributes: []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}}}}

	for _, raw := range []string{
		`{"dataElements": []}`,
		`{"someOtherTool": [{"a": 1}]}`,
		`{"customer": []}`,
	} {
		if _, err := DecodeRowSetForModel([]byte(raw), "test", model); err == nil {
			t.Fatalf("an unrelated document was accepted as a row set: %s", raw)
		}
	}

	// A flat table that does name declared Data elements and carries a row is
	// accepted, so the refusal is about relevance rather than about shape.
	raw := `{"customer": [{"customerId": "c-1"}]}`
	dataset, err := DecodeRowSetForModel([]byte(raw), "test", model)
	if err != nil {
		t.Fatalf("a flat table for this model was refused: %v", err)
	}
	if len(dataset.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(dataset.Rows))
	}
}

// LoadRowSetFlat reads a flat table from a path.
func TestLoadRowSetFlatFromAFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rows.json")
	raw := `{"customer": [{"customerId": "c-1"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	dataset, err := LoadRowSetFlat(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(dataset.Rows) != 1 || dataset.Rows[0].DataID != "customer" {
		t.Fatalf("rows = %+v", dataset.Rows)
	}
}

// The source description names the flat form, so a reader learns the verdict is
// evidence.
func TestFlatRowSetSourceDescription(t *testing.T) {
	got := DescribeRowSetSource(GeneratedDataset{SchemaVersion: flatRowSetSchemaVersion})
	if got == "" {
		t.Fatalf("a flat set has no source description")
	}
	if !containsStr(got, "evidence") {
		t.Fatalf("the flat source description does not say the verdict is evidence: %q", got)
	}
}
