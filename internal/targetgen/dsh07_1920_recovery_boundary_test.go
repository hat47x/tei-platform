package targetgen

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type dsh071920CategoryResult struct {
	Name              string `json:"name"`
	Category          string `json:"category"`
	Write             string `json:"write"`
	PendingKept       bool   `json:"pendingKept"`
	LookupButton      bool   `json:"lookupButton"`
	Action            string `json:"action"`
	LookupUnavailable string `json:"lookupUnavailable"`
	LookupFailed      string `json:"lookupFailed"`
	Display           string `json:"display"`
	Next              string `json:"next"`
}

// TestDSH071920RecoveryCategoryProbe drives the real generated screen's
// screenRecoveryResult in Chromium over every view the generated classifier
// can produce. It checks the display-contract rule: keep a pending attempt when
// the write is unknown or not established; clear it only on a confirmed write;
// a stale answer changes nothing; after a reread, an explicit release may
// start a new attempt for a not-established conflict/rejection, never unknown.
func TestDSH071920RecoveryCategoryProbe(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available")
	}
	playwright := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	browser := os.Getenv("TEI_VIEW_BROWSER_BINARY")
	if playwright == "" || browser == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT or TEI_VIEW_BROWSER_BINARY is unset")
	}
	script := screenOperationResultScriptForTest(t)
	if !strings.Contains(script, "screenRecoveryResult") {
		script += "\n" + screenRecoveryScript
	}
	payload, err := json.Marshal(map[string]any{"script": script, "playwrightRoot": playwright, "browser": browser})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "testdata/dsh07_1920_recovery_probe.mjs")
	cmd.Stdin = bytes.NewReader(payload)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("recovery probe failed: %v\nstderr:%s\nstdout:%s", err, stderr.String(), out.String())
	}
	var report struct {
		Cases        []dsh071920CategoryResult `json:"cases"`
		Mismatches   map[string]map[string]any `json:"mismatches"`
		Delayed      map[string]any            `json:"delayed"`
		SameKey      map[string]any            `json:"sameKey"`
		NoEndpoint   map[string]any            `json:"noEndpoint"`
		ConflictKept map[string]any            `json:"conflictKept"`
		AfterReread  map[string]any            `json:"afterReread"`
		AfterRelease map[string]any            `json:"afterRelease"`
		PageErrors   []string                  `json:"pageErrors"`
		Errors       []string                  `json:"errors"`
		Posts        []string                  `json:"posts"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("recovery probe output: %v\n%s", err, out.String())
	}
	for _, c := range report.Cases {
		t.Logf("recovery category %s: category=%s write=%s pendingKept=%t lookupButton=%t action=%s lookupUnavailable=%s lookupFailed=%s display=%q next=%q",
			c.Name, c.Category, c.Write, c.PendingKept, c.LookupButton, c.Action, c.LookupUnavailable, c.LookupFailed, c.Display, c.Next)
		if (c.Write == "unknown" || c.Write == "not-established") && (!c.PendingKept || !c.LookupButton) {
			t.Errorf("category %s has write=%s but recovery cleared the pending attempt or omitted the lookup control", c.Name, c.Write)
		}
		if (c.Write == "applied-confirmed" || c.Write == "not-applied-confirmed") && (c.PendingKept || c.LookupButton) {
			t.Errorf("category %s has a confirmed write=%s but recovery kept a pending lookup control", c.Name, c.Write)
		}
	}
	for name, value := range report.Mismatches {
		raw, _ := json.Marshal(value)
		t.Logf("recovery mismatch %s: %s", name, raw)
	}
	for field, value := range map[string]map[string]any{
		"delayed": report.Delayed, "sameKey": report.SameKey,
	} {
		raw, _ := json.Marshal(value)
		t.Logf("recovery %s: %s", field, raw)
	}
	raw, _ := json.Marshal(report.NoEndpoint)
	t.Logf("recovery noEndpoint: %s", raw)
	for field, value := range map[string]map[string]any{
		"conflictKept": report.ConflictKept, "afterReread": report.AfterReread, "afterRelease": report.AfterRelease,
	} {
		raw, _ := json.Marshal(value)
		t.Logf("recovery %s: %s", field, raw)
	}
	if len(report.Errors) != 0 || len(report.PageErrors) != 0 {
		t.Errorf("page errors: probe=%v page=%v", report.Errors, report.PageErrors)
	}
	if len(report.Posts) != 1 || report.Posts[0] != "/orders/approve/result" {
		t.Errorf("the recovery probe must only send its explicit lookup POST (no save resend), got: %v", report.Posts)
	}
	for _, name := range []string{"source", "route"} {
		m := report.Mismatches[name]
		if m["pendingKept"] != true || m["button"] != false || m["action"] != "lookup-unavailable" || m["submitDisabled"] != true {
			t.Errorf("%s mismatch must keep pending, omit lookup, keep unknown lookup-unavailable and prevent submit: %v", name, m)
		}
	}
	delayed, _ := report.Delayed["unknown"].(map[string]any)
	if delayed["pendingKept"] != true || delayed["button"] != false || delayed["stale"] != "true" || delayed["submitDisabled"] != true {
		t.Errorf("delayed unknown must leave the saved attempt and its controls unchanged, stale and without resend: %v", delayed)
	}
	delayedConflict, _ := report.Delayed["conflict"].(map[string]any)
	if delayedConflict["write"] != "not-established" || delayedConflict["pendingKept"] != true ||
		delayedConflict["button"] != false || delayedConflict["stale"] != "true" || delayedConflict["submitDisabled"] != true {
		t.Errorf("delayed known-conflict must keep the pending attempt and leave controls unchanged, stale and without resend: %v", delayedConflict)
	}
	for _, name := range []string{"first", "second"} {
		m, _ := report.SameKey[name].(map[string]any)
		if m["pendingKept"] != true || m["button"] != true || m["submitDisabled"] != true {
			t.Errorf("same-key %s must retain its own pending and lookup control and block submit: %v", name, m)
		}
	}
	if report.SameKey["appliedSeq"] != float64(2) {
		t.Errorf("same-key appliedSeq = %v, want 2", report.SameKey["appliedSeq"])
	}
	if report.NoEndpoint["pendingKept"] != true || report.NoEndpoint["button"] != true ||
		report.NoEndpoint["lookupFailed"] != "true" || report.NoEndpoint["submitDisabled"] != true ||
		report.NoEndpoint["category"] != "outcome-unknown" {
		t.Errorf("a missing lookup endpoint must keep pending, mark lookup failed, stay unknown and block submit: %v", report.NoEndpoint)
	}
	if report.ConflictKept["pendingKept"] != true || report.ConflictKept["lookup"] != true ||
		report.ConflictKept["releaseBeforeReread"] != false || report.ConflictKept["write"] != "not-established" ||
		report.ConflictKept["submitDisabled"] != true {
		t.Errorf("a not-established conflict must keep the pending attempt and lookup control, without release before a reread: %v", report.ConflictKept)
	}
	if report.AfterReread["pendingKept"] != true || report.AfterReread["lookup"] != true ||
		report.AfterReread["release"] != true || report.AfterReread["write"] != "unknown" ||
		report.AfterReread["bodyVersion"] != "3" || report.AfterReread["submitDisabled"] != true {
		t.Errorf("after a reread of changed values the not-established attempt must offer lookup and explicit release: %v", report.AfterReread)
	}
	if report.AfterRelease["pendingKept"] != false || report.AfterRelease["lookup"] != false ||
		report.AfterRelease["release"] != false || report.AfterRelease["submitDisabled"] != false ||
		report.AfterRelease["bodyVersion"] != "3" {
		t.Errorf("explicit release after reread must clear the attempt and allow a new attempt from the fresh values: %v", report.AfterRelease)
	}
}
