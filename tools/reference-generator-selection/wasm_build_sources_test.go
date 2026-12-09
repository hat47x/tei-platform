package generatorselection

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWasmAndWasiBuildUseSelectedGoFiles(t *testing.T) {
	for _, target := range []struct {
		name  string
		build func(context.Context, string, string) (string, error)
	}{
		{"wasm", buildWasmTwice},
		{"wasi", buildWasiTwice},
	} {
		t.Run(target.name, func(t *testing.T) {
			for _, candidate := range []struct {
				name  string
				files map[string]string
			}{
				{name: "selected_set", files: map[string]string{
					"entry.go":   "package main\n\nfunc main() { println(message) }\n",
					"support.go": "package main\n\nconst message = \"two source files\"\n",
				}},
				{name: "legacy_main", files: map[string]string{
					"main.go":      "package main\n\nfunc main() { println(\"legacy\") }\n",
					"alternate.go": "package main\n\nfunc main() { println(\"other entry\") }\n",
				}},
			} {
				t.Run(candidate.name, func(t *testing.T) {
					dir := t.TempDir()
					for name, source := range candidate.files {
						if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
							t.Fatal(err)
						}
					}
					out := filepath.Join(t.TempDir(), "candidate.wasm")
					reproduced, err := target.build(t.Context(), dir, out)
					if err != nil {
						t.Fatal(err)
					}
					body, err := os.ReadFile(out)
					if err != nil {
						t.Fatal(err)
					}
					if len(body) < 8 || string(body[:4]) != "\x00asm" || digest(body) != reproduced {
						t.Fatal("build did not publish the reproduced WebAssembly artifact")
					}
				})
			}
		})
	}
}
