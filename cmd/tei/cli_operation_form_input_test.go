package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOperationFormCLIRejectsInvalidIDsWithoutWorkspaceReadOrOutput(t *testing.T) {
	tests := []struct {
		name, application, operation, wantArg string
	}{
		{"invalid application", "Roster.Bad-Id", "roster.update.school.student", "-application"},
		{"invalid operation", "roster", "Roster.Bad-Id", "-operation"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "form.html")
			err := runOperationFormCommand(
				filepath.Join(t.TempDir(), "missing-workspace"),
				tc.application, tc.operation, "html", out,
			)
			if err == nil || !strings.Contains(err.Error(), tc.wantArg) ||
				!strings.Contains(err.Error(), "invalid canonical id") {
				t.Fatalf("invalid ID must be rejected before Workspace read: %v", err)
			}
			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Fatalf("rejected request unexpectedly wrote the form: %v", statErr)
			}
		})
	}
}
