package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The responses of `decide` and `decisions` moved into the result envelope at
// v1 (order 6 of #6961): a successful answer is
// {schemaVersion, ok:true, result}, a failure is
// {schemaVersion, ok:false, error:{code,message}} on standard output, and the
// text / Markdown / Mermaid forms keep the bytes they printed before.
//
// The decision answers themselves (matched, no-match, conflict, undecided) are
// successful envelopes: an answer exists and it rides in result. A failure is
// only something that stopped the answer from being produced.
//
// The v1 identifiers are written out literally here because the repository's
// schema-version ratchet (tools/repository-plan-check) requires every identifier
// the sources write to be named by a test (#4032).
const (
	decideSchemaVersionLiteral    = "tei.cli.decide/v1"
	decisionsSchemaVersionLiteral = "tei.cli.decisions/v1"
)

// v1Response is the response envelope both commands write. It is also the shape
// the contract document's rows describe. A test that decodes the whole body
// into this type proves the response is one JSON document and not a bare report.
type v1Response struct {
	SchemaVersion string          `json:"schemaVersion"`
	OK            bool            `json:"ok"`
	Mode          string          `json:"mode"`
	Result        json.RawMessage `json:"result"`
	Error         *cliFailure     `json:"error"`
	Workspace     json.RawMessage `json:"workspace"`
}

// decodeV1Response reads one command response as the v1 envelope and fails the
// test when the bytes are not that shape.
func decodeV1Response(t *testing.T, body []byte) v1Response {
	t.Helper()
	var response v1Response
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("the response is not one JSON envelope: %v\n%s", err, body)
	}
	return response
}

// decodeDecideResult reads the single-record decide response and returns the
// report carried in result.
func decodeDecideResult(t *testing.T, body []byte) decideReport {
	t.Helper()
	response := decodeV1Response(t, body)
	if response.SchemaVersion != decideSchemaVersionLiteral {
		t.Fatalf("schemaVersion = %q, want %q", response.SchemaVersion, decideSchemaVersionLiteral)
	}
	if !response.OK || response.Error != nil || len(response.Result) == 0 {
		t.Fatalf("response = %+v, want a successful envelope with a result", response)
	}
	var report decideReport
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatalf("result is not a decide report: %v\n%s", err, response.Result)
	}
	return report
}

// decodeDecideBatchResult reads the batch decide response and returns the batch
// report carried in result.
func decodeDecideBatchResult(t *testing.T, body []byte) batchJSONReport {
	t.Helper()
	response := decodeV1Response(t, body)
	if response.SchemaVersion != decideSchemaVersionLiteral {
		t.Fatalf("schemaVersion = %q, want %q", response.SchemaVersion, decideSchemaVersionLiteral)
	}
	if !response.OK || response.Error != nil || len(response.Result) == 0 {
		t.Fatalf("response = %+v, want a successful envelope with a result", response)
	}
	var report batchJSONReport
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatalf("result is not a decide batch report: %v\n%s", err, response.Result)
	}
	return report
}

// decodeDecisionsResult reads the decisions response and returns the listing
// carried in result.
func decodeDecisionsResult(t *testing.T, body []byte) decisionsJSON {
	t.Helper()
	response := decodeV1Response(t, body)
	if response.SchemaVersion != decisionsSchemaVersionLiteral {
		t.Fatalf("schemaVersion = %q, want %q", response.SchemaVersion, decisionsSchemaVersionLiteral)
	}
	if !response.OK || response.Error != nil || len(response.Result) == 0 {
		t.Fatalf("response = %+v, want a successful envelope with a result", response)
	}
	var report decisionsJSON
	if err := json.Unmarshal(response.Result, &report); err != nil {
		t.Fatalf("result is not a decisions report: %v\n%s", err, response.Result)
	}
	return report
}

// assertV1Failure fails the test unless the body is the failure envelope of the
// command with the wanted code, no result, and an error message that names what
// went wrong.
func assertV1Failure(t *testing.T, body []byte, schemaVersion, code string, messageParts ...string) v1Response {
	t.Helper()
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(body, &keys); err != nil {
		t.Fatalf("the failure is not one JSON object: %v\n%s", err, body)
	}
	for key := range keys {
		switch key {
		case "schemaVersion", "ok", "error":
		default:
			t.Fatalf("the failure envelope carries an unexpected top-level field %q: %s", key, body)
		}
	}
	response := decodeV1Response(t, body)
	if response.SchemaVersion != schemaVersion {
		t.Fatalf("schemaVersion = %q, want %q", response.SchemaVersion, schemaVersion)
	}
	if response.OK {
		t.Fatalf("ok = true in a failure envelope: %s", body)
	}
	if response.Error == nil || response.Error.Code != code {
		t.Fatalf("error = %+v, want code %q: %s", response.Error, code, body)
	}
	if response.Result != nil {
		t.Fatalf("a failure envelope carries a result: %s", body)
	}
	for _, part := range messageParts {
		if !strings.Contains(response.Error.Message, part) {
			t.Fatalf("message = %q, want it to contain %q", response.Error.Message, part)
		}
	}
	return response
}

// A successful `decide -format json` answers with the v1 schema, ok:true and the
// report in result. The report's own fields (operator, outcome, row, answer,
// reasons) are inside result, not at the top level of the response, so a reader
// that used to decode the report directly is told to unwrap one level.
func TestDecideJSONSuccessIsTheV1Envelope(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate",
		"-values", "member_class=standard,purchase_amount=5000", "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d, want 0: %s", code, out.String())
	}

	// The response keeps its old fields only inside result: no top-level
	// `outcome`, `row` or `operator` is printed beside the envelope (#6961).
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &keys); err != nil {
		t.Fatalf("the response is not one JSON object: %v\n%s", err, out.String())
	}
	for key := range keys {
		switch key {
		case "schemaVersion", "ok", "result":
		default:
			t.Fatalf("the response carries a legacy top-level field %q beside the envelope: %s", key, out.String())
		}
	}

	report := decodeDecideResult(t, out.Bytes())
	if report.Operator != "sales.rate" || report.Outcome != "matched" || report.Row != 1 || report.Answer != "0" {
		t.Fatalf("result = %+v, want sales.rate matched at row 1 answering 0", report)
	}
}

// The JSON request is recognised as `-format json` or `-format=json`, in any
// position, because the flag parser is not consulted before the form decision.
func TestDecideJSONSuccessAcceptsTheEqualsSpelling(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-format=json", "-operator", "sales.rate", "-workspace", root,
		"-values", "member_class=standard,purchase_amount=5000",
	}, &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d, want 0: %s", code, out.String())
	}
	report := decodeDecideResult(t, out.Bytes())
	if report.Outcome != "matched" || report.Row != 1 {
		t.Fatalf("result = %+v, want a matched row 1", report)
	}
}

// argvRequestsDecideJSON is the form decision itself: a later -format replaces
// an earlier one the way the FlagSet parses them, and both spellings count.
func TestDecideJSONRequestDetection(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{name: "no format", args: []string{"-workspace", "w"}},
		{name: "separate word", args: []string{"-format", "json"}, want: true},
		{name: "equals", args: []string{"-format=json"}, want: true},
		{name: "double dash", args: []string{"--format=json"}, want: true},
		{name: "any position", args: []string{"-operator", "a", "-format", "json", "-workspace", "w"}, want: true},
		{name: "last format wins", args: []string{"-format", "json", "-format", "text"}},
		{name: "json wins last", args: []string{"-format", "text", "-format", "json"}, want: true},
		{name: "missing value", args: []string{"-format"}},
		{name: "markdown requests no JSON envelope", args: []string{"-format", "markdown"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := argvRequestsDecideJSON(tc.args); got != tc.want {
				t.Fatalf("argvRequestsDecideJSON(%q) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}

// A named operator with no table is a semantic miss about the Workspace, not a
// bad argument: the JSON form answers DECISION_NOT_FOUND with exit 1, ok:false,
// and an error message that names both the operator asked for and the ones the
// Workspace states. The same invocation without -format json keeps the free-text
// error on standard error (here: a returned error for main to print).
func TestDecideJSONFailureForAnUnknownOperatorIsTheEnvelope(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.unknown",
		"-values", "member_class=standard", "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("a JSON failure must not leave an error for main to print: %v", err)
	}
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeDecisionNotFound,
		"sales.unknown", "sales.rate")

	var textOut bytes.Buffer
	code, err = runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.unknown", "-values", "member_class=standard",
	}, &textOut)
	if code != 1 || err == nil {
		t.Fatalf("text form: code = %d, err = %v, want exit 1 and a free-text error", code, err)
	}
	if textOut.Len() != 0 {
		t.Fatalf("text form wrote %q to standard output, want nothing before the envelope shape", textOut.String())
	}
	if !strings.Contains(err.Error(), "sales.unknown") {
		t.Fatalf("text error = %q, want it to name the unknown operator", err.Error())
	}
}

// An unknown flag is an argument failure. The form decision reads argv, so even
// the parse failure is answered in the envelope the caller asked for.
func TestDecideJSONFailureForAnUnknownFlagIsInvalidArgument(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-format", "json", "-not-a-flag", "x",
	}, &out)
	if err != nil {
		t.Fatalf("a JSON failure must not leave an error for main to print: %v", err)
	}
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeInvalidArgument,
		"-not-a-flag")

	var textOut bytes.Buffer
	code, err = runDecideCommandLine([]string{
		"-workspace", root, "-not-a-flag", "x",
	}, &textOut)
	if code != 2 || err == nil {
		t.Fatalf("text form: code = %d, err = %v, want exit 2 and a free-text error", code, err)
	}
	if textOut.Len() != 0 {
		t.Fatalf("text form wrote %q to standard output", textOut.String())
	}
}

// A Workspace that cannot be loaded is WORKSPACE_LOAD_FAILED with exit 2, the
// same code the other read commands use for the same failure.
func TestDecideJSONFailureForAnUnreadableWorkspaceIsWorkspaceLoadFailed(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent-workspace")
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", absent, "-operator", "sales.rate",
		"-values", "member_class=standard", "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("a JSON failure must not leave an error for main to print: %v", err)
	}
	if code != 2 {
		t.Fatalf("code = %d, want 2: %s", code, out.String())
	}
	assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeWorkspaceLoadFailed)
}

// Two tables for one operator are not guessed between: the envelope says
// DECISION_AMBIGUOUS with exit 1.
func TestDecideJSONFailureForTwoTablesOfOneOperatorIsAmbiguous(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	second := `<!-- tei: decision of sales.rate unique -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 .. | 0 |
`
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "decision2.tei.md"), []byte(second), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate",
		"-values", "member_class=standard,purchase_amount=5000", "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("a JSON failure must not leave an error for main to print: %v", err)
	}
	if code != 1 {
		t.Fatalf("code = %d, want 1: %s", code, out.String())
	}
	assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeDecisionAmbiguous, "sales.rate")
}

// A records file the caller named but that cannot be read is an input failure
// (exit 2, INPUT_LOAD_FAILED), distinct from a broken Workspace. The text form
// keeps the exit code it returned before the envelope (1) and names the path.
func TestDecideJSONFailureForAnUnreadableRecordsFileIsInputLoadFailed(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	absent := filepath.Join(t.TempDir(), "absent-records.json")
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate", "-records", absent, "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("a JSON failure must not leave an error for main to print: %v", err)
	}
	if code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	assertV1Failure(t, out.Bytes(), decideSchemaVersionLiteral, resultCodeInputLoadFailed,
		"absent-records.json")

	var textOut bytes.Buffer
	code, err = runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate", "-records", absent,
	}, &textOut)
	if code != 1 || err == nil {
		t.Fatalf("text form: code = %d, err = %v, want exit 1 and a free-text error", code, err)
	}
	if textOut.Len() != 0 {
		t.Fatalf("text form wrote %q to standard output", textOut.String())
	}
	if !strings.Contains(err.Error(), "absent-records.json") {
		t.Fatalf("text error = %q, want it to name the path", err.Error())
	}
}

// A batch of records is answered in the same envelope, and the batch report
// (counts and records) is the result.
func TestDecideBatchJSONSuccessIsTheV1Envelope(t *testing.T) {
	root := decideWorkspace(t, decideTable)
	records := writeDecideRecords(t, root, `[
  {"member_class": "standard", "purchase_amount": "9999"},
  {"member_class": "gold", "purchase_amount": "5000"}
]`)
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate", "-records", records, "-format", "json",
	}, &out)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d, want 0: %s", code, out.String())
	}
	report := decodeDecideBatchResult(t, out.Bytes())
	if len(report.Records) != 2 || report.Records[0].Outcome != "matched" || report.Records[1].Outcome != "no-match" {
		t.Fatalf("result = %+v, want a matched record and a no-match record", report)
	}
}

// A successful decisions listing is the v1 envelope with the decisionsReport in
// result; the report's `decisions` array is one level down, not top level.
func TestDecisionsJSONSuccessIsTheV1Envelope(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-format", "json", "-workspace", root}, &out)
	if err != nil {
		t.Fatalf("decisions: %v", err)
	}
	if code != 0 {
		t.Fatalf("code = %d, want 0: %s", code, out.String())
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &keys); err != nil {
		t.Fatalf("the response is not one JSON object: %v\n%s", err, out.String())
	}
	for key := range keys {
		switch key {
		case "schemaVersion", "ok", "result":
		default:
			t.Fatalf("the response carries a legacy top-level field %q beside the envelope: %s", key, out.String())
		}
	}
	report := decodeDecisionsResult(t, out.Bytes())
	if len(report.Decisions) != 1 || report.Decisions[0].Operator != "sales.rate" {
		t.Fatalf("result = %+v, want the sales.rate decision", report)
	}
}

// An -operator filter that names no stated decision is declared in the envelope
// as DECISION_NOT_FOUND with exit 1; the text form keeps its stderr text.
func TestDecisionsJSONFailureForAnUnknownOperatorIsTheEnvelope(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	var out bytes.Buffer
	code, err := runDecisionsCommandLine([]string{"-workspace", root, "-operator", "sales.unknown", "-format", "json"}, &out)
	if err != nil {
		t.Fatalf("a JSON failure must not leave an error for main to print: %v", err)
	}
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	assertV1Failure(t, out.Bytes(), decisionsSchemaVersionLiteral, resultCodeDecisionNotFound,
		"sales.unknown")

	var textOut bytes.Buffer
	code, err = runDecisionsCommandLine([]string{"-workspace", root, "-operator", "sales.unknown"}, &textOut)
	if code != 1 || err == nil {
		t.Fatalf("text form: code = %d, err = %v, want exit 1 and a free-text error", code, err)
	}
	if textOut.Len() != 0 {
		t.Fatalf("text form wrote %q to standard output", textOut.String())
	}
	if !strings.Contains(err.Error(), "sales.unknown") {
		t.Fatalf("text error = %q, want it to name the unknown operator", err.Error())
	}
}

// The text / Markdown / Mermaid forms keep the bytes they printed before the
// envelope was added: the envelope is a JSON-format change only.
func TestDecideTextFormsAreUnchangedByTheEnvelope(t *testing.T) {
	root := decideWorkspace(t, decideTable)

	// One record: the table answers row 1 as 0, and the text form is the same
	// tab-separated line it was.
	var out bytes.Buffer
	code, err := runDecideCommandLine([]string{
		"-workspace", root, "-operator", "sales.rate",
		"-values", "member_class=standard,purchase_amount=5000",
	}, &out)
	if err != nil || code != 0 {
		t.Fatalf("decide: code = %d, err = %v", code, err)
	}
	if got, want := out.String(), "sales.rate\trow 1\tanswer 0\n"; got != want {
		t.Fatalf("text form = %q, want %q", got, want)
	}

	// A batch: the summary line and one line per record, still text.
	records := writeDecideRecords(t, root, `[
  {"member_class": "standard", "purchase_amount": "9999"},
  {"member_class": "gold", "purchase_amount": "5000"}
]`)
	out.Reset()
	code, err = runDecideCommandLine([]string{"-workspace", root, "-operator", "sales.rate", "-records", records}, &out)
	if err != nil || code != 0 {
		t.Fatalf("decide batch: code = %d, err = %v", code, err)
	}
	text := out.String()
	for _, want := range []string{"2 records", "matched 1", "#0\trow 1\tanswer 0", "#1\tno row applies"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the batch text form does not contain %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, `"schemaVersion"`) {
		t.Fatalf("the text form carries an envelope:\n%s", text)
	}
}

// The decisions text, Markdown and Mermaid forms still carry no envelope.
func TestDecisionsTextFormsAreUnchangedByTheEnvelope(t *testing.T) {
	root := decisionsWorkspace(t, decisionsCoveredTable)
	for _, tc := range []struct {
		format   string
		contains []string
	}{
		{format: "", contains: []string{"sales.rate\tunique", "row 1", "answer 0"}},
		{format: "markdown", contains: []string{"# sales.rate", "`unique`", "## 判定表"}},
		{format: "mermaid", contains: []string{"```mermaid", "flowchart LR", "sales.rate"}},
	} {
		t.Run("format "+tc.format, func(t *testing.T) {
			args := []string{"-workspace", root}
			if tc.format != "" {
				args = append(args, "-format", tc.format)
			}
			var out bytes.Buffer
			code, err := runDecisionsCommandLine(args, &out)
			if err != nil || code != 0 {
				t.Fatalf("decisions: code = %d, err = %v", code, err)
			}
			text := out.String()
			for _, want := range tc.contains {
				if !strings.Contains(text, want) {
					t.Fatalf("the form does not contain %q:\n%s", want, text)
				}
			}
			if strings.Contains(text, `"schemaVersion"`) {
				t.Fatalf("the form carries an envelope:\n%s", text)
			}
		})
	}
}
