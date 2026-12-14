package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The page for a set of records must let a business reader see which records
// were answered and which were not, without opening the JSON.
//
// The Expected answers below are written from `decideTable` (one `unique`
// table: standard 0..<10000 answers 0, standard 10000.. answers 5, premium
// 0.. answers 10) and from the records this test writes, before the command is
// run.

// writeRecordsFile writes a records file: a JSON array of objects, each an
// input name to value.
func writeRecordsFile(t *testing.T, records []map[string]any) string {
	t.Helper()
	body, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "records.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runRecordsDecide(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	code, err := runDecideCommandLine(args, &out)
	if code != 0 || err != nil {
		t.Fatalf("decide failed: code=%d err=%v output=%s", code, err, out.String())
	}
	return out.String()
}

// TestTheRecordsPageStatesCountsAndEachRecord checks the page for a mixed set:
// two records the table answers, one it does not cover, one whose input was not
// supplied, and one whose input the record holds as null.
func TestTheRecordsPageStatesCountsAndEachRecord(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeRecordsFile(t, []map[string]any{
		{"member_class": "standard", "purchase_amount": 5000},
		{"member_class": "standard", "purchase_amount": 20000},
		{"member_class": "gold", "purchase_amount": 5000},
		{"member_class": "standard"},
		{"member_class": "standard", "purchase_amount": nil},
	})
	page := runRecordsDecide(t,
		"-workspace", root,
		"-operator", "sales.rate",
		"-records", records,
		"-format", "markdown",
	)
	for _, want := range []string{
		"# sales.rate",
		"- 一致方針: `unique`",
		"5 件を当てました。一致 2 件、当たらない 1 件、競合 0 件、判定できない 2 件。",
		"| #0 | 一致（`matched`） | 1 | `0` | |",
		"| #1 | 一致（`matched`） | 2 | `5` | |",
		"| #2 | 当たらない（`no-match`） | | | この記録に当たる行はありません |",
		// The underscore is escaped in the raw Markdown; a reader sees
		// `purchase_amount`. The cause and the input named are the Expected.
		"| #3 | 判定できない（`undecided`） | | | 読み取っていない入力（not read）: purchase\\_amount |",
		"| #4 | 判定できない（`undecided`） | | | 記録に値がない入力（no value）: purchase\\_amount |",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the records page does not say %q:\n%s", want, page)
		}
	}
	// A page that lists the records but not the counts would leave the reader to
	// count them; a page that states a value for a record it could not decide
	// would be worse. Both are checked above by the exact rows.
	if strings.Count(page, "| #") != 5 {
		t.Fatalf("the page does not list one row per record:\n%s", page)
	}
}

// TestTheRecordsPageStatesAConflict checks the outcome the text form reports as
// "more than one row applies": the page names the rows instead.
func TestTheRecordsPageStatesAConflict(t *testing.T) {
	overlap := `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 .. | 0 |
| "standard" | 0 .. | 5 |
`
	root := decideWorkspace(t, overlap)
	records := writeRecordsFile(t, []map[string]any{
		{"member_class": "standard", "purchase_amount": 5000},
	})
	page := runRecordsDecide(t,
		"-workspace", root,
		"-operator", "sales.rate",
		"-records", records,
		"-format", "markdown",
	)
	for _, want := range []string{
		"1 件を当てました。一致 0 件、当たらない 0 件、競合 1 件、判定できない 0 件。",
		"| #0 | 競合（`conflict`） | | | 当たった行: 1, 2 |",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the records page does not say %q:\n%s", want, page)
		}
	}
}

// TestTheRecordsPageAgreesWithTheOtherForms checks that one set of records is
// described the same way by the page and by the JSON: the same counts, and the
// same outcome, row and answer for every record.
func TestTheRecordsPageAgreesWithTheOtherForms(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeRecordsFile(t, []map[string]any{
		{"member_class": "standard", "purchase_amount": 5000},
		{"member_class": "gold", "purchase_amount": 5000},
		{"member_class": "standard", "purchase_amount": nil},
	})
	page := runRecordsDecide(t, "-workspace", root, "-operator", "sales.rate", "-records", records, "-format", "markdown")
	raw := runRecordsDecide(t, "-workspace", root, "-operator", "sales.rate", "-records", records, "-format", "json")
	var envelope struct {
		Result struct {
			Counts struct {
				Matched   int `json:"Matched"`
				NoMatch   int `json:"NoMatch"`
				Conflict  int `json:"Conflict"`
				Undecided int `json:"Undecided"`
			} `json:"counts"`
			Records []struct {
				Index   int    `json:"index"`
				Outcome string `json:"outcome"`
				Row     int    `json:"row"`
				Answer  string `json:"answer"`
			} `json:"records"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("cannot read the JSON answer: %v %s", err, raw)
	}
	wantSummary := "3 件を当てました。一致 1 件、当たらない 1 件、競合 0 件、判定できない 1 件。"
	if envelope.Result.Counts.Matched != 1 || envelope.Result.Counts.NoMatch != 1 || envelope.Result.Counts.Undecided != 1 {
		t.Fatalf("JSON counts = %+v, want one matched, one no-match, one undecided", envelope.Result.Counts)
	}
	if !strings.Contains(page, wantSummary) {
		t.Fatalf("the page and the JSON disagree on the counts: want %q in\n%s", wantSummary, page)
	}
	// The page writes each record's outcome word, row and answer; the JSON
	// carries the same three. A mismatch would mean the page shows a different
	// decision than the machine-readable answer.
	for _, record := range envelope.Result.Records {
		row := findRecordsPageRow(t, page, record.Index)
		if !strings.Contains(row, "`"+record.Outcome+"`") {
			t.Fatalf("record #%d: the page does not state outcome %q: %s", record.Index, record.Outcome, row)
		}
		if record.Outcome == "matched" {
			if !strings.Contains(row, "| "+strconv.Itoa(record.Row)+" |") || !strings.Contains(row, "`"+record.Answer+"`") {
				t.Fatalf("record #%d: the page does not state row %d answer %q: %s", record.Index, record.Row, record.Answer, row)
			}
		}
	}
}

// findRecordsPageRow returns the page's table row for one record index.
func findRecordsPageRow(t *testing.T, page string, index int) string {
	t.Helper()
	marker := "| #" + strconv.Itoa(index) + " |"
	for _, line := range strings.Split(page, "\n") {
		if strings.HasPrefix(line, marker) {
			return line
		}
	}
	t.Fatalf("the page has no row for record #%d:\n%s", index, page)
	return ""
}
