package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func multihopCLIWorkspace(t *testing.T) string {
	t.Helper()
	root := feedWorkspace(t)
	operators := "```tei\nnamespace sales\n\noperator band:\n  takes purchase_amount: number\n\noperator rate:\n  takes band: number\n\noperator discount:\n  takes rate: number\n```\n"
	tables := `<!-- tei: decision of sales.band unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 10000 .. | 2 |

<!-- tei: decision of sales.rate unique after sales.band takes band -->
| band | answer |
| --- | --- |
| 1 | 10 |
| 2 | 20 |

<!-- tei: decision of sales.discount unique after sales.rate takes rate -->
| rate | answer |
| --- | --- |
| 10 | 100 |
| 20 | 200 |
`
	for name, content := range map[string]string{"operators.tei.md": operators, "decisions.tei.md": tables} {
		if err := os.WriteFile(filepath.Join(root, "semantic", "sales", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// Only the first table reads purchase_amount. The caller must not have to
// repeat that input in every intermediate table or supply calculated values.
func TestDecideMultiHopReadsTransitiveInput(t *testing.T) {
	root := multihopCLIWorkspace(t)
	for _, c := range []struct {
		values  string
		outcome string
		answer  string
	}{
		{"purchase_amount=5000", "matched", "100"},
		{"purchase_amount=9999", "matched", "100"},
		{"purchase_amount=10000", "matched", "200"},
		{"purchase_amount=12000,band=1,rate=10", "matched", "200"},
		{"purchase_amount=null,band=1,rate=10", "undecided", ""},
		{"band=1,rate=10", "undecided", ""},
	} {
		t.Run(c.values, func(t *testing.T) {
			var out bytes.Buffer
			code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-values", c.values, "-format", "json"}, &out)
			if err != nil || code != 0 {
				t.Fatalf("code=%d err=%v", code, err)
			}
			var got decisionReport
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Outcome != c.outcome || got.Answer != c.answer {
				t.Fatalf("got %s %q, want %s %q", got.Outcome, got.Answer, c.outcome, c.answer)
			}
		})
	}
}

func TestDecideMultiHopBatchReadsTransitiveInput(t *testing.T) {
	root := multihopCLIWorkspace(t)
	path := writeDecideRecords(t, root, `[{"purchase_amount":9999},{"purchase_amount":null,"band":1,"rate":10},{"purchase_amount":10000}]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-records", path, "-format", "json"}, &out)
	if err != nil || code != 0 {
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

func TestDecideMultiHopRejectsUnknownInput(t *testing.T) {
	root := multihopCLIWorkspace(t)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-values", "unrelated=1"}, &out)
	if err == nil || code == 0 || !strings.Contains(err.Error(), "unrelated") {
		t.Fatalf("code=%d err=%v; want unknown input refusal", code, err)
	}
}

func TestDecideMultiHopEmptyBatchRejectsInvalidFeed(t *testing.T) {
	root := multihopCLIWorkspace(t)
	path := writeDecideRecords(t, root, "[]")
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.discount", "-records", path, "-feed", "sales.rate=unrelated"}, &out)
	if err == nil || code == 0 || !strings.Contains(err.Error(), "unrelated") {
		t.Fatalf("code=%d err=%v; want invalid feed refusal", code, err)
	}
}
