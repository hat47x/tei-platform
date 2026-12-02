// This file checks that every subcommand the CLI dispatches can answer -h.
//
// Issue #6564 was a defect of this shape: "scenario とその5 action の -h /
// --help が動くようにする". A subcommand that does not answer -h performs its
// real work instead, or prints nothing, so a reader asking for the grammar
// gets a side effect. The existing help test (help_grammar_test.go) pins which
// flags each of four commands lists; it does not visit the other subcommands.
//
// Measured on main at 278adab61f: main.go dispatches 32 subcommands, and all 32
// answer `-h` with usage text and exit 0. So the repository is correct today and
// this check records the property rather than fixing a defect. That matters:
// the 28 commands the help test does not visit are held only by this check.
//
// The check builds and runs the CLI once, then asks each dispatched command for
// -h. It reads main.go for the command list, so a new `case "x":` is covered
// without editing this file.
//
// It does not judge the help text's content; help_grammar_test.go does that for
// the commands it names. This check only asks whether -h is answered at all.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
)

// subcommandCaseRe finds the dispatched subcommand names in main.go.
var subcommandCaseRe = regexp.MustCompile(`case\s+"([a-z0-9-]+)"`)

// dispatchedSubcommands returns the subcommand names main.go dispatches.
func dispatchedSubcommands(t *testing.T) []string {
	t.Helper()
	source, err := readMainGo()
	if err != nil {
		t.Fatal(err)
	}
	matches := subcommandCaseRe.FindAllStringSubmatch(source, -1)
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		names = append(names, match[1])
	}
	sort.Strings(names)
	return names
}

// readMainGo reads main.go from this package's directory.
func readMainGo() (string, error) {
	raw, err := os.ReadFile("main.go")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// buildProbeCLI builds the CLI once per test binary and returns its path. `go
// build -o <path>` appends ".exe" on Windows when <path> has no extension, so the
// name carries the suffix there; without it exec reports "file not found".
var probeCLIOnce sync.Once
var probeCLIPath string
var probeCLIErr error

func buildProbeCLI(t *testing.T) string {
	t.Helper()
	probeCLIOnce.Do(func() {
		name := "tei-probe"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		dir, err := os.MkdirTemp("", "tei-probe")
		if err != nil {
			probeCLIErr = err
			return
		}
		probeCLIPath = filepath.Join(dir, name)
		build := exec.Command("go", "build", "-o", probeCLIPath, ".")
		build.Dir = "."
		if out, err := build.CombinedOutput(); err != nil {
			probeCLIErr = fmt.Errorf("build failed: %w\n%s", err, out)
		}
	})
	if probeCLIErr != nil {
		t.Fatal(probeCLIErr)
	}
	return probeCLIPath
}

// TestEverySubcommandAnswersHelp builds the CLI and asks every dispatched
// subcommand for -h.
func TestEverySubcommandAnswersHelp(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	names := dispatchedSubcommands(t)
	if len(names) == 0 {
		t.Fatal("main.go dispatches no subcommands, so this check has no subject")
	}
	binary := buildProbeCLI(t)
	var failures []string
	for _, name := range names {
		run := exec.Command(binary, name, "-h")
		out, err := run.CombinedOutput()
		text := string(out)
		if err != nil {
			failures = append(failures, name+": -h did not exit 0: "+err.Error())
			continue
		}
		if !strings.Contains(strings.ToLower(text), "usage") {
			head := text
			if len(head) > 80 {
				head = head[:80]
			}
			failures = append(failures, name+": -h printed no usage text: "+strings.TrimSpace(head))
		}
	}
	if len(failures) > 0 {
		t.Fatalf("%d subcommand(s) do not answer -h; a reader asking for the "+
			"grammar must not get the command's real work:\n%s",
			len(failures), strings.Join(failures, "\n"))
	}
}

// The dispatch list must be readable, otherwise the check above would pass on an
// empty list.
func TestSubcommandListIsReadable(t *testing.T) {
	names := dispatchedSubcommands(t)
	if len(names) < 10 {
		t.Fatalf("main.go dispatches only %d subcommands (%v); the dispatch form "+
			"changed, so this check no longer finds them", len(names), names)
	}
}

// A help request recognises -h and --help in flag position only; a value that
// happens to be "-h" is not a request. This mirrors the existing test for the
// same rule so the two cannot drift apart in opposite directions.
func TestBothHelpSpellingsWork(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI")
	}
	binary := buildProbeCLI(t)
	for _, spelling := range []string{"-h", "--help"} {
		run := exec.Command(binary, "validate", spelling)
		out, err := run.CombinedOutput()
		if err != nil {
			t.Fatalf("validate %s failed: %v\n%s", spelling, err, out)
		}
		if !strings.Contains(strings.ToLower(string(out)), "usage") {
			t.Fatalf("validate %s printed no usage text: %s", spelling, out)
		}
	}
}
