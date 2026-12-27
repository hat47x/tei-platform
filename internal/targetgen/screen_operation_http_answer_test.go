package targetgen

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A reported answer is useful only when its HTTP envelope and its status field
// agree. These are the existing answer codes; no new code or producer mapping
// is introduced here. The case where HTTP says success but the body says the
// request was rejected is not a known refusal: the screen must not turn that
// contradiction into "no write happened".
func TestGeneratedScreenHTTPAnswerEnvelopeAgreesWithTheReportedStatus(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; generated screen HTTP-answer classification was not observed")
	}
	script := screenOperationResultScriptForTest(t)
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "screen_operation_result.js")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	const (
		applied = `{"status":"applied"}`
		denied  = `{"status":"rejected","code":"COMMAND_BUSINESS_DENIED"}`
		failed  = `{"status":"rejected","code":"COMMAND_EXECUTION_FAILED"}`
		refused = `{"status":"rejected","code":"INVALID_REQUEST"}`
	)
	cases := []struct {
		name, body, category, write string
		httpOK                      bool
	}{
		{"2xx applied", applied, "confirmed", "applied-confirmed", true},
		{"non-2xx applied is unknown", applied, "outcome-unknown", "unknown", false},
		{"2xx rejected is a contradiction", denied, "outcome-unknown", "unknown", true},
		{"non-2xx business refusal", denied, "known-rejection", "not-established", false},
		{"non-2xx request-only refusal", refused, "known-rejection", "not-applied-confirmed", false},
		{"non-2xx typed technical failure", failed, "failed", "not-established", false},
		{"non-2xx raw storage failure is unknown", `{"status":"rejected","code":"SAVE_PG_KEY_NOT_UNIQUE"}`, "outcome-unknown", "unknown", false},
		{"non-2xx effect unknown", `{"status":"rejected","code":"COMMAND_EFFECT_UNKNOWN"}`, "outcome-unknown", "unknown", false},
	}
	inputs := make([]map[string]any, len(cases))
	for i, tc := range cases {
		inputs[i] = map[string]any{"body": tc.body, "httpOK": tc.httpOK}
	}
	input, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	harness := filepath.Join("testdata", "screen_operation_http_harness.mjs")
	command := exec.Command(node, harness, scriptPath)
	command.Stdin = bytes.NewReader(input)
	var out, stderr bytes.Buffer
	command.Stdout = &out
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("Node could not run the generated screen HTTP-answer script: %v\n%s", err, stderr.String())
	}
	var got []screenOperationJSView
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("Node output is not the classified views: %v\n%s", err, out.String())
	}
	if len(got) != len(cases) {
		t.Fatalf("got %d views, want %d", len(got), len(cases))
	}
	for i, tc := range cases {
		view := got[i]
		if view.Category != tc.category || view.Write != tc.write || view.ResendAllowed {
			t.Errorf("%s: category=%s write=%s resendAllowed=%t, want %s %s false",
				tc.name, view.Category, view.Write, view.ResendAllowed, tc.category, tc.write)
		}
	}
}
