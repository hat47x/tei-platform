package targetgen

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestDSH072334InputLessTimeoutScreenProbe is an independent real-Chromium
// probe of the generated screen script: an input-less approval answered by a
// pre-commit TIMEOUT may be released after a no-receipt lookup, an unconfirmed
// 502 may not, and clearing the saved attempt under an open page stops lookup.
// It does not establish the Host's TIMEOUT origin or real DB state; those need
// the real Host/PostgreSQL witness.
func TestDSH072334InputLessTimeoutScreenProbe(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	playwright := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	browser := os.Getenv("TEI_VIEW_BROWSER_BINARY")
	if browser == "" {
		browser = os.Getenv("TEI_BROWSER_BINARY")
	}
	if playwright == "" || browser == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT / browser binary is unset")
	}
	script := screenOperationResultScriptForTest(t)
	if !strings.Contains(script, "screenRecoveryResult") {
		script += "\n" + screenRecoveryScript
	}
	payload, err := json.Marshal(map[string]any{"script": script, "playwrightRoot": playwright, "browser": browser})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "testdata/dsh07_2334_timeout_probe.mjs")
	cmd.Stdin = bytes.NewReader(payload)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("timeout probe failed: %v\nstderr:%s\nstdout:%s", err, stderr.String(), out.String())
	}
	type state struct {
		PendingKept    bool           `json:"pendingKept"`
		LookupButton   bool           `json:"lookupButton"`
		ReleaseButton  bool           `json:"releaseButton"`
		Category       string         `json:"category"`
		Write          string         `json:"write"`
		LookupFailed   string         `json:"lookupFailed"`
		SubmitDisabled bool           `json:"submitDisabled"`
		Next           string         `json:"next"`
		Body           map[string]any `json:"body"`
	}
	var report struct {
		ABefore, AAfterLookup, AAfterRelease state
		BBefore, BAfterLookup, BAfterSwitch  state
		APostsAfterLookup, APostsTotal       []string
		BPostsAfterLookup, BPostsTotal       []string
		PageErrors                           []string
		InitialHtmlHasNoInput                int `json:"initialHtmlHasNoInput"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("timeout probe output: %v\n%s", err, out.String())
	}
	for name, s := range map[string]state{"aBefore": report.ABefore, "aAfterLookup": report.AAfterLookup, "aAfterRelease": report.AAfterRelease, "bBefore": report.BBefore, "bAfterLookup": report.BAfterLookup, "bAfterSwitch": report.BAfterSwitch} {
		t.Logf("timeout probe %s: category=%s write=%s pending=%t lookup=%t release=%t failed=%q submitDisabled=%t next=%q", name, s.Category, s.Write, s.PendingKept, s.LookupButton, s.ReleaseButton, s.LookupFailed, s.SubmitDisabled, s.Next)
	}
	t.Logf("timeout probe posts: aAfterLookup=%v aTotal=%v bAfterLookup=%v bTotal=%v pageErrors=%v inputCount=%d", report.APostsAfterLookup, report.APostsTotal, report.BPostsAfterLookup, report.BPostsTotal, report.PageErrors, report.InitialHtmlHasNoInput)

	if len(report.PageErrors) != 0 {
		t.Errorf("page errors: %v", report.PageErrors)
	}
	if report.InitialHtmlHasNoInput != 0 {
		t.Errorf("the probe form unexpectedly has input fields: %d", report.InitialHtmlHasNoInput)
	}
	if report.ABefore.Category != "failed" || report.ABefore.Write != "not-established" || !report.ABefore.PendingKept || !report.ABefore.LookupButton || report.ABefore.ReleaseButton {
		t.Errorf("input-less TIMEOUT before lookup = %+v; want failed/not-established, pending and lookup but no release yet", report.ABefore)
	}
	if !report.AAfterLookup.ReleaseButton || !report.AAfterLookup.PendingKept || report.AAfterLookup.LookupFailed != "true" || !report.AAfterLookup.SubmitDisabled {
		t.Errorf("input-less TIMEOUT after LOOKUP_NOT_RECORDED must offer release and keep pending: %+v", report.AAfterLookup)
	}
	if report.AAfterRelease.PendingKept || report.AAfterRelease.LookupButton || report.AAfterRelease.ReleaseButton || report.AAfterRelease.SubmitDisabled {
		t.Errorf("release must clear the input-less attempt and enable a new explicit attempt: %+v", report.AAfterRelease)
	}
	if report.AAfterRelease.Body["expectedVersion"] != "3" || report.AAfterRelease.Body["order_id"] != "1001" {
		t.Errorf("after release the form must show the current input-less body: %v", report.AAfterRelease.Body)
	}
	if report.BBefore.Category != "outcome-unknown" || report.BBefore.Write != "unknown" || !report.BBefore.PendingKept || !report.BBefore.LookupButton || report.BBefore.ReleaseButton {
		t.Errorf("input-less 502 unknown before lookup = %+v", report.BBefore)
	}
	if report.BAfterLookup.ReleaseButton || !report.BAfterLookup.PendingKept || !report.BAfterLookup.SubmitDisabled || report.BAfterLookup.LookupFailed != "true" {
		t.Errorf("unconfirmed 502 after a no-receipt lookup must not offer release: %+v", report.BAfterLookup)
	}
	if !strings.Contains(report.BAfterSwitch.Next, "記録が変わったため") || report.BAfterSwitch.ReleaseButton {
		t.Errorf("a changed tab attempt must stop lookup without release: %+v", report.BAfterSwitch)
	}
	if len(report.APostsAfterLookup) != 1 || report.APostsAfterLookup[0] != "/orders/approve/result" ||
		len(report.APostsTotal) != 1 || len(report.BPostsAfterLookup) != 1 || len(report.BPostsTotal) != 1 {
		t.Errorf("only one explicit lookup POST may happen; never a save POST: a=%v b=%v", report.APostsTotal, report.BPostsTotal)
	}
}
