package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestStudioRendererShowsTheDeclaredConflictInARealBrowser is the #8364 D5
// remainder: the Studio renderer (cmd/tei-studio/assets/main.js), driven in a
// real browser, displays the declared business answer (conflict) in the result
// paragraph after a save whose digest the Host answers with conflict. #8759
// observed the GENERATED screen; this observes the Studio renderer itself.
//
// Skipped unless TEI_PLAYWRIGHT_ROOT (a dir with node_modules/playwright-core)
// and TEI_TEST_BROWSER (a Chrome binary) are set: a missing browser must not
// read as a pass. The stub Wails bridge is not a Host and grants no authority;
// the observation is that the renderer renders the contract's answer.
func TestStudioRendererShowsTheDeclaredConflictInARealBrowser(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; the Studio renderer was not driven in a browser")
	}
	browser := os.Getenv("TEI_TEST_BROWSER")
	if browser == "" {
		t.Skip("TEI_TEST_BROWSER is unset; the Studio renderer was not driven in a browser")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	assets := filepath.Join(root, "cmd", "tei-studio", "assets")
	script := filepath.Join(root, "tools", "reference-studio-digest-dom", "studio_digest_dom.mjs")

	command := exec.Command("node", script, assets, browser, playwrightRoot, "8791")
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("the browser adapter failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	var observation struct {
		PageErrors                []string `json:"pageErrors"`
		ResultText                string   `json:"resultText"`
		DigestValue               string   `json:"digestValue"`
		ConflictShown             bool     `json:"conflictShown"`
		StaleKeyRefused           bool     `json:"staleKeyRefused"`
		StaleKeyResultText        string   `json:"staleKeyResultText"`
		ExecuteCallsAfterStaleKey int      `json:"executeCallsAfterStaleKey"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &observation); err != nil {
		t.Fatalf("the adapter did not answer with JSON: %v\n%s", err, stdout.String())
	}
	if len(observation.PageErrors) != 0 {
		t.Fatalf("the page raised script errors: %v", observation.PageErrors)
	}
	if observation.DigestValue == "" {
		t.Fatalf("the digest refresh did not reach the input: %+v", observation)
	}
	if !observation.ConflictShown || !strings.Contains(observation.ResultText, "conflict") {
		t.Fatalf("the renderer did not show the declared conflict: %+v", observation)
	}
	// B5 snapshot pin: a changed business key after the read is refused before
	// the Host execute is called, telling the caller to refetch.
	if !observation.StaleKeyRefused || !strings.Contains(observation.StaleKeyResultText, "再取得") {
		t.Fatalf("the renderer did not refuse the stale key before the Host: %+v", observation)
	}
	if observation.ExecuteCallsAfterStaleKey != 0 {
		t.Fatalf("the stale-key submit reached the Host execute %d time(s), want 0", observation.ExecuteCallsAfterStaleKey)
	}
	t.Logf("Studio renderer observed in a real browser: digest refreshed to %q, conflict shown %q; stale key refused before Host (%q)",
		observation.DigestValue, observation.ResultText, observation.StaleKeyResultText)
}
