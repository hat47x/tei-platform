package main

import (
	"bytes"
	"strings"
	"testing"
)

// These boundaries are exact decimal values. A binary float rounds the upper
// integer to the lower integer and the upper fraction to the lower fraction.
func TestDecideBatchPreservesExactJSONNumberBoundaries(t *testing.T) {
	root := decideWorkspace(t, `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 ..< 9007199254740993 | 1 |
| "standard" | 9007199254740993 .. | 2 |
| "premium" | 0 ..< 0.10000000000000001 | 3 |
| "premium" | 0.10000000000000001 .. | 4 |
`)
	path := writeDecideRecords(t, root, `[
		{"member_class":"standard","purchase_amount":9007199254740992},
		{"member_class":"standard","purchase_amount":9007199254740993},
		{"member_class":"standard","purchase_amount":9.007199254740993e15},
		{"member_class":"standard","purchase_amount":"9007199254740993"},
		{"member_class":"premium","purchase_amount":0.1},
		{"member_class":"premium","purchase_amount":0.10000000000000001},
		{"member_class":"premium","purchase_amount":1.0000000000000001e-1},
		{"member_class":"premium","purchase_amount":"0.10000000000000001"}
	]`)
	code, got, _ := runDecideBatch(t, root, path)
	want := []string{"1", "2", "2", "2", "3", "4", "4", "4"}
	if code != 0 || len(got.Records) != len(want) {
		t.Fatalf("code=%d records=%+v", code, got.Records)
	}
	for i, answer := range want {
		if got.Records[i].Outcome != "matched" || got.Records[i].Answer != answer {
			t.Fatalf("record %d = %+v, want matched %s", i, got.Records[i], answer)
		}
	}
}

func TestDecideBatchRejectsExcessiveJSONExponent(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	path := writeDecideRecords(t, root, `[{"member_class":"standard","purchase_amount":1e10001}]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.rate", "-records", path}, &out)
	if code == 0 || err == nil || !strings.Contains(err.Error(), "exponent") || !strings.Contains(err.Error(), "purchase_amount") {
		t.Fatalf("code=%d err=%v", code, err)
	}
}

func TestDecideBatchRejectsTrailingJSONValue(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	path := writeDecideRecords(t, root, `[] []`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.rate", "-records", path}, &out)
	if code == 0 || err == nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
}
