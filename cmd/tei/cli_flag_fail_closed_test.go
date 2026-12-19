package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os/exec"
	"sort"
	"strings"
	"testing"
)

// #8509 PR-2 (owner option A): the -h list (sharedFlagNamesForDispatch) is the
// authority for which flags a command accepts, the accepted-flag table carries
// the same set, and a command the table does not describe refuses any flag the
// caller set. Expected values below are derived from those two tables; no
// command names and no flag lists are hand written.

// init is the one dispatched command that parses its own FlagSet before the
// shared one exists, so it never reaches the shared check and must not carry a
// shared-flag row. Its help and arguments have their own contract.
const initCommand = "init"

var failClosedCandidates = []string{"catalog-limit", "signature", "trusted-key", "revocations", "reason", "strategy"}

func unrelatedFlagFor(command string) (string, bool) {
	allowed := map[string]bool{}
	for _, name := range selectedReadOnlyFlagAllowlist[command] {
		allowed[name] = true
	}
	for _, candidate := range failClosedCandidates {
		if !allowed[candidate] {
			return candidate, true
		}
	}
	return "", false
}

// The ratchet: every command the shared FlagSet dispatches has a row, so "no
// row means skip" cannot come back. The missing list may only shrink.
func TestEveryDispatchedCommandHasAnAcceptedRow(t *testing.T) {
	var missing []string
	for command := range sharedFlagNamesForDispatch {
		if command == initCommand {
			continue
		}
		if _, ok := selectedReadOnlyFlagAllowlist[command]; !ok {
			missing = append(missing, command)
		}
	}
	sort.Strings(missing)
	if len(missing) != 0 {
		t.Fatalf("dispatched commands with no accepted-flag row: %v", missing)
	}
}

// A command outside the table refuses a set flag and names it; omitting every
// flag keeps its default behaviour.
func TestACommandWithoutAnAcceptedRowRefusesEveryFlag(t *testing.T) {
	fs := flag.NewFlagSet("no-such-command", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for _, name := range failClosedCandidates {
		fs.String(name, "", "")
	}
	if err := fs.Parse([]string{"-catalog-limit", "1"}); err != nil {
		t.Fatal(err)
	}
	if err := validateSelectedReadOnlyFlags(fs, "no-such-command"); err == nil ||
		!strings.Contains(err.Error(), "-catalog-limit") {
		t.Fatalf("a command without a row must refuse a set flag and name it, got %v", err)
	}
	empty := flag.NewFlagSet("no-such-command", flag.ContinueOnError)
	empty.SetOutput(io.Discard)
	if err := empty.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if err := validateSelectedReadOnlyFlags(empty, "no-such-command"); err != nil {
		t.Fatalf("no flag set must not be refused: %v", err)
	}
}

// The process boundary: every row-bearing dispatched command refuses a
// recognized flag its row does not accept, with exit 2 and the flag named.
func TestDispatchedCommandsRefuseAnUnrelatedFlag(t *testing.T) {
	binary := sharedCLIBinary(t)
	commands := make([]string, 0, len(selectedReadOnlyFlagAllowlist))
	for command := range selectedReadOnlyFlagAllowlist {
		if _, ok := sharedFlagNamesForDispatch[command]; ok {
			commands = append(commands, command)
		}
	}
	sort.Strings(commands)
	for _, command := range commands {
		bad, ok := unrelatedFlagFor(command)
		if !ok {
			continue
		}
		t.Run(command, func(t *testing.T) {
			cmd := exec.Command(binary, command, "-"+bad, "x")
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			code := 0
			if err := cmd.Run(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatalf("CLI execution: %v", err)
				}
				code = exit.ExitCode()
			}
			if code != 2 {
				t.Fatalf("%s accepted -%s: exit=%d stdout=%q stderr=%q", command, bad, code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stdout.String()+stderr.String(), "-"+bad) {
				t.Fatalf("%s refused without naming -%s: stdout=%q stderr=%q", command, bad, stdout.String(), stderr.String())
			}
		})
	}
}

// db-introspect is dispatched through the shared FlagSet but is absent from the
// -h derivation; its row must still carry the flags the product path passes.
func TestDBIntrospectRowCarriesItsProductFlags(t *testing.T) {
	allowed := map[string]bool{}
	for _, name := range selectedReadOnlyFlagAllowlist["db-introspect"] {
		allowed[name] = true
	}
	for _, want := range []string{"database", "dsn", "observed", "provider", "semantic", "semantic-source", "snapshot-out"} {
		if !allowed[want] {
			t.Fatalf("db-introspect row does not accept -%s: %v", want, selectedReadOnlyFlagAllowlist["db-introspect"])
		}
	}
}
