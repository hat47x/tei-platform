package main

import (
	"bytes"
	"strings"
	"testing"
)

// A record is not command-line syntax. Punctuation and whitespace are
// literal data; a string that spells null is not JSON null.
func TestDecideBatchPreservesJSONTextAndPresence(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	path := writeDecideRecords(t, root, `[
		{"member_class":"standard","purchase_amount":5000},
		{"member_class":"null","purchase_amount":5000},
		{"member_class":null,"purchase_amount":5000},
		{"purchase_amount":5000},
		{"member_class":"","purchase_amount":5000},
		{"member_class":" standard ","purchase_amount":5000},
		{"member_class":"\"standard\"","purchase_amount":5000},
		{"member_class":"standard,purchase_amount=10000","purchase_amount":5000},
		{"member_class":"standard,purchase_amount=10000"}
	]`)
	code, got, _ := runDecideBatch(t, root, path)
	want := []string{"matched", "no-match", "undecided", "undecided", "no-match", "no-match", "no-match", "no-match", "undecided"}
	if code != 0 || len(got.Records) != len(want) {
		t.Fatalf("code=%d records=%+v", code, got.Records)
	}
	for i, outcome := range want {
		if got.Records[i].Outcome != outcome {
			t.Fatalf("record %d: %+v, want %s", i, got.Records[i], outcome)
		}
	}
	if got.Records[0].Answer != "0" || strings.Join(got.Records[2].Missing, ",") != "member_class" ||
		strings.Join(got.Records[3].Unread, ",") != "member_class" ||
		strings.Join(got.Records[8].Unread, ",") != "purchase_amount" {
		t.Fatalf("presence or answer mismatch: %+v", got.Records)
	}
}

func TestDecideBatchRejectsAmbiguousJSONRecords(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	for _, c := range []struct {
		name string
		file string
		want string
	}{
		{"duplicate", `[{"member_class":"standard","purchase_amount":1,"purchase_amount":10000}]`, "supplied more than once"},
		{"escaped duplicate", `[{"member_class":"standard","purchase_amount":1,"purchase_\u0061mount":10000}]`, "supplied more than once"},
		{"null array", `null`, "JSON array"},
		{"null record", `[null]`, "record 0"},
		{"array record", `[[]]`, "record 0"},
		{"text is not null", `[{"member_class":"standard","purchase_amount":"null"}]`, "purchase_amount"},
		{"numeric text port", `[{"member_class":1,"purchase_amount":5000}]`, "member_class"},
		{"nested value", `[{"member_class":{"x":"standard"},"purchase_amount":5000}]`, "member_class"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := writeDecideRecords(t, root, c.file)
			var out bytes.Buffer
			code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.rate", "-records", path}, &out)
			if code == 0 || err == nil || !strings.Contains(err.Error(), c.want) || out.Len() != 0 {
				t.Fatalf("code=%d err=%v out=%s, want refusal containing %q", code, err, out.String(), c.want)
			}
		})
	}
}
