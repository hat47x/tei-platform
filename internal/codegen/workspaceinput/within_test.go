package workspaceinput_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/codegen/workspaceinput"
	"tei/internal/workspace"
)

func TestWithinManifestBindsWorkspaceSourceAndSelection(t *testing.T) {
	const markdown = "semantic/range.tei.md"
	const manifestPath = "tei.workspace.yaml"
	const id = "sales.order_line.quantity_within_limit"
	fixture := filepath.Join("..", "..", "semantic", "validationgen", "testdata", "within")
	for _, change := range []struct {
		name, path, from, to string
		sameOutput, refuse   bool
	}{
		{name: "unparsed managed README", path: "semantic/README.md", from: "notes initial", to: "notes updated", sameOutput: true},
		{name: "Markdown provenance", path: markdown, from: "# 受注明細の数量範囲", to: "# 数量範囲", sameOutput: true},
		{name: "manifest provenance outside Source Index", path: manifestPath, from: "formatVersion: 1", to: "# selection unchanged\nformatVersion: 1", sameOutput: true},
		{name: "different resolved bounds", path: markdown, from: "or zero low: 0", to: "or zero low: 1"},
		{name: "other operator implementation", path: manifestPath, from: "use: tei.number.within", to: "use: tei.number.at-most", refuse: true},
	} {
		t.Run(change.name, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{manifestPath, markdown, "semantic/order.tei"} {
				content, err := os.ReadFile(filepath.Join(fixture, filepath.FromSlash(name)))
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, content, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "semantic", "README.md"), []byte("notes initial\n"), 0600); err != nil {
				t.Fatal(err)
			}

			loaded, err := workspace.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			first, err := workspaceinput.PrepareWithin(root, loaded, id, "main")
			if err != nil {
				t.Fatal(err)
			}
			_, generated, err := first.Generate()
			if err != nil {
				t.Fatal(err)
			}
			if err := first.MatchManifestInput(generated); err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(first.Record())); got != generated.Input {
				t.Fatalf("record digest = %s, manifest input = %s", got, generated.Input)
			}
			path := filepath.Join(root, filepath.FromSlash(change.path))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(raw, []byte(change.from)) {
				t.Fatalf("input fixture lacks %q", change.from)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(raw), change.from, change.to, 1)), 0600); err != nil {
				t.Fatal(err)
			}

			// The old Load is still evidence of the old observation.
			oldLoad, err := workspaceinput.PrepareWithin(root, loaded, id, "main")
			if err != nil {
				t.Fatal(err)
			}
			if err := oldLoad.MatchManifestInput(generated); err != nil {
				t.Fatalf("old Load did not retain what it observed: %v", err)
			}
			current, err := workspace.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			currentInput, err := workspaceinput.PrepareWithin(root, current, id, "main")
			if change.refuse {
				if err == nil || !strings.Contains(err.Error(), "selected built-in tei.number.within") {
					t.Fatalf("preparing changed implementation returned %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := currentInput.MatchManifestInput(generated); err == nil {
				t.Fatal("a stale manifest matched the new Load")
			}
			_, next, err := currentInput.Generate()
			if err != nil {
				t.Fatal(err)
			}
			if same := reflect.DeepEqual(generated.Files, next.Files); same != change.sameOutput {
				t.Fatalf("same generated file evidence = %v, want %v", same, change.sameOutput)
			}
		})
	}
}
