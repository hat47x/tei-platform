package generatorselection

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelectionRequiresOneJSONDocumentPerInput(t *testing.T) {
	p := validationTestPaths(t)
	candidates := t.TempDir()
	for _, tc := range []struct {
		name, file string
	}{
		{"contract", p.contract},
		{"fixture", p.fixtures},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			edited := filepath.Join(t.TempDir(), tc.name+".json")
			contract, fixture := p.contract, p.fixtures
			if tc.name == "contract" {
				contract = edited
			} else {
				fixture = edited
			}
			for _, tail := range []struct {
				name, text string
				valid      bool
			}{
				{"JSON whitespace", " \t\r\n", true},
				{"second document", "\n{}", false},
				{"other content", "\ntrailing content", false},
			} {
				t.Run(tail.name, func(t *testing.T) {
					content := append(append([]byte(nil), raw...), tail.text...)
					if err := os.WriteFile(edited, content, 0o644); err != nil {
						t.Fatal(err)
					}
					receipt, err := Select(context.Background(), p.workspace, contract, fixture, candidates)
					if tail.valid {
						if err != nil {
							t.Fatalf("valid JSON document was rejected: %v", err)
						}
						if tc.name == "fixture" && receipt.FixtureDigest != digest(content) {
							t.Fatal("receipt does not identify all original fixture bytes")
						}
					} else if err == nil || !strings.Contains(err.Error(), "trailing content after JSON document") {
						t.Fatalf("Select error = %v, want trailing content rejection", err)
					}
				})
			}
		})
	}
}
