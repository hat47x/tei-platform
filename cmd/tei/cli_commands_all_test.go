package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// TestAllCommandsCatalogCoversEveryDispatchWord checks the #6961 C3 document:
// every commanded word the binary dispatches is listed once, with its namespace
// and verb, and the advertised entries keep the v0 record's output contract.
func TestAllCommandsCatalogCoversEveryDispatchWord(t *testing.T) {
	catalog := commandCatalogAll()
	if catalog.SchemaVersion != "tei.cli.discovery/v1" || catalog.Scope != "all-dispatched-commands" ||
		catalog.SourceScope != "selected-read-only-commands" {
		t.Fatalf("unexpected v1 contract: %+v", catalog)
	}
	if len(catalog.Commands) != len(acceptedCommands) {
		t.Fatalf("v1 commands=%d dispatched=%d", len(catalog.Commands), len(acceptedCommands))
	}
	seen := map[string]bool{}
	for _, record := range catalog.Commands {
		if seen[record.Name] {
			t.Fatalf("duplicate v1 command %q", record.Name)
		}
		seen[record.Name] = true
		if record.Namespace == "" {
			t.Errorf("%s has no namespace", record.Name)
		}
		if record.Verb == "" && len(record.Subcommands) == 0 {
			t.Errorf("%s has no verb and no subcommands", record.Name)
		}
		if record.Output == "" {
			t.Errorf("%s has no output description", record.Name)
		}
	}
	for _, command := range acceptedCommands {
		if !seen[command] {
			t.Errorf("%q is dispatched but absent from commands -all", command)
		}
	}
	// Advertised top-level words keep the v0 record's output and required prose.
	for _, record := range commandCatalog().Commands {
		if strings.Contains(record.Name, " ") {
			continue
		}
		var entry cliAllCommandRecord
		ok := false
		for _, candidate := range catalog.Commands {
			if candidate.Name == record.Name {
				entry, ok = candidate, true
				break
			}
		}
		if !ok || !entry.Advertised {
			t.Fatalf("%s is advertised by tei commands but not marked advertised in v1", record.Name)
		}
		if entry.Output != record.Output || !sameStringSlice(entry.Required, record.Required) {
			t.Errorf("%s v1 output/required differs from v0", record.Name)
		}
	}
	// Nested command words are carried by the parent's subcommands.
	for _, record := range commandCatalog().Commands {
		if !strings.Contains(record.Name, " ") {
			continue
		}
		parent, sub := record.Name[:strings.IndexByte(record.Name, ' ')], record.Name[strings.IndexByte(record.Name, ' ')+1:]
		var found bool
		for _, candidate := range catalog.Commands {
			if candidate.Name != parent {
				continue
			}
			for _, name := range candidate.Subcommands {
				if name == sub {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("v1 parent %s does not carry subcommand %s", parent, sub)
		}
	}
}

// TestCommandsAllAtTheProcessBoundary runs the v1 document through the real
// binary and keeps the default v0 document unchanged.
func TestCommandsAllAtTheProcessBoundary(t *testing.T) {
	binary := sharedCLIBinary(t)
	run := func(args ...string) (string, string, int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("argv=%q: %v", args, err)
			}
			code = exit.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}

	stdout, stderr, code := run("commands", "-all")
	if code != 0 || stderr != "" {
		t.Fatalf("commands -all exit=%d stderr=%q", code, stderr)
	}
	var document cliAllCommandsCatalog
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("commands -all is not JSON: %v", err)
	}
	if len(document.Commands) != len(acceptedCommands) || document.Scope != "all-dispatched-commands" {
		t.Fatalf("commands -all document = %+v", document)
	}

	// The default document is still the read-only subset v0, byte for byte.
	legacy, _, code := run("commands")
	if code != 0 {
		t.Fatalf("commands exit=%d", code)
	}
	expected, err := json.MarshalIndent(commandCatalog(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(legacy) != strings.TrimSpace(string(expected)) {
		t.Fatalf("commands default output changed:\n%s", legacy)
	}

	for _, args := range [][]string{
		{"commands", "-all", "extra"},
		{"commands", "-all", "-h"},
	} {
		_, stderr, code := run(args...)
		if code != 2 || strings.TrimSpace(stderr) == "" {
			t.Fatalf("argv=%q exit=%d stderr=%q", args, code, stderr)
		}
	}
	stdout, stderr, code = run("commands", "-h")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "-all") {
		t.Fatalf("commands -h exit=%d stderr=%q stdout=%.120s", code, stderr, stdout)
	}
}
