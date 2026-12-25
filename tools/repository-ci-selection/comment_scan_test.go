package main

import (
	"strings"
	"testing"
)

// A commented-out command is prose, not a selection: the scan strips full-line
// comments before it reads -run expressions.
func TestCommentedRunIsNotASelection(t *testing.T) {
	body := strings.Join([]string{
		"          set -euo pipefail",
		"          # disabled: go test -run '^TestOld$' ./pkg",
		"          # BEGIN generated: ci-selection run \"^TestNew$\"",
		"          go test -run '^TestNew$' ./pkg",
		"          # END generated: ci-selection run \"^TestNew$\"",
	}, "\n")
	stripped := stripCommentLines(body)
	if strings.Contains(stripped, "-run '^TestOld$'") {
		t.Fatalf("a commented -run survived the strip:\n%s", stripped)
	}
	if !strings.Contains(stripped, "# BEGIN generated: ci-selection run") ||
		!strings.Contains(stripped, "# END generated: ci-selection run") {
		t.Fatalf("the generated markers were stripped along with the comments:\n%s", stripped)
	}
	if !strings.Contains(stripped, "-run '^TestNew$'") {
		t.Fatalf("a real selection was stripped:\n%s", stripped)
	}
}
