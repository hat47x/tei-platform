package main

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// TestGeneratedCompletionScriptsHandleEqualsFlagValues pins `-flag=value` at
// the shell boundary: the value completes after the `=`, not as a flag word.
// The process-boundary case checks the shared query that every script delegates
// to for that position.
func TestGeneratedCompletionScriptsHandleEqualsFlagValues(t *testing.T) {
	for shell, want := range map[string]string{
		"bash":       `"$cur" == -*=*`,
		"zsh":        `"${words[CURRENT]}" == -*=*`,
		"fish":       `string match -q -- '-*=' $current`,
		"powershell": `$wordToComplete -like '-*='`,
	} {
		script, err := completionScript(shell)
		if err != nil {
			t.Fatalf("completionScript(%q): %v", shell, err)
		}
		if !strings.Contains(script, want) {
			t.Errorf("%s script has no `-flag=value` fallback (%q)", shell, want)
		}
	}

	binary := sharedCLIBinary(t)
	cmd := exec.Command(binary, "completion", "-complete", "-format=j", "--", "view")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("completion query: %v", err)
		}
		code = exit.ExitCode()
	}
	if code != 0 {
		t.Fatalf("completion query exit=%d stderr=%q", code, stderr.String())
	}
	got := strings.Fields(strings.TrimSpace(stdout.String()))
	if len(got) != 1 || got[0] != "-format=json" {
		t.Fatalf("`-format=j` candidates = %v, want [-format=json]", got)
	}
}
