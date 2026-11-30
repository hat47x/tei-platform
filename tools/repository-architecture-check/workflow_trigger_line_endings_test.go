// This file pins the line-ending tolerance of the workflow parser.
//
// parseWorkflowTriggers finds `on:` and the indentation by exact text. Before
// this fix it compared `line == "on:"`, so a CRLF checkout (Windows with
// autocrlf, or a file written through an editor) parsed as "no on: block" and
// every `paths` check that reads it skipped the workflow without failing:
// TestWorkflowsListEveryPackageTheyTest treated the workflow as having no
// filter, and the two required-name checks reported nothing. A check that
// silently skips its subject cannot keep a rule true, and the failure is
// invisible on Linux CI, where the checkout is LF.
//
// The parser now normalizes CRLF itself, so a caller cannot forget.
package architecturecheck

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWorkflowTriggersParseTheSameWithCRLF pins that a CRLF workflow yields the
// same triggers and paths as its LF form.
func TestWorkflowTriggersParseTheSameWithCRLF(t *testing.T) {
	const lf = `name: synthetic
on:
  pull_request:
    paths:
      - 'cmd/tei/**'
      - 'reference/workspace/**'
jobs:
  j:
    runs-on: ubuntu-24.04
    steps:
      - run: echo ok
`
	crlf := ""
	for _, r := range lf {
		if r == '\n' {
			crlf += "\r\n"
			continue
		}
		crlf += string(r)
	}

	lfTriggers, err := parseWorkflowTriggers(lf)
	if err != nil {
		t.Fatalf("LF form did not parse: %v", err)
	}
	if len(lfTriggers) != 1 {
		t.Fatalf("LF form has %d triggers, want 1", len(lfTriggers))
	}
	// parseWorkflowTriggers keeps the YAML quoting: the paths check strips it
	// when matching, so the parser's output is compared as written.
	if want := []string{"'cmd/tei/**'", "'reference/workspace/**'"}; !equalStringSlices(lfTriggers[0].paths, want) {
		t.Fatalf("LF paths = %v, want %v", lfTriggers[0].paths, want)
	}

	crlfTriggers, err := parseWorkflowTriggers(crlf)
	if err != nil {
		t.Fatalf("CRLF form did not parse: %v", err)
	}
	if len(crlfTriggers) != len(lfTriggers) || crlfTriggers[0].event != lfTriggers[0].event {
		t.Fatalf("CRLF triggers = %v, want the LF ones %v", crlfTriggers, lfTriggers)
	}
	if !equalStringSlices(crlfTriggers[0].paths, lfTriggers[0].paths) {
		t.Fatalf("CRLF paths = %v, want %v", crlfTriggers[0].paths, lfTriggers[0].paths)
	}
}

// A CRLF workflow must not make the package check pass by skipping it: before
// the fix, no trigger was read and no violation could be reported.
func TestAPackageCheckSeesTheTriggersInACRLFWorkflow(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\r\non:\r\n  pull_request:\r\n    paths:\r\n      - 'cmd/tei/a.go'\r\n"+
			"jobs:\r\n  j:\r\n    runs-on: ubuntu-24.04\r\n    steps:\r\n"+
			"      - run: go test ./internal/other\r\n")
	mustWrite("cmd/tei/a.go", "package main\n")
	mustWrite("internal/other/other.go", "package other\n")

	// The workflow tests ./internal/other but paths name only cmd/tei/a.go, so
	// the CRLF form must report the violation instead of skipping the workflow.
	violations, _, err := checkWorkflowPaths(root)
	if err != nil {
		t.Fatalf("checkWorkflowPaths failed: %v", err)
	}
	if len(violations) == 0 {
		t.Fatalf("a CRLF workflow was skipped: no violation reported for ./internal/other")
	}
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
