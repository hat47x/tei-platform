package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"tei/internal/cliops"
)

// TestEveryEmittedErrorCodeHasAnExitRule is the cross-command gate for the
// shared exit-code policy: every `Code:` literal the CLI writes into a failure
// envelope or a diagnostic answer must be classified in cliops.ExitRules. A
// command that adds a new code without a rule makes its answer fall back to the
// unclassified default (2), which is not what a caller branches on.
//
// The gate reads the package source, not the exit table: a table that lists a
// code nobody emits is harmless, while an emitted code missing from the table is
// the drift this catches.
func TestEveryEmittedErrorCodeHasAnExitRule(t *testing.T) {
	rules := map[string]bool{}
	for _, rule := range cliops.ExitRules {
		rules[rule.Code] = true
	}
	sourceFiles, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	emitted := map[string]bool{}
	literal := regexp.MustCompile(`Code:\s*"([A-Z0-9_]+)"`)
	// A command that reports through a local `failXxx(out, "CODE", ...)` helper
	// states the same code without a `Code:` literal; both spellings are the
	// answer a caller branches on, so both are collected.
	helper := regexp.MustCompile(`fail[A-Za-z]+\(out, "([A-Z0-9_]+)"`)
	for _, path := range sourceFiles {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range literal.FindAllStringSubmatch(string(text), -1) {
			emitted[match[1]] = true
		}
		for _, match := range helper.FindAllStringSubmatch(string(text), -1) {
			emitted[match[1]] = true
		}
	}
	var missing []string
	for code := range emitted {
		if !rules[code] {
			missing = append(missing, code)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("CLI emits codes with no cliops.ExitRules row: %v", missing)
	}
}
