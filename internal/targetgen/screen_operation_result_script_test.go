package targetgen

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// screenOperationResultScriptForTest extracts the inline script the generated
// screen carries. The production bytes are the ones tested here.
func screenOperationResultScriptForTest(t *testing.T) string {
	t.Helper()
	const startMarker = "{{end}}{{if .OperationForms}}<script>\n"
	start := strings.Index(screenHTML, startMarker)
	if start < 0 {
		t.Fatal("screenHTML has no operation result script")
	}
	rest := screenHTML[start+len(startMarker):]
	end := strings.Index(rest, "</script>")
	if end < 0 {
		t.Fatal("screenHTML operation result script has no end")
	}
	return rest[:end]
}

type screenOperationJSAnswer struct {
	Status   string `json:"status,omitempty"`
	Code     string `json:"code,omitempty"`
	Conflict string `json:"conflict,omitempty"`
	Message  string `json:"message,omitempty"`
}

type screenOperationJSView struct {
	Category          string `json:"category"`
	Write             string `json:"write"`
	Display           string `json:"display"`
	NextAction        string `json:"nextAction"`
	Action            string `json:"action"`
	Resend            string `json:"resend"`
	ResendAllowed     bool   `json:"resendAllowed"`
	LookupRequired    bool   `json:"lookupRequired"`
	LookupAvailable   bool   `json:"lookupAvailable"`
	LookupUnavailable bool   `json:"lookupUnavailable"`
	RereadRequired    bool   `json:"rereadRequired"`
	RereadFailed      bool   `json:"rereadFailed"`
}

// These expected values mirror the existing DeclaredUpdateAnswerEvidence +
// Classify cases (see tools/reference-operation-result-display). The adapter
// remains the source of the display vocabulary; this test pins the generated
// screen's copy of the same mapping for the answers the operation route emits.
func TestGeneratedScreenOperationResultClassificationMatchesTheAdapterVocabulary(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; generated screen script classification was not observed")
	}
	script := screenOperationResultScriptForTest(t)
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "screen_operation_result.js")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	harness := filepath.Join("testdata", "screen_operation_result_harness.mjs")
	if _, err := os.Stat(harness); err != nil {
		t.Fatal(err)
	}

	type testCase struct {
		name         string
		answer       screenOperationJSAnswer
		rereadFailed bool
		want         screenOperationJSView
	}
	const (
		confirmedText = "確定: 操作は確定しました。"
		rereadText    = "確定済み（再読失敗）: 操作は確定しましたが、一覧の再読に失敗し、表示の更新だけ確認できていません。"
		conflictText  = "既知の競合: この応答の処理では書き込んでいません。ただし、通信の再送により、先に届いた同じ操作が書き込んだ可能性があります。"
		rejectText    = "拒否（未実行）: 操作は実行されていません（書込み無し）。"
		failedText    = "失敗: 操作は完了しませんでした。確定したかどうかは確認できません。"
		unknownText   = "結果不明: 操作が確定したかどうかを確認できません（書込みの有無は未決です）。"
	)
	confirmed := screenOperationJSView{
		Category: "confirmed", Write: "applied-confirmed", Display: confirmedText,
		Action: "none", Resend: "never",
	}
	confirmedRereadFailed := screenOperationJSView{
		Category: "confirmed-reread-failed", Write: "applied-confirmed", Display: rereadText,
		Action: "reread-list", Resend: "never", RereadRequired: true, RereadFailed: true,
	}
	knownConflict := screenOperationJSView{
		Category: "known-conflict", Write: "not-established", Display: conflictText,
		Action: "reread-target-then-new-operation", Resend: "after-reread-and-new-operation", RereadRequired: true,
	}
	knownRejection := screenOperationJSView{
		Category: "known-rejection", Write: "not-applied-confirmed", Display: rejectText,
		Action: "check-input", Resend: "never",
	}
	resentRejection := screenOperationJSView{
		Category: "known-rejection", Write: "not-established",
		Display: "拒否: この応答の処理では書き込んでいません。ただし、通信の再送により、先に届いた同じ操作が書き込んだ可能性があります。",
		Action:  "check-input", Resend: "never",
	}
	failed := screenOperationJSView{
		Category: "failed", Write: "not-established", Display: failedText,
		Action: "lookup-unavailable", Resend: "never",
		LookupRequired: true, LookupUnavailable: true,
	}
	unknown := screenOperationJSView{
		Category: "outcome-unknown", Write: "unknown", Display: unknownText,
		Action: "lookup-unavailable", Resend: "never",
		LookupRequired: true, LookupUnavailable: true,
	}
	message := "SECRET-PROVIDER-MESSAGE must not become a classification or visible text"

	cases := []testCase{
		{name: "applied", answer: screenOperationJSAnswer{Status: "applied", Message: message}, want: confirmed},
		{name: "applied reread failed", answer: screenOperationJSAnswer{Status: "applied", Message: message}, rereadFailed: true, want: confirmedRereadFailed},
		{name: "rejected row-version conflict", answer: screenOperationJSAnswer{Status: "rejected", Code: "SAVE_EXPECTED_STATE_CONFLICT", Conflict: "row-version"}, want: knownConflict},
		{name: "rejected conflict code", answer: screenOperationJSAnswer{Status: "rejected", Code: "COMMAND_RESOURCE_CONFLICT"}, want: knownConflict},
		{name: "rejected execution failed even with conflict", answer: screenOperationJSAnswer{Status: "rejected", Code: "COMMAND_EXECUTION_FAILED", Conflict: "row-version"}, want: failed},
		{name: "rejected timeout", answer: screenOperationJSAnswer{Status: "rejected", Code: "TIMEOUT"}, want: failed},
		{name: "rejected effect unknown", answer: screenOperationJSAnswer{Status: "rejected", Code: "COMMAND_EFFECT_UNKNOWN"}, want: unknown},
		{name: "rejected partial success reread failed", answer: screenOperationJSAnswer{Status: "rejected", Code: "PROVIDER_PARTIAL"}, rereadFailed: true, want: func() screenOperationJSView { v := unknown; v.RereadFailed = true; return v }()},
		{name: "rejected guard expectation conflict", answer: screenOperationJSAnswer{Status: "rejected", Code: "TRANSITION_GUARD_EXPECTATION_CONFLICT"}, want: resentRejection},
		{name: "rejected invalid request", answer: screenOperationJSAnswer{Status: "rejected", Code: "INVALID_REQUEST"}, want: knownRejection},
		{name: "rejected stale workspace", answer: screenOperationJSAnswer{Status: "rejected", Code: "STALE_WORKSPACE_REVISION", Conflict: "workspace-revision"}, want: resentRejection},
		{name: "rejected without code", answer: screenOperationJSAnswer{Status: "rejected"}, want: unknown},
		{name: "unknown status", answer: screenOperationJSAnswer{Status: "unknown", Code: "HOST_OUTCOME_UNKNOWN"}, want: unknown},
		{name: "unrecognised status is unknown", answer: screenOperationJSAnswer{Status: "something-new"}, want: unknown},
		{name: "applied with code is unknown", answer: screenOperationJSAnswer{Status: "applied", Code: "SOMETHING"}, want: unknown},
		{name: "empty answer is unknown", answer: screenOperationJSAnswer{}, want: unknown},
	}

	inputs := make([]map[string]any, len(cases))
	for i, tc := range cases {
		inputs[i] = map[string]any{"answer": tc.answer, "rereadFailed": tc.rereadFailed}
	}
	input, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(node, harness, scriptPath)
	command.Stdin = bytes.NewReader(input)
	var out, stderr bytes.Buffer
	command.Stdout = &out
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("Node could not run the generated screen script: %v\n%s", err, stderr.String())
	}
	var got []screenOperationJSView
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("Node output is not the classified views: %v\n%s", err, out.String())
	}
	if len(got) != len(cases) {
		t.Fatalf("got %d views, want %d", len(got), len(cases))
	}
	for i, tc := range cases {
		g := got[i]
		w := tc.want
		if g.Category != w.Category || g.Write != w.Write || g.Action != w.Action ||
			g.Resend != w.Resend || g.ResendAllowed != w.ResendAllowed ||
			g.LookupRequired != w.LookupRequired || g.LookupAvailable != w.LookupAvailable ||
			g.LookupUnavailable != w.LookupUnavailable || g.RereadRequired != w.RereadRequired ||
			g.RereadFailed != w.RereadFailed || !strings.HasPrefix(g.Display, w.Display) {
			t.Fatalf("%s: classification mismatch:\n got %+v\nwant %+v", tc.name, g, w)
		}
		if strings.Contains(g.Display, "SECRET-PROVIDER-MESSAGE") || strings.Contains(g.NextAction, "SECRET-PROVIDER-MESSAGE") {
			t.Fatalf("%s: provider message text leaked into classification display", tc.name)
		}
		if len(g.NextAction) == 0 {
			t.Fatalf("%s: classified view has no next action", tc.name)
		}
	}
}

// The shared, hand-written table of answers, including fields that are not
// strings, run through the script the generated screen carries.
func TestGeneratedScreenOperationResultMatchesTheSharedAnswerTable(t *testing.T) {
	const wantRows = 219
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; generated screen script classification was not observed")
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "tools", "reference-operation-result-display", "testdata", "declared_update_answers.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Name     string          `json:"name"`
		Answer   json.RawMessage `json:"answer"`
		Category string          `json:"category"`
		Write    string          `json:"write"`
		// ScreenWrite differs from Write where the browser may have sent the
		// operation twice, which the Go boundary's single answer cannot be.
		ScreenWrite string `json:"screenWrite"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != wantRows {
		t.Fatalf("the table has %d rows, want %d", len(rows), wantRows)
	}
	scriptPath := filepath.Join(t.TempDir(), "screen_operation_result.js")
	if err := os.WriteFile(scriptPath, []byte(screenOperationResultScriptForTest(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	var inputs []map[string]any
	for _, rereadFailed := range []bool{false, true} {
		for _, row := range rows {
			inputs = append(inputs, map[string]any{"answer": row.Answer, "rereadFailed": rereadFailed})
		}
	}
	input, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(node, filepath.Join("testdata", "screen_operation_result_harness.mjs"), scriptPath)
	command.Stdin = bytes.NewReader(input)
	var out, stderr bytes.Buffer
	command.Stdout = &out
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("Node could not run the generated screen script: %v\n%s", err, stderr.String())
	}
	var got []screenOperationJSView
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("Node output is not the classified views: %v\n%s", err, out.String())
	}
	if len(got) != len(inputs) {
		t.Fatalf("got %d views, want %d", len(got), len(inputs))
	}
	for i, view := range got {
		row, rereadFailed := rows[i%len(rows)], i >= len(rows)
		category, write := row.Category, row.Write
		if row.ScreenWrite != "" {
			write = row.ScreenWrite
		}
		if rereadFailed && category == "confirmed" {
			category = "confirmed-reread-failed"
		}
		if view.Category != category || view.Write != write || view.ResendAllowed {
			t.Errorf("%s (rereadFailed=%t): category=%s write=%s resendAllowed=%t, want %s %s false",
				row.Name, rereadFailed, view.Category, view.Write, view.ResendAllowed, category, write)
		}
	}
}

// The Go adapter and the screen each hold a list of the codes returned before
// any write. Both are checked against the shared table, so a code that only the
// screen knows would go unnoticed without a row of its own.
func TestEveryPreWriteCodeOfTheScreenHasARowInTheSharedTable(t *testing.T) {
	_, rest, found := strings.Cut(screenOperationResultScriptForTest(t), "var screenOperationPreWriteCodes = ")
	list, _, closed := strings.Cut(rest, ";")
	var codes []string
	if err := json.Unmarshal([]byte(list), &codes); !found || !closed || err != nil || len(codes) == 0 {
		t.Fatalf("the screen's list is not readable: %v", err)
	}
	table, err := os.ReadFile(filepath.Join("..", "..", "tools", "reference-operation-result-display", "testdata", "declared_update_answers.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range codes {
		if !bytes.Contains(table, []byte(`"answer": {"status": "rejected", "code": "`+code+`"}`)) {
			t.Errorf("%s has no row for a plain refusal", code)
		}
	}
}
