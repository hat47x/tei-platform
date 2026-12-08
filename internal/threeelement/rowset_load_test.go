package threeelement

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Checking a developer-supplied row set is the non-vacuous half of the row check.
// These expectations are written from what makes a verdict evidence — the rows
// were not produced by the generator — not from the loader's output.

// A hand-written set with a duplicate key is detected, and the verdict is not
// marked vacuous.
func TestRowSetLoaderChecksAHandWrittenDuplicate(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	raw := `{
  "schemaVersion": "hand-written",
  "modelId": "probe",
  "rows": [
    {"dataId": "customer", "index": 0, "values": [{"attribute": "customerId", "type": "text", "value": "c-1"}]},
    {"dataId": "customer", "index": 1, "values": [{"attribute": "customerId", "type": "text", "value": "c-1"}]}
  ]
}`
	dataset, err := DecodeRowSet([]byte(raw))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	report := CheckRows(model, dataset)

	if report.Violated != 1 {
		t.Fatalf("a hand-written duplicate reported %d violation(s): %+v", report.Violated, report.Findings)
	}
	if report.GeneratorOutput {
		t.Fatalf("a hand-written set is marked as generator output, so the verdict would read as vacuous")
	}
	// The vacuity note is absent, because the verdict is real evidence.
	for _, limit := range report.AuthorityLimits {
		if limit == RowCheckAuthorityVacuousOnGeneratedSet {
			t.Fatalf("the vacuity note is present for a hand-written set")
		}
	}
	// And both rows are named.
	for _, finding := range report.Findings {
		if finding.Obligation != ObligationKeyUnique {
			continue
		}
		if len(finding.Rows) != 2 || finding.Rows[0] != 0 || finding.Rows[1] != 1 {
			t.Fatalf("violated rows = %v, want [0 1]", finding.Rows)
		}
	}
}

// A set the developer pasted back from the generator is still marked as generator
// output: the loader does not launder provenance.
func TestRowSetLoaderKeepsGeneratorProvenance(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	generated, err := GenerateTestData(model, 2)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	encoded, err := json.Marshal(generated)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	decoded, err := DecodeRowSet(encoded)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	report := CheckRows(model, decoded)
	if !report.GeneratorOutput {
		t.Fatalf("a round-tripped generator set lost its provenance")
	}
}

// A document that is not a row set is refused rather than coerced into one.
func TestRowSetLoaderRefusesANonRowSetDocument(t *testing.T) {
	for _, raw := range []string{
		`{"dataElements": []}`,
		`not json`,
		`{"rows": [{"index": 0, "values": []}]}`,
	} {
		if _, err := DecodeRowSet([]byte(raw)); err == nil {
			t.Fatalf("a document that is not a row set was accepted: %s", raw)
		}
	}
}

// A row with no dataId cannot be matched to a declaration, so it is refused.
func TestRowSetLoaderRefusesARowWithoutADataID(t *testing.T) {
	raw := `{"schemaVersion": "hand-written", "rows": [{"index": 0, "values": []}]}`
	if _, err := DecodeRowSet([]byte(raw)); err == nil {
		t.Fatalf("a row with no dataId was accepted")
	}
}

// An unknown field is refused, so a document from a newer or different producer is
// not silently accepted with the field dropped.
func TestRowSetLoaderRefusesAnUnknownField(t *testing.T) {
	raw := `{"schemaVersion": "hand-written", "rows": [], "unexpected": true}`
	if _, err := DecodeRowSet([]byte(raw)); err == nil {
		t.Fatalf("a document with an unknown field was accepted")
	}
}

// An empty set settles nothing: the check says not-evaluable rather than satisfied,
// so an empty file cannot look like a clean run.
func TestRowSetLoaderOfAnEmptySetSettlesNothing(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{
		ID: "customer", Name: "Customer",
		Attributes:   []DataAttribute{{ID: "customerId", Name: "Customer ID", Type: "text", Key: true}},
		CompositeKey: []string{"customerId"},
	}}
	dataset, err := DecodeRowSet([]byte(`{"schemaVersion": "hand-written", "rows": []}`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	report := CheckRows(model, dataset)
	if report.Satisfied != 0 {
		t.Fatalf("an empty set reported %d satisfied obligation(s)", report.Satisfied)
	}
	if report.NotEvaluable != 2 {
		t.Fatalf("notEvaluable = %d, want 2", report.NotEvaluable)
	}
}

// Loading from a file is the same path, so a path that does not exist is refused
// rather than yielding an empty set.
func TestLoadRowSetReportsAMissingFile(t *testing.T) {
	if _, err := LoadRowSet(filepath.Join(t.TempDir(), "no-such.json")); err == nil {
		t.Fatalf("a missing file was accepted")
	}
}

// The source description names who produced the set, so a caller printing the
// answer states the provenance rather than the reader inferring it.
func TestDescribeRowSetSource(t *testing.T) {
	if got := DescribeRowSetSource(GeneratedDataset{SchemaVersion: testDataSchemaVersion}); got == "" {
		t.Fatalf("a generated set has no source description")
	} else if !containsStr(got, "vacuous") {
		t.Errorf("the generated source description does not say the verdict is vacuous: %q", got)
	}
	if got := DescribeRowSetSource(GeneratedDataset{SchemaVersion: "hand-written"}); !containsStr(got, "hand-written") {
		t.Errorf("a hand-written source description does not name its schema: %q", got)
	}
	if got := DescribeRowSetSource(GeneratedDataset{}); !containsStr(got, "unknown") {
		t.Errorf("an unnamed set is not reported as unknown: %q", got)
	}
}

// containsStr is a local substring test so this file needs no import for one call.
func containsStr(haystack, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}

// The loader reads a file the same way it reads bytes, so a file written by the
// generator and edited by hand round-trips.
func TestLoadRowSetFromAFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rows.json")
	raw := `{
  "schemaVersion": "hand-written",
  "modelId": "probe",
  "rows": [
    {"dataId": "customer", "index": 0, "values": [{"attribute": "customerId", "type": "text", "value": "c-1"}]}
  ]
}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	dataset, err := LoadRowSet(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(dataset.Rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(dataset.Rows))
	}
	if dataset.Rows[0].DataID != "customer" {
		t.Fatalf("row dataId = %q", dataset.Rows[0].DataID)
	}
}
