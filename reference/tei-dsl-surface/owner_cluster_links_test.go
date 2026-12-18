package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The owner-facing documents form one entry path: summary -> decisions ->
// drafts -> procedure -> evidence, with the reliability and remaining-work pages
// linked from the summary. This test checks the promised links exist, so a
// reader following the path never hits a dead end inside the cluster.
func TestOwnerDocumentClusterIsConnected(t *testing.T) {
	design := filepath.Join("..", "..", "plan", "design")
	docs := map[string][]string{
		// file: documents it must name (by file name)
		"DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md": {
			"DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md",
			"DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md",
			"DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md",
			"DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md",
			"DSL_SURFACE_REMAINING_WORK_2026-12-15.md",
			"DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md",
			"DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md",
		},
		"DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md": {
			"DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md",
			"DSL_SURFACE_POST_DECISION_PROCEDURE_2026-12-15.md",
			"DSL_SURFACE_CONTINUATION_GOAL_2026-12-14.md",
			"DSL_SURFACE_OWNER_HANDOFF_CHECKLIST_2026-12-15.md",
		},
		"DSL_SURFACE_DECISION_ACCEPTANCE_DRAFTS_2026-12-15.md": {
			"DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md",
			"DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md",
		},
		"DSL_SURFACE_VERIFICATION_RELIABILITY_2026-12-15.md": {
			"DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md",
			"DSL_SURFACE_OWNER_DECISIONS_2026-12-15.md",
		},
		"DSL_SURFACE_REMAINING_WORK_2026-12-15.md": {
			"DSL_SURFACE_ACCEPTANCE_AND_CLI_BOUNDARY_2026-12-13.md",
		},
	}
	for file, wants := range docs {
		raw, err := os.ReadFile(filepath.Join(design, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		text := string(raw)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Fatalf("%s does not name %s", file, want)
			}
		}
	}
}
