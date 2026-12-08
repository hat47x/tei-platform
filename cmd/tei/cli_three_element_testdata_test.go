package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The test-data subcommand produces candidate rows from the declared attribute
// types only. These expectations are written from what a model can support, not
// from the command's output.

type testDataEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		SchemaVersion    string                            `json:"schemaVersion"`
		ModelID          string                            `json:"modelId"`
		ModelFingerprint string                            `json:"modelFingerprint"`
		RowsPerData      int                               `json:"rowsPerData"`
		Rows             []threeelement.GeneratedRow       `json:"rows"`
		Skipped          []threeelement.SkippedDataElement `json:"skippedDataElements"`
		Summary          threeelement.DatasetSummary       `json:"summary"`
		NotCovered       []string                          `json:"notCovered"`
		AuthorityLimits  []string                          `json:"authorityLimits"`
	} `json:"result"`
}

func runTestData(t *testing.T, args ...string) (testDataEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"test-data"}, args...), &out)
	if err != nil {
		t.Fatalf("test-data %v: %v", args, err)
	}
	var envelope testDataEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("test-data %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// The shipped order-system model declares three Data elements with attributes, so
// the generator fills all of them and skips none.
func TestTestDataFillsTheShippedModel(t *testing.T) {
	model := "../../testdata/three-element/order-system/model.json"
	envelope, code := runTestData(t, "-model", model, "-rows", "2")
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	if envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("okScope = %q", envelope.OKScope)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.test-data/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	r := envelope.Result
	if r.RowsPerData != 2 {
		t.Fatalf("rowsPerData = %d, want 2", r.RowsPerData)
	}
	if len(r.Rows) == 0 {
		t.Fatalf("the shipped model produced no row")
	}
	if len(r.Skipped) != 0 {
		t.Fatalf("the shipped model skipped %+v", r.Skipped)
	}
	if r.Summary.Rows != len(r.Rows) {
		t.Fatalf("summary rows %d, list %d", r.Summary.Rows, len(r.Rows))
	}
	// Every value names the declared type it came from.
	for _, row := range r.Rows {
		for _, value := range row.Values {
			if value.Attribute == "" {
				t.Fatalf("a value has no attribute")
			}
			if value.Type == "" {
				t.Fatalf("value %q reports no declared type", value.Attribute)
			}
		}
	}
	// The limits travel.
	if len(r.NotCovered) != 5 {
		t.Fatalf("notCovered = %v, want the 5 limits", r.NotCovered)
	}
	if len(r.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
}

// Two runs of the same command produce the same rows, so a generated set can be
// committed and compared later.
func TestTestDataIsDeterministicAcrossRuns(t *testing.T) {
	model := "../../testdata/three-element/order-system/model.json"
	first, _ := runTestData(t, "-model", model, "-rows", "3")
	second, _ := runTestData(t, "-model", model, "-rows", "3")
	// Determinism over an empty set is trivially true: both loops below would run
	// zero times. The shipped model must produce rows, so that the comparison has
	// something to compare.
	if len(first.Result.Rows) == 0 {
		t.Fatalf("the shipped model produced no rows, so comparing two runs shows nothing")
	}
	if len(first.Result.Rows) != len(second.Result.Rows) {
		t.Fatalf("two runs disagree in length")
	}
	for i := range first.Result.Rows {
		if len(first.Result.Rows[i].Values) != len(second.Result.Rows[i].Values) {
			t.Fatalf("row %d disagrees in value count", i)
		}
		for j := range first.Result.Rows[i].Values {
			a := first.Result.Rows[i].Values[j]
			b := second.Result.Rows[i].Values[j]
			if a.Attribute != b.Attribute || a.Value != b.Value {
				t.Fatalf("row %d value %d differs: %+v vs %+v", i, j, a, b)
			}
		}
	}
}

// A non-positive row count is refused rather than silently producing nothing.
func TestTestDataRefusesANonPositiveRowCount(t *testing.T) {
	model := "../../testdata/three-element/order-system/model.json"
	for _, count := range []string{"0", "-2"} {
		envelope, code := runTestData(t, "-model", model, "-rows", count)
		if code != 2 {
			t.Fatalf("-rows %s exited %d, want 2", count, code)
		}
		if envelope.Error == nil {
			t.Fatalf("-rows %s produced no error", count)
		}
	}
}

// A non-integer row count is refused as an argument problem, not as a model
// problem.
func TestTestDataRefusesANonIntegerRowCount(t *testing.T) {
	envelope, code := runTestData(t,
		"-model", "../../testdata/three-element/order-system/model.json", "-rows", "three")
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v", envelope.Error)
	}
}

// A missing model is refused before anything is read.
func TestTestDataRefusesAMissingModel(t *testing.T) {
	envelope, code := runTestData(t)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "-model") {
		t.Fatalf("the refusal does not name -model: %q", envelope.Error.Message)
	}
}

// The command is advertised with the flag it requires, the optional row count, and
// the version it writes.
func TestTestDataIsAdvertised(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "test-data" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no test-data subcommand")
	}
	if len(record.RequiredFlags) != 1 || record.RequiredFlags[0] != "model" {
		t.Fatalf("required flags = %v, want [model]", record.RequiredFlags)
	}
	foundRows := false
	for _, name := range record.OptionalFlags {
		if name == "rows" {
			foundRows = true
		}
	}
	if !foundRows {
		t.Fatalf("the advertisement does not list -rows as optional: %v", record.OptionalFlags)
	}
	if record.Output != "tei.cli.three-element.test-data/v0" {
		t.Fatalf("advertised output = %q", record.Output)
	}
}
