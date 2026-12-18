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

// #8509 PR-2: the accepted-flag table is the one source of which flags a
// command reads, and a command it does not describe accepts no flag. Before
// this change a missing row meant "skip the check", so 58 shared-FlagSet
// commands silently dropped a recognized but unrelated flag.
//
// Every expectation below is derived from the two tables the dispatcher already
// owns. No command names are hand written.

// candidateUnrelatedFlags are flags the shared FlagSet defines for some other
// command. One is chosen per command: the first one its row does not accept.
var candidateUnrelatedFlags = []string{"catalog-limit", "signature", "trusted-key", "revocations", "reason", "strategy"}

func unrelatedFlagFor(command string) (string, bool) {
	allowed := map[string]bool{}
	for _, name := range selectedReadOnlyFlagAllowlist[command] {
		allowed[name] = true
	}
	for _, candidate := range candidateUnrelatedFlags {
		if !allowed[candidate] {
			return candidate, true
		}
	}
	return "", false
}

// The ratchet: every command the dispatcher handles through the shared FlagSet
// has an accepted-flag row. The missing list may only shrink, so a command added
// later without a row fails here rather than quietly accepting every flag.
func TestEveryDispatchFlagListHasAnAcceptedFlagRow(t *testing.T) {
	var missing []string
	for command := range sharedFlagNamesForDispatch {
		if _, ok := selectedReadOnlyFlagAllowlist[command]; !ok {
			missing = append(missing, command)
		}
	}
	sort.Strings(missing)
	if len(missing) != 0 {
		t.Fatalf("commands the dispatcher handles but the accepted-flag table does not describe: %v", missing)
	}
}

// A command outside the table refuses any flag the caller set, and names it.
func TestACommandWithoutAnAcceptedRowRefusesEveryFlag(t *testing.T) {
	fs := flag.NewFlagSet("no-such-command", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	for _, name := range candidateUnrelatedFlags {
		fs.String(name, "", "")
	}
	if err := fs.Parse([]string{"-catalog-limit", "1"}); err != nil {
		t.Fatal(err)
	}
	err := validateSelectedReadOnlyFlags(fs, "no-such-command")
	if err == nil || !strings.Contains(err.Error(), "-catalog-limit") {
		t.Fatalf("a command without a row must refuse a set flag and name it, got %v", err)
	}
	// Omitting every flag keeps the command's default behaviour: the refusal is
	// about an explicit claim, not about the command existing in the table.
	empty := flag.NewFlagSet("no-such-command", flag.ContinueOnError)
	empty.SetOutput(io.Discard)
	if err := empty.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if err := validateSelectedReadOnlyFlags(empty, "no-such-command"); err != nil {
		t.Fatalf("no flag set must not be refused: %v", err)
	}
}

// The process boundary: every command the dispatcher handles refuses the flag
// chosen above with exit 2 and puts the flag name in the answer. A command that
// parses its own FlagSet answers with the flag package's own message; the
// contract checked here is the same one in both cases: refused, named, exit 2.
func TestDispatchCommandsRefuseAnUnrelatedFlagAtTheProcessBoundary(t *testing.T) {
	binary := sharedCLIBinary(t)

	commands := make([]string, 0, len(sharedFlagNamesForDispatch))
	for command := range sharedFlagNamesForDispatch {
		commands = append(commands, command)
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

// The rows must not be too narrow: a flag that is deliberately universal in the
// table (-workspace) is never refused by a command that shares the FlagSet. A
// command may fail for its own missing input, so only the flag refusal is
// asserted here.
func TestWorkspaceIsNotRefusedByAnyDispatchCommand(t *testing.T) {
	binary := sharedCLIBinary(t)
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: flag_rows\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n")

	commands := make([]string, 0, len(sharedFlagNamesForDispatch))
	for command := range sharedFlagNamesForDispatch {
		commands = append(commands, command)
	}
	sort.Strings(commands)

	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			cmd := exec.Command(binary, command, "-workspace", root)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			_ = cmd.Run()
			combined := stdout.String() + stderr.String()
			if strings.Contains(combined, "does not accept -workspace") {
				t.Fatalf("%s refuses -workspace although every row lists it: %q", command, combined)
			}
		})
	}
}
