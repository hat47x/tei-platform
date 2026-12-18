package main

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// TestNamespaceAliasTableIsUnambiguous pins the projection: every alias names
// one accepted command, its first word is a declared namespace that is not
// itself a dispatched command, and no two aliases share the same words.
func TestNamespaceAliasTableIsUnambiguous(t *testing.T) {
	if len(cliNamespaceAliases) < 20 {
		t.Fatalf("only %d namespace aliases; the table looks empty", len(cliNamespaceAliases))
	}
	seen := map[string]bool{}
	countsByName := map[string]int{}
	for _, alias := range cliNamespaceAliases {
		key := strings.Join(alias.Words, " ")
		if seen[key] {
			t.Errorf("duplicate alias %q", key)
		}
		seen[key] = true
		if len(alias.Words) < 2 {
			t.Errorf("alias %q has only one word", key)
		}
		if !isAcceptedCommand(alias.Command) {
			t.Errorf("alias %q dispatches unknown command %q", key, alias.Command)
		}
		if isAcceptedCommand(alias.Words[0]) {
			t.Errorf("alias %q starts with dispatched command %q", key, alias.Words[0])
		}
		if _, ok := namespaceID(alias.Words[0]); !ok {
			t.Errorf("alias %q starts with undeclared namespace %q", key, alias.Words[0])
		}
		countsByName[alias.Words[0]]++
	}
	// Every namespace that can carry a spelling is reachable by spelling it.
	for _, namespace := range cliCommandNamespaces {
		if aliasExcludedNamespaces[namespace.ID] {
			continue
		}
		if countsByName[namespace.ID] == 0 {
			t.Errorf("namespace %q has no accepted namespaced spelling", namespace.ID)
		}
	}
}

// TestNamespaceAliasResolution checks the function the dispatcher calls,
// including the longest-spelling-first order.
func TestNamespaceAliasResolution(t *testing.T) {
	for _, alias := range cliNamespaceAliases {
		command, rest, ok := resolveNamespaceAlias(append(alias.Words, "-h"))
		if !ok || command != alias.Command || len(rest) != 1 || rest[0] != "-h" {
			t.Errorf("alias %q resolved to %q rest=%v ok=%v", strings.Join(alias.Words, " "), command, rest, ok)
		}
	}
	// `plugin lock` and `plugin lock status` are different commands; the
	// longer spelling must win when both are prefixes of argv.
	command, rest, ok := resolveNamespaceAlias([]string{"plugin", "lock", "status", "-h"})
	if !ok || command != "plugin-lock-status" || len(rest) != 1 || rest[0] != "-h" {
		t.Fatalf("longest alias lost: command=%q rest=%v ok=%v", command, rest, ok)
	}
	command, rest, ok = resolveNamespaceAlias([]string{"plugin", "lock", "-h"})
	if !ok || command != "plugin-lock" || len(rest) != 1 || rest[0] != "-h" {
		t.Fatalf("short alias lost: command=%q rest=%v ok=%v", command, rest, ok)
	}
	// Flat canonical names are not aliases: dispatch already owns them.
	for _, flat := range []string{"validate", "plugin-lock", "model", "model catalog", "three-element"} {
		if _, _, ok := resolveNamespaceAlias(strings.Split(flat, " ")); ok {
			t.Errorf("flat command %q was treated as a namespace alias", flat)
		}
	}
	if _, _, ok := resolveNamespaceAlias([]string{"plugin", "no-such-verb"}); ok {
		t.Error("an unknown verb resolved to a command")
	}
}

// TestNamespaceAliasAtTheProcessBoundary compares the namespaced spelling with
// the canonical one through the real binary: same stdout and same exit code.
func TestNamespaceAliasAtTheProcessBoundary(t *testing.T) {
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
	for _, tc := range []struct {
		alias []string
		flat  string
		name  string
	}{
		{alias: []string{"plugin", "lock", "-h"}, flat: "plugin-lock", name: "plugin lock"},
		{alias: []string{"plugin", "package", "verify", "-h"}, flat: "plugin-package-verify", name: "plugin package verify"},
		{alias: []string{"database", "introspect", "-h"}, flat: "db-introspect", name: "database introspect"},
		{alias: []string{"rule", "validate", "-h"}, flat: "validate", name: "rule validate"},
		{alias: []string{"deployment", "status", "-h"}, flat: "deployment-status", name: "deployment status"},
	} {
		aliasOut, aliasErr, aliasCode := run(tc.alias...)
		flatOut, flatErr, flatCode := run(tc.flat, "-h")
		if aliasCode != 0 || flatCode != 0 || aliasErr != "" || flatErr != "" {
			t.Fatalf("%s: alias exit=%d flat exit=%d stderr=%q/%q", tc.name, aliasCode, flatCode, aliasErr, flatErr)
		}
		if aliasOut != flatOut {
			t.Errorf("%s: namespaced help differs from %q:\nalias=%q\nflat =%q", tc.name, tc.flat, aliasOut, flatOut)
		}
	}
	// The namespaced spelling carries flags through to the canonical grammar.
	stdout, stderr, code := run("rule", "validate", "-h", "-workspace")
	if code != 0 || stderr != "" {
		t.Fatalf("alias with flags exit=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "-workspace") {
		t.Fatalf("alias help lost the canonical flags:\n%s", stdout)
	}
	// An unknown verb stays an unknown command, not a silent success, and the
	// diagnostic names the namespaced attempt rather than only "plugin".
	_, stderr, code = run("plugin", "no-such-verb")
	if code != 2 || !strings.Contains(stderr, `unknown command "plugin no-such-verb"`) {
		t.Fatalf("unknown alias exit=%d stderr=%q", code, stderr)
	}
	// A bare namespace with -h is the namespace's help.
	namespaceHelp, namespaceErr, namespaceCode := run("plugin", "-h")
	if namespaceCode != 0 || namespaceErr != "" {
		t.Fatalf("plugin -h exit=%d stderr=%q", namespaceCode, namespaceErr)
	}
	helpPlugin, helpErr, helpCode := run("help", "plugin")
	if helpCode != 0 || helpErr != "" || namespaceHelp != helpPlugin {
		t.Fatalf("plugin -h differs from help plugin:\n-h=%q\nhelp=%q", namespaceHelp, helpPlugin)
	}
}

// TestNamespaceAliasAppearsInNamespaceHelp checks that `tei help <namespace>`
// teaches the spelling it accepts.
func TestNamespaceAliasAppearsInNamespaceHelp(t *testing.T) {
	plugin, ok := namespaceID("plugin")
	if !ok {
		t.Fatal("plugin namespace is missing")
	}
	text := namespaceHelpText(plugin)
	if !strings.Contains(text, "alias: plugin lock") {
		t.Fatalf("namespace help does not show the alias:\n%s", text)
	}
}
