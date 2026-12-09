package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A batch of records asks the same ordered question of each record. This file
// fixes what -feed means when the caller offers a file of records: every record
// is decided independently, and each record's predecessor answer is its own.
//
// The expected answers are written here from the two tables.

func writeFeedRecords(t *testing.T, root string, records []map[string]any) string {
	t.Helper()
	encoded, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "records.json")
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Three records across both bands each get their own predecessor answer, in the
// order the file states them.
func TestDecideBatchFeedDecidesEachRecordIndependently(t *testing.T) {
	root := feedWorkspace(t)
	recordsPath := writeFeedRecords(t, root, []map[string]any{
		{"purchase_amount": "5000"},
		{"purchase_amount": "12000"},
		{"purchase_amount": "9999"},
	})
	var out bytes.Buffer
	if err := runDecideRecordsCommand(root, "sales.final_rate", recordsPath,
		parseFeedForTest(t, "sales.rate=band"), "json", &out); err != nil {
		t.Fatalf("decide: %v", err)
	}
	// The batch report rides inside the v1 response envelope (order 6 of #6961).
	var response v1Response
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("the response is unreadable: %v\n%s", err, out.String())
	}
	if response.SchemaVersion != decideSchemaVersionLiteral || !response.OK || response.Error != nil {
		t.Fatalf("response = %+v, want the decide v1 success envelope", response)
	}
	var report struct {
		Counts struct {
			Matched   int `json:"matched"`
			NoMatch   int `json:"noMatch"`
			Conflict  int `json:"conflict"`
			Undecided int `json:"undecided"`
		} `json:"counts"`
		Records []struct {
			Index        int    `json:"index"`
			Row          int    `json:"row"`
			Answer       string `json:"answer"`
			Predecessors []struct {
				Operator string `json:"operator"`
				Row      int    `json:"row"`
				Answer   string `json:"answer"`
				Input    string `json:"input"`
				Offered  bool   `json:"offered"`
			} `json:"predecessors"`
		} `json:"records"`
	}
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatalf("result is unreadable: %v\n%s", err, response.Result)
	}
	// Every record is below or above 10000, so every one matches.
	if report.Counts.Matched != 3 {
		t.Fatalf("matched = %d, want 3", report.Counts.Matched)
	}
	if len(report.Records) != 3 {
		t.Fatalf("records = %d, want 3", len(report.Records))
	}
	// The expectation follows from the tables: below 10000 the predecessor
	// answers 1 and the later decision answers 10 from row 1; from 10000 it
	// answers 2 and 40 from row 4.
	want := map[int]struct {
		row, predRow       int
		answer, predAnswer string
	}{
		0: {row: 1, answer: "10", predRow: 1, predAnswer: "1"},
		1: {row: 4, answer: "40", predRow: 2, predAnswer: "2"},
		2: {row: 1, answer: "10", predRow: 1, predAnswer: "1"},
	}
	for _, record := range report.Records {
		expected := want[record.Index]
		if record.Row != expected.row || record.Answer != expected.answer {
			t.Fatalf("record %d answered row %d as %q, want row %d as %q",
				record.Index, record.Row, record.Answer, expected.row, expected.answer)
		}
		if len(record.Predecessors) != 1 {
			t.Fatalf("record %d predecessors = %d, want 1", record.Index, len(record.Predecessors))
		}
		predecessor := record.Predecessors[0]
		if predecessor.Operator != "sales.rate" || predecessor.Input != "band" || !predecessor.Offered {
			t.Fatalf("record %d predecessor = %+v, want sales.rate feeding band", record.Index, predecessor)
		}
		// Each record's predecessor answered about that record, not about the
		// one before it.
		if predecessor.Row != expected.predRow || predecessor.Answer != expected.predAnswer {
			t.Fatalf("record %d predecessor answered row %d as %q, want row %d as %q",
				record.Index, predecessor.Row, predecessor.Answer, expected.predRow, expected.predAnswer)
		}
	}
}

// Without -feed a batch record reads the input as not fetched, so it is
// undecided: the order alone supplies no value, the same as one record.
func TestDecideBatchWithoutFeedSaysUndecided(t *testing.T) {
	root := feedWorkspace(t)
	recordsPath := writeFeedRecords(t, root, []map[string]any{
		{"purchase_amount": "5000"},
	})
	var out bytes.Buffer
	if err := runDecideRecordsCommand(root, "sales.final_rate", recordsPath, nil, "json", &out); err != nil {
		t.Fatalf("decide: %v", err)
	}
	var response v1Response
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("the response is unreadable: %v\n%s", err, out.String())
	}
	if response.SchemaVersion != decideSchemaVersionLiteral || !response.OK || response.Error != nil {
		t.Fatalf("response = %+v, want the decide v1 success envelope", response)
	}
	var report struct {
		Counts struct {
			Undecided int `json:"undecided"`
		} `json:"counts"`
		Records []struct {
			Outcome string   `json:"outcome"`
			Unread  []string `json:"unread"`
		} `json:"records"`
	}
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatalf("result is unreadable: %v\n%s", err, response.Result)
	}
	if report.Counts.Undecided != 1 {
		t.Fatalf("undecided = %d, want 1", report.Counts.Undecided)
	}
	if len(report.Records) != 1 || report.Records[0].Outcome != "undecided" {
		t.Fatalf("records = %+v, want one undecided", report.Records)
	}
	if len(report.Records[0].Unread) != 1 || report.Records[0].Unread[0] != "band" {
		t.Fatalf("unread = %v, want [band]", report.Records[0].Unread)
	}
}
