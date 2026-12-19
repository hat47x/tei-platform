package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

var advertisedFlagPattern = regexp.MustCompile(`(?:^|[\s(])-([a-z][a-z-]*)`)

// advertisedFlags extracts the flag names that `tei commands` advertises for
// one command, from both Required and Optional.
func advertisedFlags(record cliCommandRecord) []string {
	seen := map[string]bool{}
	for _, text := range append(append([]string{}, record.Required...), record.Optional...) {
		for _, match := range advertisedFlagPattern.FindAllStringSubmatch(text, -1) {
			seen[match[1]] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// #2332: what `tei commands` advertises and what the command accepts are one
// set. A flag removed from the implementation or from the catalog fails here.
func TestCommandCatalogFlagsMatchAcceptedFlags(t *testing.T) {
	for _, record := range commandCatalog().Commands {
		if record.Name == "model catalog" || record.Name == "model locate" ||
			record.Name == "model overview" || record.Name == "model document-draft" ||
			record.Name == "model document-reconcile" || record.Name == "model search" ||
			record.Name == "three-element" ||
			record.Name == "operations-timeline" ||
			record.Name == "deployment-status" ||
			record.Name == "artifact-status" ||
			record.Name == "plugin-lock-status" ||
			record.Name == "settings-status" ||
			record.Name == "source-status" ||
			record.Name == "lifecycle-status" ||
			record.Name == "business-procedure" ||
			record.Name == "ael" {
			continue // parses its own arguments, not the shared FlagSet
		}
		allowed, ok := selectedReadOnlyFlagAllowlist[record.Name]
		if !ok {
			t.Errorf("%s is advertised but has no accepted-flag list", record.Name)
			continue
		}
		want := append([]string{}, allowed...)
		sort.Strings(want)
		got := advertisedFlags(record)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: advertised flags %v differ from accepted flags %v", record.Name, got, want)
		}
	}
	advertised := map[string]bool{}
	for _, record := range commandCatalog().Commands {
		advertised[record.Name] = true
	}
	// #8509: `tei commands` is a narrower discovery surface than the commands
	// the shared FlagSet dispatches, so a row may also describe a command the
	// dispatcher handles (its `-h` list is the same set). A row for a command
	// that is neither advertised nor dispatched is stale.
	dispatched := map[string]bool{}
	for name := range sharedFlagNamesForDispatch {
		dispatched[name] = true
	}
	for name := range selectedReadOnlyFlagAllowlist {
		if advertised[name] || dispatched[name] {
			continue
		}
		if !dispatcherHandlesCommand(name) {
			t.Errorf("%s accepts a flag list but is neither advertised nor dispatched", name)
		}
	}
}

// dispatcherHandlesCommand reports whether main.go has an `if command == "name"`
// dispatch guard for the name. db-introspect is dispatched that way but is absent
// from sharedFlagNamesForDispatch, whose -h derivation does not reach it.
func dispatcherHandlesCommand(name string) bool {
	data, err := os.ReadFile("main.go")
	if err != nil {
		return false
	}
	return strings.Contains(string(data), `command == "`+name+`"`)
}

func TestAdvertisedCommandsRejectUnrelatedFlags(t *testing.T) {
	seeded := []string{"reason", "run-id", "strategy", "expected-revision", "catalog-limit"}
	for command, allowed := range selectedReadOnlyFlagAllowlist {
		t.Run(command, func(t *testing.T) {
			for _, bad := range seeded {
				if slices.Contains(allowed, bad) {
					continue
				}
				fs := flag.NewFlagSet(command, flag.ContinueOnError)
				fs.SetOutput(io.Discard)
				for _, name := range append(append([]string{}, allowed...), bad) {
					fs.String(name, "", "")
				}
				if err := fs.Parse([]string{"-" + bad, "x"}); err != nil {
					t.Fatal(err)
				}
				if err := validateSelectedReadOnlyFlags(fs, command); err == nil ||
					!strings.Contains(err.Error(), "-"+bad) {
					t.Fatalf("%s silently accepted -%s: %v", command, bad, err)
				}
			}
		})
	}
}

func TestAdvertisedCommandsRejectUnrelatedFlagsAtProcessBoundary(t *testing.T) {
	binary := sharedCLIBinary(t)
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: cli_flags\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n")

	run := func(args ...string) (int, string, string) {
		t.Helper()
		cmd := exec.Command(binary, args...)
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
		return code, stdout.String(), stderr.String()
	}

	for _, args := range [][]string{
		{"validate", "-workspace", root, "-expected-fingerprint", "x"},
		{"world", "-workspace", root, "-expected-fingerprint", "x"},
	} {
		code, stdout, stderr := run(args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, args[0]+" does not accept -") {
			t.Errorf("argv=%q exit=%d stdout=%q stderr=%q: unrelated flag was not rejected", args, code, stdout, stderr)
		}
	}
	// #2354: the result envelope commands reject unrelated flags with one
	// machine-readable INVALID_ARGUMENT envelope on stdout instead of stderr.
	// `world` is not one of them: it keeps its bare ir.World write and the
	// stderr rejection above.
	for _, args := range [][]string{
		{"requirements", "-workspace", root, "-limit", "1"},
		{"plugin-lock", "-workspace", root, "-scope", "x"},
		{"workspace-files", "-workspace", root, "-subject-kind", "x"},
		{"source-index", "-workspace", root, "-environment", "x"},
		{"knowledge-context", "-workspace", root, "-environment", "x"},
		{"knowledge-qualify", "-workspace", root, "-environment", "x"},
		{"knowledge-review-plan", "-workspace", root, "-environment", "x"},
		{"knowledge-review-handoff", "-workspace", root, "-environment", "x"},
		{"knowledge-review-disclose", "-workspace", root, "-environment", "x"},
		{"knowledge-data-design-candidate-review", "-workspace", root, "-environment", "x"},
	} {
		code, stdout, stderr := run(args...)
		var envelope cliResultEnvelope
		if code != 2 || stderr != "" || json.Unmarshal([]byte(stdout), &envelope) != nil ||
			envelope.OK || envelope.Error == nil ||
			envelope.Error.Code != "INVALID_ARGUMENT" ||
			!strings.Contains(envelope.Error.Message, args[0]+" does not accept -") {
			t.Errorf("argv=%q exit=%d stdout=%q stderr=%q: unrelated flag was not rejected as an envelope", args, code, stdout, stderr)
		}
	}
	// Advertised flags keep working.
	if code, stdout, stderr := run("validate", "-workspace", root); code != 0 || stdout != "ok\n" || stderr != "" {
		t.Errorf("validate -workspace: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, _, stderr := run("workspace-files", "-workspace", root); code != 0 || stderr != "" {
		t.Errorf("workspace-files -workspace: exit=%d stderr=%q", code, stderr)
	}
}
