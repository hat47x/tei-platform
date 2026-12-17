package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestStandardComponentCompositionValidatesWithoutDiagnostics(t *testing.T) {
	binary := sharedCLIBinary(t)
	for _, root := range []string{
		filepath.Join("..", "..", "examples", "standard-component-composition"),
		filepath.Join("..", "..", "internal", "workspace", "testdata", "standard-composition-workspace"),
	} {
		t.Run(filepath.Base(root), func(t *testing.T) {
			out, code := runCLIProcess(t, binary, "validate", "-workspace", root, "-json")
			if code != 0 {
				t.Fatalf("validate exited %d: %s", code, out)
			}
			var report struct {
				OK                bool              `json:"ok"`
				Diagnostics       []json.RawMessage `json:"diagnostics"`
				DeclarationCounts struct {
					Patterns int `json:"patterns"`
				} `json:"declarationCounts"`
			}
			if err := json.Unmarshal(out, &report); err != nil {
				t.Fatalf("decode validation: %v: %s", err, out)
			}
			if !report.OK || len(report.Diagnostics) != 0 || report.DeclarationCounts.Patterns == 0 {
				t.Fatalf("want loaded application patterns and no diagnostics: %s", out)
			}
		})
	}
}
