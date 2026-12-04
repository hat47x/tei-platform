package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests apply one decision table to a file of records. The expected
// outcomes are written here from the table, not read back from the command.

// writeDecideRecords writes a records file next to a Workspace and returns its
// path.
func writeDecideRecords(t *testing.T, root, content string) string {
	t.Helper()
	path := filepath.Join(root, "records.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// batchJSONReport is the JSON the batch form prints.
type batchJSONReport struct {
	Operator string `json:"operator"`
	File     string `json:"file"`
	Counts   struct {
		Matched   int `json:"Matched"`
		NoMatch   int `json:"NoMatch"`
		Conflict  int `json:"Conflict"`
		Undecided int `json:"Undecided"`
	} `json:"counts"`
	Records []struct {
		Index   int      `json:"index"`
		Outcome string   `json:"outcome"`
		Row     int      `json:"row"`
		Answer  string   `json:"answer"`
		Rows    []int    `json:"rows"`
		Missing []string `json:"missing"`
		Unread  []string `json:"unread"`
	} `json:"records"`
}

func runDecideBatch(t *testing.T, root, recordsPath string) (int, batchJSONReport, string) {
	t.Helper()
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate",
		"-records", recordsPath, "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	var report batchJSONReport
	if code == 0 {
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("%v: %s", err, &out)
		}
	}
	return code, report, out.String()
}

// A file of records is answered record by record, in the order the file writes
// them. The expected answers are written here from the table: 9999 is row 1,
// 10000 is row 2, premium 0 is row 3, gold matches nothing, and a record with no
// purchase amount is undecided.
func TestDecideAppliesOneTableToAFileOfRecords(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeDecideRecords(t, root, `[
  {"member_class": "standard", "purchase_amount": "9999"},
  {"member_class": "standard", "purchase_amount": "10000"},
  {"member_class": "premium", "purchase_amount": "0"},
  {"member_class": "gold", "purchase_amount": "5000"},
  {"member_class": "standard", "purchase_amount": null}
]`)
	code, report, out := runDecideBatch(t, root, records)
	if code != 0 {
		t.Fatalf("code = %d: %s", code, out)
	}
	if got, want := len(report.Records), 5; got != want {
		t.Fatalf("records = %d, want %d", got, want)
	}
	want := []struct {
		outcome string
		row     int
		answer  string
	}{
		{"matched", 1, "0"},
		{"matched", 2, "5"},
		{"matched", 3, "10"},
		{"no-match", 0, ""},
		{"undecided", 0, ""},
	}
	for i, tc := range want {
		record := report.Records[i]
		if record.Index != i {
			t.Fatalf("record %d has index %d", i, record.Index)
		}
		if record.Outcome != tc.outcome {
			t.Fatalf("record %d outcome = %q, want %q", i, record.Outcome, tc.outcome)
		}
		if record.Row != tc.row {
			t.Fatalf("record %d row = %d, want %d", i, record.Row, tc.row)
		}
		if record.Answer != tc.answer {
			t.Fatalf("record %d answer = %q, want %q", i, record.Answer, tc.answer)
		}
	}
	// The counts say the same thing without reading every record.
	if report.Counts.Matched != 3 || report.Counts.NoMatch != 1 || report.Counts.Undecided != 1 {
		t.Fatalf("counts = %+v, want matched 3, no-match 1, undecided 1", report.Counts)
	}
	// The undecided record names the input it lacks.
	if len(report.Records[4].Missing) != 1 || report.Records[4].Missing[0] != "purchase_amount" {
		t.Fatalf("missing = %v, want [purchase_amount]", report.Records[4].Missing)
	}
}

// A number written as a JSON number is the same value as the same number
// written as a string; a reader writing the file by hand uses either.
func TestDecideBatchReadsAJSONNumberAndAStringAsTheSameValue(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeDecideRecords(t, root, `[
  {"member_class": "standard", "purchase_amount": 5000},
  {"member_class": "standard", "purchase_amount": "5000"}
]`)
	code, report, out := runDecideBatch(t, root, records)
	if code != 0 {
		t.Fatalf("code = %d: %s", code, out)
	}
	for i, record := range report.Records {
		if record.Outcome != "matched" || record.Row != 1 || record.Answer != "0" {
			t.Fatalf("record %d = %+v, want row 1 answer 0", i, record)
		}
	}
}

// The text form says how many records fell into each outcome and writes one line
// per record, so a reader scanning a file sees the shape first.
func TestDecideBatchTextFormSummarisesTheFile(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeDecideRecords(t, root, `[
  {"member_class": "standard", "purchase_amount": "9999"},
  {"member_class": "gold", "purchase_amount": "5000"}
]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate", "-records", records,
	}, &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	text := out.String()
	for _, want := range []string{
		"2 records",
		"matched 1",
		"no-match 1",
		"#0\trow 1\tanswer 0",
		"#1\tno row applies",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the text form does not contain %q:\n%s", want, text)
		}
	}
}

// A value of the wrong kind for its input is refused with the record and the
// input, so the caller knows which row of the file to fix.
func TestDecideBatchRefusesAValueOfTheWrongKind(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeDecideRecords(t, root, `[
  {"member_class": "standard", "purchase_amount": "not a number"}
]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate", "-records", records,
	}, &out)
	if err == nil || code == 0 {
		t.Fatalf("code = %d err = %v, want a refusal", code, err)
	}
	if !strings.Contains(err.Error(), "record 0") || !strings.Contains(err.Error(), "purchase_amount") {
		t.Fatalf("message = %q, want it to name the record and the input", err.Error())
	}
}

// A file and a single record cannot both be stated: the record would be written
// twice.
func TestDecideRefusesBothARecordAndAFile(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeDecideRecords(t, root, `[]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate",
		"-values", "member_class=standard,purchase_amount=5000",
		"-records", records,
	}, &out)
	if err == nil || code == 0 {
		t.Fatalf("code = %d err = %v, want a refusal", code, err)
	}
	if !strings.Contains(err.Error(), "twice") {
		t.Fatalf("message = %q, want it to say the record is stated twice", err.Error())
	}
}

// An empty file is not an error: a caller checking that a table reads its file
// gets an empty batch with zero counts.
func TestDecideBatchAcceptsAnEmptyFile(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeDecideRecords(t, root, `[]`)
	code, report, out := runDecideBatch(t, root, records)
	if code != 0 {
		t.Fatalf("code = %d: %s", code, out)
	}
	if len(report.Records) != 0 {
		t.Fatalf("records = %d, want 0", len(report.Records))
	}
	if report.Counts.Matched != 0 || report.Counts.Undecided != 0 {
		t.Fatalf("counts = %+v, want zero", report.Counts)
	}
}
