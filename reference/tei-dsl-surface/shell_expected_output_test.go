package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Shell's descriptive answers for one source are fixed as a checked-in
// expected text: the same script a user can run with `-script` is read here.
// The output is compared line by line against declared source facts and formats.
// The expected file and fixture must be updated together, so a silently
// changed view shape fails in this suite.
func TestShellObservationsMatchTheExpectedOutput(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "concepts.demo.dsl"))
	script, err := os.ReadFile(filepath.Join("fixtures", "concepts.script"))
	if err != nil {
		t.Fatalf("read script: %v", err)
	}
	expected, err := os.ReadFile(filepath.Join("fixtures", "expected.concepts.shell.txt"))
	if err != nil {
		t.Fatalf("read expected: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	code, err := sh.RunScript(string(script))
	if err != nil || code != ShellOK {
		t.Fatalf("script: code=%d err=%v\n%s", code, err, out.String())
	}
	normalize := func(s string) string {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		return strings.TrimSpace(s)
	}
	got, want := normalize(out.String()), normalize(string(expected))
	if got != want {
		t.Fatalf("shell observations differ:\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}
