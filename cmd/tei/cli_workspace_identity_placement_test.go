package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
)

// The contract says five commands carry `workspace` on success, but not at the
// same depth: `validate -json` has no `result` wrapper, so its `workspace` is at
// the top level, and the other four keep it inside `result`. A caller that reads
// `d.workspace` for all five gets undefined for four of them, so the placement is
// pinned here and written in plan/design/CLI_JSON_OUTPUT_CONTRACT_2026-10.md
// (#7107). Changing a placement is a compatibility decision, not a cleanup.
func TestWorkspaceIdentityPlacementPerCommand(t *testing.T) {
	binary := sharedCLIBinary(t)
	reference := filepath.Join(testRepositoryRoot(t), "reference", "workspace")

	cases := []struct {
		name     string
		args     []string
		topLevel bool // true: `workspace` beside `ok`; false: inside `result`
	}{
		{"validate", []string{"validate", "-workspace", reference, "-json"}, true},
		{"model catalog", []string{"model", "catalog", "-workspace", reference}, false},
		{"workspace-files", []string{"workspace-files", "-workspace", reference}, false},
		{"inspect", []string{"inspect", "-workspace", reference, "-subject-kind", "semantic-data", "-subject-id", "sales.order"}, false},
		{"trace", []string{"trace", "-workspace", reference, "-scope", "test", "-subject-kind", "semantic-data", "-subject-id", "sales.order", "-mode", "summary"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(binary, tc.args...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("argv=%q: %v stderr=%q stdout=%q", tc.args, err, stderr.String(), stdout.String())
			}
			var envelope struct {
				OK        bool            `json:"ok"`
				Workspace json.RawMessage `json:"workspace"`
				Result    struct {
					Workspace json.RawMessage `json:"workspace"`
				} `json:"result"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
				t.Fatalf("not one JSON object: %v (%q)", err, stdout.String())
			}
			if !envelope.OK {
				t.Fatalf("argv=%q did not succeed: %s", tc.args, stdout.String())
			}
			top, inner := len(envelope.Workspace) > 0, len(envelope.Result.Workspace) > 0
			if top != tc.topLevel || inner == tc.topLevel {
				t.Fatalf("workspace placement: top-level=%v result=%v, want top-level=%v only",
					top, inner, tc.topLevel)
			}
		})
	}
}
