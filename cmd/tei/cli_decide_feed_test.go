package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// A decision may be applied after another (#61). `tei decide -feed` states which
// input the earlier answer feeds (#67.4 蛟呵｣廣). This file fixes what that flag
// means on a Workspace built for the test.
//
// The expected answers are written here from the two tables.

const feedOperators = "```tei\nnamespace sales\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n" +
	"  takes band: number\n" +
	"```\n"

const feedTables = `<!-- tei: decision of sales.rate unique -->
| purchase_amount | answer |
| --- | --- |
| 0 ..< 10000 | 1 |
| 10000 .. | 2 |

<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | band | answer |
| --- | --- | --- |
| 0 ..< 10000 | 1 | 10 |
| 0 ..< 10000 | 2 | 20 |
| 10000 .. | 1 | 30 |
| 10000 .. | 2 | 40 |
`

const feedNative = `namespace sales

data Order {
    attribute purchase_amount type std.decimal
}
`

func feedWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"tei.workspace.yaml":              decideManifest,
		"semantic/sales/order.tei":        feedNative,
		"semantic/sales/operators.tei.md": feedOperators,
		"semantic/sales/decisions.tei.md": feedTables,
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// With -feed, the earlier decision is decided first and its answer feeds the
// input. A record of 5000 answers 10 from the later table's first row, because
// the earlier decision answered 1.
func TestDecideFeedCarriesTheEarlierAnswer(t *testing.T) {
	root := feedWorkspace(t)
	var out bytes.Buffer
	err := runDecideCommand(root, "sales.final_rate", "purchase_amount=5000",
		parseFeedForTest(t, "sales.rate=band"), "text", &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	text := out.String()
	// The line says which earlier answer reached which input.
	if !strings.Contains(text, "before: sales.rate answered 1 (row 1), fed band") {
		t.Fatalf("the text does not say which earlier answer fed which input:\n%s", text)
	}
	// The answer follows from the table: band 1 with amount 5000 is row 1, answer 10.
	if !strings.Contains(text, "row 1") || !strings.Contains(text, "10") {
		t.Fatalf("the answer is not the first row's 10:\n%s", text)
	}
}

// Across the band boundary the earlier answer changes, and so does the later
// answer: 12000 answers band 2, and the later table's fourth row answers 40.
func TestDecideFeedFollowsTheEarlierAnswerAcrossBands(t *testing.T) {
	root := feedWorkspace(t)
	var out bytes.Buffer
	err := runDecideCommand(root, "sales.final_rate", "purchase_amount=12000",
		parseFeedForTest(t, "sales.rate=band"), "text", &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if !strings.Contains(out.String(), "before: sales.rate answered 2 (row 2), fed band") {
		t.Fatalf("the earlier answer was not 2:\n%s", out.String())
	}
}

// Without -feed the later decision reads band as not fetched, so it is undecided
// and says which input it lacked. The order alone supplies no value.
func TestDecideWithoutFeedSaysUndecided(t *testing.T) {
	root := feedWorkspace(t)
	var out bytes.Buffer
	err := runDecideCommand(root, "sales.final_rate", "purchase_amount=5000", nil, "text", &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "undecided") {
		t.Fatalf("the answer is not undecided:\n%s", text)
	}
	if !strings.Contains(text, "band") {
		t.Fatalf("the answer does not name the input it lacked:\n%s", text)
	}
}

// The JSON writes the earlier answers beside the answer, so a consumer can see
// the record the decision read. The report rides inside the v1 response
// envelope (order 6 of #6961).
func TestDecideFeedAppearsInTheJSON(t *testing.T) {
	root := feedWorkspace(t)
	var out bytes.Buffer
	err := runDecideCommand(root, "sales.final_rate", "purchase_amount=5000",
		parseFeedForTest(t, "sales.rate=band"), "json", &out)
	if err != nil {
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
		Operator     string `json:"operator"`
		Outcome      string `json:"outcome"`
		Row          int    `json:"row"`
		Answer       string `json:"answer"`
		Predecessors []struct {
			Operator string `json:"operator"`
			Outcome  string `json:"outcome"`
			Row      int    `json:"row"`
			Answer   string `json:"answer"`
			Input    string `json:"input"`
			Offered  bool   `json:"offered"`
		} `json:"predecessors"`
	}
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatalf("result is unreadable: %v\n%s", err, response.Result)
	}
	if report.Row != 1 || report.Answer != "10" {
		t.Fatalf("answered row %d as %q, want row 1 as \"10\"", report.Row, report.Answer)
	}
	if len(report.Predecessors) != 1 {
		t.Fatalf("predecessors = %d, want 1", len(report.Predecessors))
	}
	predecessor := report.Predecessors[0]
	if predecessor.Operator != "sales.rate" || predecessor.Answer != "1" || !predecessor.Offered {
		t.Fatalf("predecessor = %+v, want sales.rate answering 1 and offering it", predecessor)
	}
	if predecessor.Input != "band" {
		t.Fatalf("predecessor fed %q, want band", predecessor.Input)
	}
}

// A -feed that is not written operator=input is refused before the Workspace is
// read, so a malformed binding is an argument error and not a read failure.
func TestDecideRefusesAMalformedFeed(t *testing.T) {
	_, err := parseDecisionFeeds("sales.rate")
	if err == nil {
		t.Fatalf("a feed with no input was accepted")
	}
}

// -feed means the same thing in both modes (§69.1, §70.2). An argument error
// names the missing Workspace, not the flag: the flag is read once, before the
// single-record and batch paths part.
func TestDecideFeedIsAcceptedInBatchMode(t *testing.T) {
	var out strings.Builder
	code, err := runDecideCommandLine([]string{"-records", "unused.json", "-feed", "sales.rate=band"}, &out)
	if code != 1 || err == nil || !strings.Contains(err.Error(), "-workspace") {
		t.Fatalf("code=%d, error=%v, want the missing -workspace named and no complaint about -feed", code, err)
	}
	if strings.Contains(err.Error(), "-feed is only supported") {
		t.Fatalf("the batch path refused -feed, which it now reads: %v", err)
	}
}

// parseFeedForTest reads the same spelling the flag reads, so the test states the
// binding once.
func parseFeedForTest(t *testing.T, feeds string) []workspace.DecisionAnswerBinding {
	t.Helper()
	bindings, err := parseDecisionFeeds(feeds)
	if err != nil {
		t.Fatalf("feed %q: %v", feeds, err)
	}
	return bindings
}
