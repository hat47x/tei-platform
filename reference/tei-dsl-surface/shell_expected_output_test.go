package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Shell's descriptive answers for one source are fixed as a checked-in
// expected text: the same script a user can run with `-script` is read here and
// its output compared line by line. The file was written from the declarations
// in fixtures/concepts.demo.dsl and the documented view formats (and the
// fixture must be updated together with it), so a view that silently changes
// shape fails in this suite.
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
