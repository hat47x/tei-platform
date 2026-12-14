package architecturecheck

import (
	"reflect"
	"testing"
)

// TestACRLFWorkflowIsReadLikeItsLFForm fixes the silent hole this session
// measured: a workflow checked out with CRLF produced only a handful of
// go-test targets, because the continuation join looks for a trailing
// backslash and the "\r" after it defeated the match. Packages written on their
// own continuation line dropped out of the scan, so the path check reported
// nothing about most of the workflow.
//
// The expectation is written from the workflow text, not from the parser's
// answers: the same commands must yield the same target list in both forms.
func TestACRLFWorkflowIsReadLikeItsLFForm(t *testing.T) {
	const lf = "on:\n" +
		"  pull_request:\n" +
		"    paths:\n" +
		"      - 'internal/saveunit/**'\n" +
		"jobs:\n" +
		"  suites:\n" +
		"    steps:\n" +
		"      - name: run\n" +
		"        run: |\n" +
		"          go test -count=1 -run 'TestOne' \\\n" +
		"            ./internal/saveunit | tee -a log\n" +
		"          go test -count=1 ./internal/command | tee -a log\n"
	crlf := ""
	for _, r := range lf {
		if r == '\n' {
			crlf += "\r\n"
			continue
		}
		crlf += string(r)
	}

	lfTargets, _ := parseGoTestTargets(lf)
	crlfTargets, _ := parseGoTestTargets(crlf)

	want := []workflowPathTarget{
		{pattern: "internal/saveunit"},
		{pattern: "internal/command"},
	}
	if !reflect.DeepEqual(lfTargets, want) {
		t.Fatalf("the LF form yields %v, want %v (the fixture no longer states the commands it means)", lfTargets, want)
	}
	if !reflect.DeepEqual(crlfTargets, lfTargets) {
		t.Fatalf("the CRLF form yields %v, want the LF answer %v", crlfTargets, lfTargets)
	}
}
