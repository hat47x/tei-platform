package main

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// runScenarioProcess runs the real CLI so the help is observed at the
// argv/exit boundary, the way `scenario verify -h` used to answer
// "flag: help requested" on stderr with exit 1.
func runScenarioProcess(t *testing.T, argv ...string) (int, []byte, []byte) {
	t.Helper()
	binary := sharedCLIBinary(t)
	cmd := exec.Command(binary, append([]string{"scenario"}, argv...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("scenario %v: %v", argv, err)
		}
		code = exit.ExitCode()
	}
	return code, stdout.Bytes(), stderr.Bytes()
}

// Every other CLI command answers -h by printing its own flags on stdout with
// exit 0. `scenario` did not: the command-level -h reached the action switch
// and each action's -h reached the flag package, whose help was discarded
// (#6564). This pins both levels.
func TestScenarioHelpNamesTheActionsAndTheirFlags(t *testing.T) {
	for _, word := range []string{"-h", "--help", "-help"} {
		t.Run(word, func(t *testing.T) {
			code, stdout, stderr := runScenarioProcess(t, word)
			if code != 0 {
				t.Fatalf("%s exited %d, want 0 (stderr=%s)", word, code, stderr)
			}
			if len(stderr) > 0 {
				t.Fatalf("%s wrote stderr: %s", word, stderr)
			}
			help := string(stdout)
			if !strings.HasPrefix(help, "usage: tei scenario") {
				t.Fatalf("%s did not print usage first: %s", word, help)
			}
			// All five actions, and the flag table that says which action reads
			// which flag: the flag list alone cannot tell a caller that
			// -scenario-md is translate's or -plan is check's.
			for _, action := range scenarioActions {
				if !strings.Contains(help, action) {
					t.Errorf("%s does not name action %s", word, action)
				}
			}
			for _, flag := range []string{"-scenario-md", "-workspace", "-plan", "-step", "-fixture-sha256"} {
				if !strings.Contains(help, flag) {
					t.Errorf("%s does not name flag %s", word, flag)
				}
			}
			if !strings.Contains(help, "translate\t-scenario-md -scenario-id -workspace") {
				t.Errorf("%s does not pair translate with its flags: %s", word, help)
			}
		})
	}
}

// An action's own -h prints that action's usage and says what it reads.
func TestScenarioActionHelpNamesWhatTheActionReads(t *testing.T) {
	for _, tc := range []struct {
		action string
		reads  string
	}{
		{"verify", "-scenario -workspace"},
		{"translate", "-scenario-md -scenario-id -workspace"},
		{"run", "-step"},
		{"check", "-plan"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			code, stdout, stderr := runScenarioProcess(t, tc.action, "-h")
			if code != 0 {
				t.Fatalf("scenario %s -h exited %d, want 0 (stderr=%s)", tc.action, code, stderr)
			}
			help := string(stdout)
			if !strings.Contains(help, "usage: tei scenario "+tc.action) {
				t.Fatalf("help does not name the action: %s", help)
			}
			if !strings.Contains(help, "reads: ") || !strings.Contains(help, tc.reads) {
				t.Fatalf("help does not say %s reads %s: %s", tc.action, tc.reads, help)
			}
			if strings.Contains(string(stderr), "flag: help requested") {
				t.Fatalf("help still falls through to the flag package: %s", stderr)
			}
		})
	}
}

// The refusals that must not change: a run still fails, and both failures still
// name the actions so a caller can recover without the source.
func TestScenarioRefusalsStillNameTheActions(t *testing.T) {
	code, stdout, stderr := runScenarioProcess(t)
	if code == 0 {
		t.Fatal("scenario with no action succeeded")
	}
	if !strings.Contains(string(stderr), "scenario requires") {
		t.Fatalf("no-action failure does not name the actions: %s", stderr)
	}
	for _, action := range scenarioActions {
		if !strings.Contains(string(stderr), action) {
			t.Errorf("no-action failure omits %s", action)
		}
	}
	if len(stdout) > 0 {
		t.Fatalf("a failing scenario wrote stdout: %s", stdout)
	}

	code, _, stderr = runScenarioProcess(t, "bogus")
	if code == 0 {
		t.Fatal("an unknown scenario action succeeded")
	}
	if !strings.Contains(string(stderr), "unsupported scenario action") {
		t.Fatalf("unknown-action failure does not say so: %s", stderr)
	}
	for _, action := range scenarioActions {
		if !strings.Contains(string(stderr), action) {
			t.Errorf("unknown-action failure omits %s", action)
		}
	}
}

// isScenarioHelp is the predicate the dispatch relies on; a word that merely
// starts with a dash must not be mistaken for help.
func TestIsScenarioHelpRecognisesOnlyTheHelpWords(t *testing.T) {
	for _, word := range []string{"-h", "--help", "-help"} {
		if !isScenarioHelp([]string{word}) {
			t.Errorf("%s is not recognised as help", word)
		}
	}
	for _, word := range []string{"-scenario", "verify", "-h=no", "--helpx"} {
		if isScenarioHelp([]string{word}) {
			t.Errorf("%s is wrongly recognised as help", word)
		}
	}
	if isScenarioHelp(nil) {
		t.Error("an empty argument list is not a help request")
	}
}
