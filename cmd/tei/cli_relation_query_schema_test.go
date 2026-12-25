package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #6961: writing a failure document is not a successful query. Test the
// process, not just the writer, since the old command returned 0 on failure.
func TestRelationQueryFailureExit(t *testing.T) {
	binary := sharedCLIBinary(t)
	dir := t.TempDir()
	world := filepath.Join(dir, "world.json")
	if err := os.WriteFile(world, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	// An empty World is readable but cannot resolve an application.
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing-query", []string{"-world", world, "-application", "sales"}, "INVALID_ARGUMENT"},
		{"empty-source", []string{"-world", world, "-workspace=", "-application", "sales", "-query", "sales.lines"}, "INVALID_ARGUMENT"},
		{"two-sources", []string{"-world", world, "-workspace", dir, "-application", "sales", "-query", "sales.lines"}, "INVALID_ARGUMENT"},
		{"bad-application", []string{"-world", world, "-application", "bad id", "-query", "sales.lines"}, "INVALID_ARGUMENT"},
		{"bad-query", []string{"-world", world, "-application", "sales", "-query", "bad id"}, "INVALID_ARGUMENT"},
		{"duplicate", []string{"-world", world, "-application", "sales", "-query", "sales.lines", "-query", "sales.other"}, "INVALID_ARGUMENT"},
		{"positional", []string{"-world", world, "-application", "sales", "-query", "sales.lines", "extra"}, "INVALID_ARGUMENT"},
		{"unknown-flag", []string{"-unknown"}, "INVALID_ARGUMENT"},
		{"unreadable-world", []string{"-world", filepath.Join(dir, "absent"), "-application", "sales", "-query", "sales.lines"}, "INVALID_WORLD"},
		{"unreadable-workspace", []string{"-workspace", filepath.Join(dir, "absent"), "-application", "sales", "-query", "sales.lines"}, "WORKSPACE_LOAD_FAILED"},
		{"unresolved", []string{"-world", world, "-application", "sales", "-query", "sales.lines"}, "RESOLUTION_FAILED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary, append([]string{"relation-query"}, tc.args...)...)
			var report struct {
				SchemaVersion string
				OK            *bool
				Error         *struct{ Code, Message string }
				Query         json.RawMessage
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil ||
				got.code != 2 || got.stderr != "" || report.SchemaVersion != "tei.cli.relation-query/v0" ||
				report.OK == nil || *report.OK || report.Error == nil || report.Error.Code != tc.want ||
				report.Error.Message == "" || report.Query != nil {
				t.Fatalf("want %s on stdout and exit 2; exit=%d stdout=%q stderr=%q", tc.want, got.code, got.stdout, got.stderr)
			}
		})
	}
}

func TestRelationQueryHelp(t *testing.T) {
	got := runCLIProcessWithStreams(t, sharedCLIBinary(t), "relation-query", "-h")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("help: exit=%d stderr=%q", got.code, got.stderr)
	}
	for _, want := range []string{"-world", "-workspace", "-application", "-query", "does not execute SQL"} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("help missing %q: %s", want, got.stdout)
		}
	}
}
