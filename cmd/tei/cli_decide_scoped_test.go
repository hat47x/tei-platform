package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestDecideScopedSingleAndBatchKeepOperatorInputsSeparate(t *testing.T) {
	root := multihopCLIWorkspace(t)
	// Each stage's fed port overrides its own supplied stale value.
	// Only sales.band reads purchase_amount.
	for _, c := range []struct {
		values  string
		outcome string
		answer  string
	}{
		{"sales.band:purchase_amount=9999,sales.rate:band=2,sales.discount:rate=20", "matched", "100"},
		{"sales.band:purchase_amount=10000", "matched", "200"},
		{"sales.rate:band=1,sales.discount:rate=10", "undecided", ""},
	} {
		var out bytes.Buffer
		code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-scoped", "-values", c.values, "-format", "json"}, &out)
		if code != 0 || err != nil {
			t.Fatalf("%s: code=%d err=%v", c.values, code, err)
		}
		var got decisionReport
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Outcome != c.outcome || got.Answer != c.answer {
			t.Fatalf("%s: got %+v, want %s %q", c.values, got, c.outcome, c.answer)
		}
	}
	path := writeDecideRecords(t, root, `[{"sales.band:purchase_amount":9999},{"sales.band:purchase_amount":null},{"sales.band:purchase_amount":10000}]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-scoped", "-records", path, "-format", "json"}, &out)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	var got decideBatchReport
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Records) != 3 || got.Counts.Matched != 2 || got.Counts.Undecided != 1 {
		t.Fatalf("unexpected batch: %+v", got)
	}
	for i, want := range []string{"100", "", "200"} {
		if got.Records[i].Index != i || got.Records[i].Answer != want {
			t.Fatalf("record %d: %+v, want %q", i, got.Records[i], want)
		}
	}
}

func TestDecideScopedRejectsUnqualifiedAndUnknownAddresses(t *testing.T) {
	root := multihopCLIWorkspace(t)
	for _, key := range []string{"purchase_amount", "sales.discount:purchase_amount", "sales.unknown:purchase_amount"} {
		var out bytes.Buffer
		code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-scoped", "-values", key+"=5000"}, &out)
		if code == 0 || err == nil || !strings.Contains(err.Error(), key) || out.Len() != 0 {
			t.Fatalf("%s: code=%d err=%v out=%s", key, code, err, out.String())
		}
	}
}
